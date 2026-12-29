package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/highlight"
	"github.com/arif-rachim/ged/internal/search"
	"github.com/arif-rachim/ged/internal/ui"
	"github.com/arif-rachim/ged/internal/view"
)

// ---- syntax highlighting -------------------------------------------------

type highlightMsg struct {
	doc     *Document
	version int
	spans   [][]highlight.Span
}

// syncHighlightLines: files up to this size are highlighted synchronously
// (no flicker); bigger ones in the background.
const syncHighlightLines = 3000

func (m *Model) scheduleHighlight(d *Document) {
	if d.hl == nil || d.hlRunning || d.spanVersion == d.Buf.Version() {
		return
	}
	text, v, h := d.Buf.Text(), d.Buf.Version(), d.hl
	if d.Buf.LineCount() <= syncHighlightLines {
		d.spans, d.spanVersion = h.Highlight(text), v
		return
	}
	d.hlRunning = true
	m.cmd(func() tea.Msg { return highlightMsg{doc: d, version: v, spans: h.Highlight(text)} })
}

func (m *Model) onHighlight(msg highlightMsg) {
	d := msg.doc
	d.hlRunning = false
	d.spans, d.spanVersion = msg.spans, msg.version
}

// ---- navigation history -------------------------------------------------

type location struct {
	abs string
	pos buffer.Pos
}

type navHistory struct {
	back, fwd []location
}

func (m *Model) here() location {
	d := m.doc()
	return location{abs: d.Abs, pos: d.Buf.Cursor}
}

// recordJump remembers the current location before a jump.
func (m *Model) recordJump() {
	h := &m.nav
	loc := m.here()
	if loc.abs == "" {
		return // an untitled buffer cannot be reopened
	}
	if n := len(h.back); n > 0 && h.back[n-1] == loc {
		return
	}
	h.back = append(h.back, loc)
	if len(h.back) > 200 {
		h.back = h.back[1:]
	}
	h.fwd = nil
}

func (m *Model) goLocation(loc location) {
	if loc.abs == "" {
		return
	}
	d := m.openAt(loc.abs, 0, 0, false)
	if d == nil {
		return
	}
	d.Buf.Checkpoint()
	d.Buf.SetCursor(loc.pos, false)
	d.WantCol = -1
	m.centerCursor(d)
}

func (m *Model) navBack() {
	h := &m.nav
	// Skip entries for where the cursor already is.
	for len(h.back) > 0 && h.back[len(h.back)-1] == m.here() {
		h.back = h.back[:len(h.back)-1]
	}
	if len(h.back) == 0 {
		m.setStatus("No earlier location")
		return
	}
	loc := h.back[len(h.back)-1]
	h.back = h.back[:len(h.back)-1]
	h.fwd = append(h.fwd, m.here())
	m.goLocation(loc)
}

func (m *Model) navForward() {
	h := &m.nav
	if len(h.fwd) == 0 {
		m.setStatus("No later location")
		return
	}
	loc := h.fwd[len(h.fwd)-1]
	h.fwd = h.fwd[:len(h.fwd)-1]
	h.back = append(h.back, m.here())
	m.goLocation(loc)
}

// ---- find / replace in file -----------------------------------------------

type findState struct {
	active  bool
	query   string
	repl    string
	opts    search.Options
	err     string
	doc     *Document
	version int
	matches []buffer.Range
	cur     int
}

func (m *Model) refreshMatches() {
	f := &m.find
	d := m.doc()
	f.doc, f.version = d, d.Buf.Version()
	f.matches = nil
	f.err = ""
	if f.query == "" {
		return
	}
	text := d.Buf.Text()
	ms, err := search.FindAll(text, f.query, f.opts)
	if err != nil {
		f.err = err.Error()
		return
	}
	li := search.NewLineIndex(text)
	for _, mt := range ms {
		sl, sc := li.Pos(mt.Start)
		el, ec := li.Pos(mt.End)
		f.matches = append(f.matches, buffer.Range{Start: buffer.Pos{Line: sl, Col: sc}, End: buffer.Pos{Line: el, Col: ec}})
	}
}

func (m *Model) ensureMatches() {
	f := &m.find
	if f.doc != m.doc() || f.version != m.doc().Buf.Version() {
		m.refreshMatches()
	}
}

