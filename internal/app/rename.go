package app

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/ui"
	"github.com/arif-rachim/ged/internal/view"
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
	// uses of the symbol in the file, renamed in the text while typing.
	uses []lsp.Range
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
		m.renamePrompt(d, c, pos, word, nil)
		return
	}
	m.setStatus("Preparing rename…")
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		r, ph, ok, err := c.PrepareRename(ctx, u, pos)
		msg := lspPrepareRenameMsg{doc: d, c: c, pos: pos, rng: r, ph: ph, ok: ok, err: err, word: word}
		if ok && err == nil && c.Has("documentHighlightProvider") {
			msg.uses, _ = c.DocumentHighlight(ctx, u, pos)
		}
		return msg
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
	m.renamePrompt(msg.doc, msg.c, msg.pos, name, msg.uses)
}

func (m *Model) renamePrompt(d *Document, c *lsp.Client, pos lsp.Position, old string, uses []lsp.Range) {
	in := ui.Input{Prompt: "Rename " + old + " to: "}
	in.Set(old)
	p := &prompt{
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
	}
	m.openPrompt(p)
	m.renameInPlace(p, d, old, uses, c.Encoding)
}

// inplaceRename shows the new name in the text, at every use of the symbol,
// while it is typed. The file itself changes when the server has answered.
type inplaceRename struct {
	p       *prompt
	version int
	uses    []buffer.Range
	at      buffer.Pos // the use at the cursor
	style   view.Style
	others  view.Style
	// selected: the next character typed replaces the name.
	selected bool
}

// renameInPlace turns p from a popup into typing in the text, when the
// cursor is on the name.
func (m *Model) renameInPlace(p *prompt, d *Document, old string, uses []lsp.Range, enc lsp.Encoding) {
	here := d.Buf.WordAt(d.Buf.Cursor)
	name := func(r buffer.Range) bool {
		l := d.Buf.Line(r.Start.Line)
		return r.Start.Line == r.End.Line && r.End.Col <= len(l) && r.Start.Col <= r.End.Col && string(l[r.Start.Col:r.End.Col]) == old
	}
	if d != m.doc() || !name(here) {
		return
	}
	r := &inplaceRename{p: p, version: d.Buf.Version(), uses: []buffer.Range{here}, at: here.Start}
	for _, u := range uses {
		if u.Start.Line != u.End.Line || u.Start.Line >= d.Buf.LineCount() {
			continue
		}
		l := d.Buf.Line(u.Start.Line)
		x := buffer.Range{
			Start: buffer.Pos{Line: u.Start.Line, Col: lsp.FromLSPChar(l, u.Start.Character, enc)},
			End:   buffer.Pos{Line: u.End.Line, Col: lsp.FromLSPChar(l, u.End.Character, enc)},
		}
		if x != here && name(x) {
			r.uses = append(r.uses, x)
		}
	}
	slices.SortFunc(r.uses, func(a, b buffer.Range) int { return a.Start.Col - b.Start.Col })
	r.style, r.others = m.theme.Text, m.theme.Text
	r.style.BG, r.others.BG = m.theme.Selection, m.theme.Occur
	// The name starts out selected: typing replaces it, moving keeps it.
	r.selected = true
	p.onKey = func(key string) bool {
		if !r.selected {
			return false
		}
		r.selected = false
		r.style.BG = m.theme.Occur
		k := strings.TrimPrefix(key, "shift+")
		if key == "backspace" || key == "delete" || utf8.RuneCountInString(k) == 1 {
			p.input.Set("")
			return utf8.RuneCountInString(k) != 1
		}
		return false
	}
	d.renaming = r
	p.inplace = d
}

// inlays replace the old names on a line; nil when there are none.
func (r *inplaceRename) inlays(d *Document, line int) []view.Inlay {
	if r == nil || r.version != d.Buf.Version() {
		return nil
	}
	var out []view.Inlay
	for _, u := range r.uses {
		if u.Start.Line != line {
			continue
		}
		n := view.Inlay{Col: u.Start.Col, End: u.End.Col, Text: r.p.input.String(), Style: r.others}
		if u.Start == r.at {
			n.Style = r.style
			n.Text += " " // room for the cursor
		}
		if n.Text == "" {
			n.Text = " "
		}
		out = append(out, n)
	}
	if out == nil || line >= len(d.insight.hints) {
		return out
	}
	// The hints of the line stay where they are.
	for _, h := range d.insight.hints[line] {
		if !slices.ContainsFunc(r.uses, func(u buffer.Range) bool {
			return u.Start.Line == line && h.Col > u.Start.Col && h.Col < u.End.Col
		}) {
			out = append(out, h)
		}
	}
	slices.SortStableFunc(out, func(a, b view.Inlay) int { return a.Col - b.Col })
	return out
}

// cursorCol is the screen column of the text cursor in the new name.
func (r *inplaceRename) cursorCol(d *Document) int {
	in := &r.p.input
	return d.visualCol(r.at.Line, r.at.Col) + view.StringWidth(string(in.Value[:in.Cur]))
}

func (m *Model) requestRename(d *Document, c *lsp.Client, pos lsp.Position, old, nw string) {
	m.flushAll()
	versions := m.bufferVersions()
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
	if files, err := msg.edit.Files(); err == nil && len(files) == 0 {
		m.setStatus("Rename: the server found nothing to change")
		return
	}
	total, n, ok := m.applyWorkspaceEdit("Rename", msg.edit, msg.c.Encoding, msg.versions)
	if ok {
		m.setStatus("Renamed " + msg.old + " → " + msg.new + ": " + plural(total, "occurrence") + " in " + plural(n, "file") +
			". Undo all with " + m.keyHint("undo-replace-in-files"))
	}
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
