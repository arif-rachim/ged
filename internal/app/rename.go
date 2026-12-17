package app

import (
	"os"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/fileio"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/search"
	"github.com/arif-rachim/ged/internal/ui"
)

// Rename symbol (Shift+F6 / F2): the language server computes every
// occurrence in the project; ged applies the edit to open buffers (one undo
// step each) and writes files that are not open. The whole rename can be
// undone with undo-replace-in-files (Ctrl+Shift+U).

type lspPrepareRenameMsg struct {
	doc  *Document
	c    *lsp.Client
	pos  lsp.Position
	rng  *lsp.Range
	ph   string
	ok   bool
	err  error
	word string
}

type lspRenameMsg struct {
	c        *lsp.Client
	edit     lsp.WorkspaceEdit
	err      error
	old, new string
	// versions of the open buffers when the request was sent.
	versions map[*Document]int
}

func (m *Model) renameSymbol() {
	d := m.doc()
	if d.ReadOnly {
		m.setError("File is read-only")
		return
	}
	c := m.needPrimary(d, "rename")
	if c == nil {
		return
	}
	if !c.Has("renameProvider") {
		m.setStatus(c.Name + " cannot rename symbols")
		return
	}
	pos, u, word := m.cursorPosition(d, c), uri(d), m.wordAtCursor()
	if !c.CanPrepareRename() {
		if word == "" {
			m.setStatus("Put the cursor on a symbol to rename it")
			return
		}
		m.renamePrompt(d, c, pos, word)
		return
	}
	m.setStatus("Preparing rename…")
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		r, ph, ok, err := c.PrepareRename(ctx, u, pos)
		return lspPrepareRenameMsg{doc: d, c: c, pos: pos, rng: r, ph: ph, ok: ok, err: err, word: word}
	})
}

func (m *Model) onPrepareRename(msg lspPrepareRenameMsg) {
	if msg.err != nil {
		m.setError("rename: " + msg.err.Error())
		return
	}
	if !msg.ok {
		m.setStatus("Nothing to rename here")
		return
	}
	name := msg.ph
	if name == "" && msg.rng != nil && msg.rng.Start.Line == msg.rng.End.Line {
		line := msg.doc.Buf.Line(msg.rng.Start.Line)
		s := lsp.FromLSPChar(line, msg.rng.Start.Character, msg.c.Encoding)
		e := lsp.FromLSPChar(line, msg.rng.End.Character, msg.c.Encoding)
		if s < e {
			name = string(line[s:e])
		}
	}
	if name == "" {
		name = msg.word
	}
	if name == "" {
		m.setStatus("Nothing to rename here")
		return
	}
	m.setStatus("")
	m.renamePrompt(msg.doc, msg.c, msg.pos, name)
}

func (m *Model) renamePrompt(d *Document, c *lsp.Client, pos lsp.Position, old string) {
	in := ui.Input{Prompt: "Rename " + old + " to: "}
	in.Set(old)
	m.openPrompt(&prompt{
		input: in,
		info:  func() string { return "Enter: rename  Esc: cancel" },
		onSubmit: func(s string) {
			m.closePrompt()
			s = strings.TrimSpace(s)
			if s == "" || s == old {
				return
			}
			if strings.IndexFunc(s, unicode.IsSpace) >= 0 {
				m.setError("A name cannot contain spaces")
				return
			}
			m.requestRename(d, c, pos, old, s)
		},
	})
}

func (m *Model) requestRename(d *Document, c *lsp.Client, pos lsp.Position, old, nw string) {
	m.flushAll()
	versions := map[*Document]int{}
	for _, o := range m.docs {
		versions[o] = o.Buf.Version()
	}
	u := uri(d)
	m.setStatus("Renaming " + old + " → " + nw + "…")
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		we, err := c.Rename(ctx, u, pos, nw)
		return lspRenameMsg{c: c, edit: we, err: err, old: old, new: nw, versions: versions}
	})
}