// selectMatch moves to the first match at or after p (dir=1) or before p
// (dir=-1), wrapping around.
func (m *Model) selectMatch(p buffer.Pos, dir int, inclusive bool) bool {
	f := &m.find
	m.ensureMatches()
	if len(f.matches) == 0 {
		return false
	}
	idx := -1
	if dir > 0 {
		for i, r := range f.matches {
			if (inclusive && !r.Start.Less(p)) || (!inclusive && p.Less(r.Start)) {
				idx = i
				break
			}
		}
		if idx < 0 {
			idx = 0
			m.setStatus("Search wrapped to the top")
		}
	} else {
		for i := len(f.matches) - 1; i >= 0; i-- {
			if f.matches[i].Start.Less(p) {
				idx = i
				break
			}
		}
		if idx < 0 {
			idx = len(f.matches) - 1
			m.setStatus("Search wrapped to the bottom")
		}
	}
	f.cur = idx
	r := f.matches[idx]
	b := m.doc().Buf
	b.Checkpoint()
	b.Anchor = r.Start
	b.Cursor = r.End
	m.doc().WantCol = -1
	return true
}

func (m *Model) findInfo() string {
	f := &m.find
	s := ""
	if f.err != "" {
		s = "bad regex  "
	} else if f.query != "" {
		m.ensureMatches()
		if len(f.matches) == 0 {
			s = "no matches  "
		} else {
			s = itoa(f.cur+1) + "/" + itoa(len(f.matches)) + "  "
		}
	}
	toggle := func(on bool, label string) string {
		if on {
			return "[" + label + "]"
		}
		return " " + label + " "
	}
	return s + toggle(f.opts.CaseSensitive, "Aa") + toggle(f.opts.WholeWord, "W") + toggle(f.opts.Regex, ".*") + " Alt+C/W/X"
}

func (m *Model) findToggleKey(key string) bool {
	f := &m.find
	switch key {
	case "alt+c":
		f.opts.CaseSensitive = !f.opts.CaseSensitive
	case "alt+w":
		f.opts.WholeWord = !f.opts.WholeWord
	case "alt+x":
		f.opts.Regex = !f.opts.Regex
	default:
		return false
	}
	m.refreshMatches()
	if f.query != "" {
		m.selectMatch(m.find.origin(m), 1, true)
	}
	return true
}

// origin is the position incremental search starts from.
func (f *findState) origin(m *Model) buffer.Pos {
	b := m.doc().Buf
	if b.HasSelection() {
		return b.Selection().Start
	}
	return b.Cursor
}

func (m *Model) openFind(replace bool) {
	f := &m.find
	d := m.doc()
	start := d.Buf.Cursor
	if d.Buf.HasSelection() {
		sel := d.Buf.Selection()
		start = sel.Start
		if sel.Start.Line == sel.End.Line {
			f.query = d.Buf.TextRange(sel)
		}
	}
	f.active = true
	m.recordJump()
	in, enter := ui.Input{Prompt: "Find: "}, "next"
	if replace {
		in.Prompt, enter = "Replace: ", "replace with…"
	}
	in.Set(f.query)
	in.SelectAll() // typing or pasting replaces it
	m.refreshMatches()
	m.openPrompt(&prompt{
		input:      in,
		keepCursor: true,
		info:       func() string { return m.findInfo() + "  Enter=" + enter + "  Up/Down=other matches" },
		onChange: func(s string) {
			f.query = s
			m.refreshMatches()
			if !m.selectMatch(start, 1, true) {
				d.Buf.SetCursor(start, false)
			}
		},
		onKey: func(key string) bool {
			if m.findToggleKey(key) {
				return true
			}
			switch key {
			case "shift+enter", "shift+f3":
				m.selectMatch(m.doc().Buf.Selection().Start, -1, false)
				return true
			case "f3", "down":
				m.selectMatch(m.doc().Buf.Selection().Start, 1, false)
				return true
			case "up":
				m.selectMatch(m.doc().Buf.Selection().Start, -1, false)
				return true
			}
			return false
		},
		onSubmit: func(s string) {
			f.query = s
			if replace {
				m.closePrompt()
				m.openReplaceWith()
				return
			}
			m.selectMatch(m.doc().Buf.Selection().Start, 1, false)
		},
		onCancel: func() {},
	})
}

