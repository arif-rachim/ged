package app

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/fixes"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/view"
)

// Repairs for problems: what the servers offer plus ged's own (package
// fixes). The best one is shown behind the line with the cursor; Alt+Enter
// lists them all.

const (
	hintDelay  = 350 * time.Millisecond
	checkDelay = 300 * time.Millisecond
	checkName  = "ged" // the source of ged's own checks
	nameTries  = 3
)

// ownFix is a repair that does not come from a server.
type ownFix struct {
	fixes.Fix
	// imp is a suggestion whose extra edits import the name that ends at
	// end.
	imp *lsp.CompletionItem
	c   *lsp.Client
	end buffer.Pos
}

type hintKey struct {
	doc     *Document
	version int
	line    int
	diags   int
}

type hintState struct {
	key   hintKey
	seq   int
	title string
}

type checkKey struct {
	doc     *Document
	version int
	abs     string
}

type (
	hintTickMsg  struct{ seq int }
	checkTickMsg struct{ key checkKey }
)

// cursorProblems are the problems on the line of the cursor, the ones under
// it first.
func (m *Model) cursorProblems(d *Document) []fixes.Problem {
	cur := d.Buf.Cursor
	var under, rest []fixes.Problem
	for name, list := range m.lsp.diags[d.Abs] {
		enc := m.encodingOf(d, name)
		for _, dg := range list {
			if dg.line != cur.Line || dg.rng.End.Line >= d.Buf.LineCount() {
				continue
			}
			p := fixes.Problem{Range: m.diagRange(d, dg, enc), Message: dg.message, Error: dg.severity == lsp.SevError}
			if !cur.Less(p.Range.Start) && !p.Range.End.Less(cur) {
				under = append(under, p)
			} else {
				rest = append(rest, p)
			}
		}
	}
	slices.SortStableFunc(rest, func(a, b fixes.Problem) int { return a.Range.Start.Col - b.Range.Start.Col })
	return append(under, rest...)
}

func (m *Model) encodingOf(d *Document, server string) lsp.Encoding {
	for _, c := range m.clients(d) {
		if c.Name == server {
			return c.Encoding
		}
	}
	return lsp.UTF32
}

func (m *Model) diagRange(d *Document, dg diagLine, enc lsp.Encoding) buffer.Range {
	pos := func(p lsp.Position) buffer.Pos {
		if p.Line >= d.Buf.LineCount() {
			return d.Buf.End()
		}
		return buffer.Pos{Line: p.Line, Col: lsp.FromLSPChar(d.Buf.Line(p.Line), p.Character, enc)}
	}
	return buffer.Range{Start: pos(dg.rng.Start), End: pos(dg.rng.End)}
}

// ownFixes are the repairs that need no server, for problems at the cursor.
func (m *Model) ownFixes(d *Document, ps []fixes.Problem) []ownFix {
	if len(ps) == 0 || d.ReadOnly {
		return nil
	}
	lines := strings.Split(d.Buf.Text(), "\n")
	var out, last []ownFix
	seen := map[string]bool{}
	for _, p := range ps {
		for _, f := range fixes.For(lines, d.Lang.ID, p) {
			if seen[f.Title] {
				continue
			}
			seen[f.Title] = true
			if f.Last {
				last = append(last, ownFix{Fix: f})
			} else {
				out = append(out, ownFix{Fix: f})
			}
		}
	}
	return append(out, last...)
}

// nameRequest looks up what an unknown name could have been.
type nameRequest struct {
	c   *lsp.Client
	w   fixes.Wanted
	at  lsp.Position // before the name: a server lists everything there
	end lsp.Position
}

func (m *Model) nameRequest(d *Document, ps []fixes.Problem) *nameRequest {
	lines := strings.Split(d.Buf.Text(), "\n")
	for _, p := range ps {
		w, ok := fixes.Missing(lines, p)
		if !ok {
			continue
		}
		q := &nameRequest{w: w}
		if c := m.primary(d); c != nil && c.Has("completionProvider") {
			l := d.Buf.Line(w.Range.Start.Line)
			q.c = c
			q.at = lsp.Position{Line: w.Range.Start.Line, Character: lsp.ToLSPChar(l, w.Range.Start.Col, c.Encoding)}
			q.end = lsp.Position{Line: w.Range.End.Line, Character: lsp.ToLSPChar(l, w.Range.End.Col, c.Encoding)}
		}
		return q
	}
	return nil
}