func (m *Model) onRename(msg lspRenameMsg) {
	if msg.err != nil {
		m.setError("rename: " + msg.err.Error())
		return
	}
	files, err := msg.edit.Files()
	if err != nil {
		m.setError("rename: " + err.Error())
		return
	}
	if len(files) == 0 {
		m.setStatus("Rename: the server found nothing to change")
		return
	}
	// Check everything first so a rename is applied completely or not at all.
	type planned struct {
		doc   *Document // open buffer, or nil
		edits []lsp.RuneEdit
		fc    search.FileChange // files that are not open
	}
	var plan []planned
	total := 0
	for _, f := range files {
		abs := lsp.URIToPath(f.URI)
		if i := m.findDoc(abs); i >= 0 {
			d := m.docs[i]
			if v, ok := msg.versions[d]; !ok || v != d.Buf.Version() {
				m.setError("Rename cancelled: " + d.Name() + " changed while renaming. Try again.")
				return
			}
			if d.ReadOnly {
				m.setError("Rename cancelled: " + d.Name() + " is read-only")
				return
			}
			re, err := lsp.ToRuneEdits(f.Edits, msg.c.Encoding, d.Buf.Line)
			if err != nil {
				m.setError("rename: " + d.Name() + ": " + err.Error())
				return
			}
			plan = append(plan, planned{doc: d, edits: re})
			total += len(re)
			continue
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			m.setError("rename: " + err.Error())
			return
		}
		if fileio.IsReadOnly(abs) {
			m.setError("Rename cancelled: " + relPath(m.root, abs) + " is read-only")
			return
		}
		nt, err := lsp.ApplyEdits(string(data), f.Edits, msg.c.Encoding)
		if err != nil {
			m.setError("rename: " + relPath(m.root, abs) + ": " + err.Error())
			return
		}
		plan = append(plan, planned{fc: search.FileChange{Path: abs, Old: string(data), New: nt, Count: len(f.Edits)}})
		total += len(f.Edits)
	}

	rec := &replaceRecord{buffers: map[*Document]int{}}
	var failed []string
	for _, p := range plan {
		if p.doc != nil {
			applyRuneEdits(p.doc.Buf, p.edits)
			rec.buffers[p.doc] = p.doc.Buf.Version()
			continue
		}
		if err := fileio.Write(p.fc.Path, []byte(p.fc.New)); err != nil {
			failed = append(failed, relPath(m.root, p.fc.Path)+": "+err.Error())
			continue
		}
		rec.disk = append(rec.disk, p.fc)
		m.indexFile(p.fc.Path)
	}
	m.externalChanges(diskPaths(rec.disk))
	m.project.lastReplace = rec
	if len(failed) > 0 {
		m.setError("Rename partly failed (" + strings.Join(failed, "; ") + "). Undo with " + m.keyHint("undo-replace-in-files"))
		return
	}
	m.setStatus("Renamed " + msg.old + " → " + msg.new + ": " + plural(total, "occurrence") + " in " + plural(len(plan), "file") +
		". Undo all with " + m.keyHint("undo-replace-in-files"))
}

// applyRuneEdits applies edits (sorted last to first) as one undo step and
// keeps the cursor on the same text.
func applyRuneEdits(b *buffer.Buffer, edits []lsp.RuneEdit) {
	cur, anc := b.Cursor, b.Anchor
	b.Checkpoint()
	b.BeginGroup("")
	for _, e := range edits {
		r := buffer.Range{Start: buffer.Pos{Line: e.StartLine, Col: e.StartCol}, End: buffer.Pos{Line: e.EndLine, Col: e.EndCol}}
		before := b.LineCount()
		end := b.Replace(r, e.NewText)
		cur = shiftPos(cur, r, end, b.LineCount()-before)
		anc = shiftPos(anc, r, end, b.LineCount()-before)
	}
	b.Checkpoint()
	b.Cursor, b.Anchor = b.Clamp(cur), b.Clamp(anc)
}

// shiftPos moves p to follow an edit that replaced r with text ending at
// end. A position inside the replaced range moves to its start, unless it
// stays inside the new text.
func shiftPos(p buffer.Pos, r buffer.Range, end buffer.Pos, dLines int) buffer.Pos {
	switch {
	case p.Less(r.Start):
		return p
	case !p.Less(r.End): // at or after the old end
		if p.Line == r.End.Line {
			return buffer.Pos{Line: end.Line, Col: end.Col + p.Col - r.End.Col}
		}
		return buffer.Pos{Line: p.Line + dLines, Col: p.Col}
	default: // inside: keep the offset when it still fits on the same line
		if p.Line == r.Start.Line && end.Line == r.Start.Line && p.Col <= end.Col {
			return p
		}
		return r.Start
	}
}