func (m *Model) openReplaceWith() {
	f := &m.find
	in := ui.Input{Prompt: "Replace \"" + f.query + "\" with: "}
	in.Set(f.repl)
	m.selectMatch(m.find.origin(m), 1, true)
	m.openPrompt(&prompt{
		input:      in,
		keepCursor: true,
		info: func() string {
			return m.findInfo() + "  Enter=replace  Alt+A=all  F3=skip"
		},
		onChange: func(s string) { f.repl = s },
		onKey: func(key string) bool {
			if m.findToggleKey(key) {
				return true
			}
			switch key {
			case "alt+a":
				m.replaceAllInFile()
				m.closePrompt()
				return true
			case "f3", "down":
				m.selectMatch(m.doc().Buf.Selection().Start, 1, false)
				return true
			case "shift+f3", "up":
				m.selectMatch(m.doc().Buf.Selection().Start, -1, false)
				return true
			}
			return false
		},
		onSubmit: func(s string) {
			f.repl = s
			m.replaceCurrent()
		},
	})
}

// replaceCurrent replaces the selected match and moves to the next one.
func (m *Model) replaceCurrent() {
	f := &m.find
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	m.ensureMatches()
	b := d.Buf
	sel := b.Selection()
	isMatch := false
	for _, r := range f.matches {
		if r == sel {
			isMatch = true
			break
		}
	}
	if !isMatch {
		if !m.selectMatch(b.Cursor, 1, true) {
			m.setStatus("No matches")
		}
		return
	}
	repl := f.repl
	if f.opts.Regex {
		re, err := search.Compile(f.query, f.opts)
		if err == nil {
			t := b.TextRange(sel)
			repl = search.Expand(re, t, search.Match{Start: 0, End: len(t)}, f.repl, f.opts)
		}
	}
	b.Checkpoint()
	b.BeginGroup("")
	end := b.Replace(sel, repl)
	b.SetCursor(end, false)
	b.Checkpoint()
	m.refreshMatches()
	if !m.selectMatch(end, 1, true) {
		m.setStatus("Replaced the last match")
	}
}

func (m *Model) replaceAllInFile() {
	f := &m.find
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	out, n, err := search.ReplaceAll(d.Buf.Text(), f.query, f.repl, f.opts)
	if err != nil {
		m.setError(err.Error())
		return
	}
	if n == 0 {
		m.setStatus("No matches")
		return
	}
	b := d.Buf
	cur := b.Cursor
	b.Checkpoint()
	b.BeginGroup("")
	b.Replace(buffer.Range{Start: buffer.Pos{}, End: b.End()}, out)
	b.Checkpoint()
	b.SetCursor(cur, false)
	m.refreshMatches()
	m.setStatus("Replaced " + plural(n, "occurrence"))
}

// stepResult implements F3 / Shift+F3: the results panel when it is open,
// otherwise the in-file search.
func (m *Model) stepResult(dir int) {
	if m.panel != nil && m.panel.accept != nil && len(m.panel.list.Items) > 0 {
		before := m.panel.list.Sel
		m.panel.list.Move(dir)
		if it := m.panel.list.Selected(); it != nil && (m.panel.list.Sel != before || before == 0) {
			m.panel.accept(it)
		}
		return
	}
	if m.find.query == "" {
		m.setStatus("Nothing to search for")
		return
	}
	b := m.doc().Buf
	from := b.Cursor
	if b.HasSelection() {
		from = b.Selection().Start
	}
	if !m.selectMatch(from, dir, false) {
		m.setStatus("No matches for " + m.find.query)
	}
}

// marksFor returns the highlights for the visible lines: uses of the symbol
// at the cursor, and search matches on top.
func (m *Model) marksFor(d *Document, top, h int) map[int][]view.Mark {
	out := map[int][]view.Mark{}
	m.occurrenceMarks(d, top, h, out)
	m.bracketMarks(d, top, h, out)
	m.problemMarks(d, top, h, out)
	f := &m.find
	if !f.active || f.query == "" {
		return out
	}
	m.ensureMatches()
	if f.doc != d {
		return out
	}
	for i, r := range f.matches {
		if r.End.Line < top || r.Start.Line >= top+h {
			continue
		}
		bg := m.theme.Match
		if i == f.cur {
			bg = m.theme.CurMatch
		}
		for l := r.Start.Line; l <= r.End.Line; l++ {
			s, e := 0, d.Buf.LineLen(l)
			if l == r.Start.Line {
				s = r.Start.Col
			}
			if l == r.End.Line {
				e = r.End.Col
			}
			out[l] = append(out[l], view.Mark{Start: s, End: e, BG: bg})
		}
	}
	return out
}