// find runs in the background.
func (q *nameRequest) find(m *Model, u string) []ownFix {
	if q.c == nil {
		return nil
	}
	var out []ownFix
	ctx, cancel := m.requestCtx()
	defer cancel()
	var names []string
	ask := func(p lsp.Position) []lsp.CompletionItem {
		items, _, err := q.c.Completion(ctx, u, p, "")
		if err != nil {
			return nil
		}
		return items
	}
	edit := func(name string) []lsp.RuneEdit {
		r := q.w.Range
		return []lsp.RuneEdit{{StartLine: r.Start.Line, StartCol: r.Start.Col, EndLine: r.End.Line, EndCol: r.End.Col, NewText: name}}
	}
	for _, it := range ask(q.at) {
		if it.Kind != 14 && it.Kind != 15 && !imported(it) || q.w.Member { // no keywords, snippets or imports
			names = append(names, strings.TrimSuffix(it.Label, "()"))
		}
	}
	for _, it := range ask(q.end) {
		plain := strings.TrimSuffix(it.Label, "()")
		// A suggestion with another file or package to take it from.
		if plain == q.w.Name && !q.w.Member && imported(it) && len(out) < 5 {
			out = append(out, ownFix{Fix: fixes.Fix{Title: "Import '" + q.w.Name + "' from " + it.Info()}, imp: &it, c: q.c, end: q.w.Range.End})
		} else if it.Kind != 14 && it.Kind != 15 && !imported(it) {
			names = append(names, plain)
		}
	}
	var near []ownFix
	for _, n := range fixes.Closest(q.w.Name, names, nameTries) {
		near = append(near, ownFix{Fix: fixes.Fix{Title: "Change to '" + n + "'", Edits: edit(n)}})
	}
	return append(near, out...)
}

// imported reports suggestions that bring an import with them.
func imported(it lsp.CompletionItem) bool {
	return len(it.AdditionalTextEdits) > 0 || it.LabelDetails.Description != "" || it.Detail == "Auto-import" || strings.Contains(it.Detail, "(from ")
}

// runFix carries out one of ged's own repairs.
func (m *Model) runFix(d *Document, f ownFix) {
	switch {
	case f.Install != "":
		m.installPackage(f.Install, f.Dev)
	case f.imp != nil:
		before := d.Buf.TextRange(buffer.Range{End: f.end})
		m.addImport(&completion{doc: d, client: f.c, enc: f.c.Encoding}, *f.imp, before)
	default:
		applyRuneEdits(d.Buf, f.Edits)
		d.WantCol = -1
		m.setStatus(f.Title + ". " + m.keyHint("undo") + " undoes it")
	}
}

func (m *Model) installPackage(name string, dev bool) {
	dir := m.nearest(m.fileDir(), "package.json")
	if dir == "" {
		m.setStatus("No package.json to add " + name + " to")
		return
	}
	pm := m.packageManager(dir)
	args := []string{pm, "add"}
	if pm == "npm" {
		args = []string{pm, "install"}
	}
	if dev {
		args = append(args, "-D")
	}
	m.startTask(task{"install " + name, dir, append(args, name)})
}

// ---- the hint behind the line -------------------------------------------------------

// updateHint runs after every message and is cheap when nothing changed.
func (m *Model) updateHint() {
	d, h := m.doc(), &m.hint
	key := hintKey{d, d.Buf.Version(), d.Buf.Cursor.Line, m.lsp.diagGen}
	if key == h.key {
		return
	}
	if key.doc != h.key.doc || key.version != h.key.version || key.line != h.key.line {
		h.title = ""
	}
	h.key = key
	h.seq++
	if !m.cfg.FixHints || d.ReadOnly || len(m.cursorProblems(d)) == 0 {
		h.title = ""
		return
	}
	seq := h.seq
	m.cmd(tea.Tick(hintDelay, func(time.Time) tea.Msg { return hintTickMsg{seq} }))
}

func (m *Model) onHintTick(msg hintTickMsg) {
	if msg.seq == m.hint.seq {
		m.requestActions(msg.seq)
	}
}

// notes are the texts behind lines.
func (m *Model) notes(d *Document) map[int]string {
	if m.hint.title == "" || m.hint.key.doc != d || m.hint.key.version != d.Buf.Version() || m.hint.key.line != d.Buf.Cursor.Line {
		return nil
	}
	return map[int]string{m.hint.key.line: m.keyHint("show-actions") + ": " + m.hint.title}
}

// problemMarks underline what is wrong.
func (m *Model) problemMarks(d *Document, top, h int, out map[int][]view.Mark) {
	for name, list := range m.lsp.diags[d.Abs] {
		enc := m.encodingOf(d, name)
		for _, dg := range list {
			if dg.severity > lsp.SevWarning || dg.line < top || dg.line >= top+h || dg.line >= d.Buf.LineCount() {
				continue
			}
			r := m.diagRange(d, dg, enc)
			e := r.End.Col
			if r.End.Line != r.Start.Line {
				e = d.Buf.LineLen(r.Start.Line)
			}
			ul := m.theme.Error.FG
			if dg.severity == lsp.SevWarning {
				ul = m.theme.Warning.FG
			}
			out[dg.line] = append(out[dg.line], view.Mark{Start: r.Start.Col, End: max(e, r.Start.Col+1), BG: -1, Underline: true, Curly: true, UL: ul})
		}
	}
}

func (m *Model) gotoProblem(dir int) {
	d := m.doc()
	if m.checked.doc == d && fixes.Checks(d.Lang.ID) && d.Buf.LineCount() <= syncHighlightLines {
		m.runCheck(d) // not what was wrong before the last edit
	}
	var lines []int
	for _, dg := range m.docDiags(d) {
		if dg.severity <= lsp.SevWarning && dg.line < d.Buf.LineCount() && (len(lines) == 0 || lines[len(lines)-1] != dg.line) {
			lines = append(lines, dg.line)
		}
	}
	if len(lines) == 0 {
		m.setStatus("No problems in this file")
		return
	}
	cur := d.Buf.Cursor.Line
	next := lines[0] // around the end
	if dir < 0 {
		next = lines[len(lines)-1]
		for _, l := range lines {
			if l < cur {
				next = l
			}
		}
	} else {
		for _, l := range lines {
			if l > cur {
				next = l
				break
			}
		}
	}
	col := d.Buf.LineLen(next)
	for name, list := range m.lsp.diags[d.Abs] {
		for _, dg := range list {
			if dg.line == next && dg.severity <= lsp.SevWarning {
				col = min(col, m.diagRange(d, dg, m.encodingOf(d, name)).Start.Col)
			}
		}
	}
	m.recordJump()
	d.Buf.SetCursor(buffer.Pos{Line: next, Col: col}, false)
	d.WantCol = -1
	m.showErrorDescription() // as WebStorm's F2 does
}

// ---- ged's own checks ------------------------------------------------------------------

func (m *Model) updateCheck() {
	d := m.doc()
	key := checkKey{d, d.Buf.Version(), d.Abs}
	if key == m.checked {
		return
	}
	first := m.checked.doc != d
	m.checked = key
	if d.Untitled() || !fixes.Checks(d.Lang.ID) || d.Buf.LineCount() > syncHighlightLines {
		return
	}
	if first {
		m.runCheck(d)
		return
	}
	m.cmd(tea.Tick(checkDelay, func(time.Time) tea.Msg { return checkTickMsg{key} }))
}

func (m *Model) runCheck(d *Document) {
	var out []lsp.Diagnostic
	for _, p := range fixes.Check(d.Lang.ID, strings.Split(d.Buf.Text(), "\n")) {
		sev := lsp.SevWarning
		if p.Error {
			sev = lsp.SevError
		}
		out = append(out, lsp.Diagnostic{Severity: sev, Source: checkName, Message: p.Message, Range: lsp.Range{
			Start: lsp.Position{Line: p.Range.Start.Line, Character: p.Range.Start.Col},
			End:   lsp.Position{Line: p.Range.End.Line, Character: p.Range.End.Col}}})
	}
	if len(out) > 0 || len(m.lsp.diags[d.Abs][checkName]) > 0 {
		m.setDiags(d.Abs, checkName, out)
	}
}

// silences reports server actions that only hide a problem.
func silences(a lsp.CodeAction) bool {
	return strings.HasPrefix(a.Title, "Disable ShellCheck") || strings.HasPrefix(a.Title, "Add `# pyright: ignore") || strings.HasPrefix(a.Title, "Add \"//nolint")
}
