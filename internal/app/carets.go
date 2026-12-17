package app

import (
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
)

// Several cursors at once. The buffer's own cursor is the main one, the
// others live here. Like a block selection they count only while neither
// text nor cursor changed behind their back, so any command that does not
// know about them simply ends them.

// caret is one cursor with its selection.
type caret struct {
	anchor, cursor buffer.Pos
	want           int
}

func (c caret) sel() buffer.Range { return buffer.Range{Start: c.anchor, End: c.cursor}.Ordered() }

type caretState struct {
	others         []caret
	version        int
	cursor, anchor buffer.Pos
	// word: the search for the next occurrence matches whole words only.
	word bool
	// live is set while a command runs at each caret in turn, so that the
	// edits of one move the others. cur is the one running.
	live []caret
	cur  int
}

// carets returns the extra cursors.
func (d *Document) carets() []caret {
	s, b := &d.caretState, d.Buf
	if len(s.others) == 0 || s.version != b.Version() || s.cursor != b.Cursor || s.anchor != b.Anchor {
		return nil
	}
	return s.others
}

func (d *Document) mainCaret() caret { return caret{d.Buf.Anchor, d.Buf.Cursor, d.WantCol} }

// setCarets makes main the buffer's cursor and keeps the others. Carets that
// ended up in the same place become one.
func (d *Document) setCarets(main caret, others []caret) {
	b := d.Buf
	b.Anchor, b.Cursor, d.WantCol = b.Clamp(main.anchor), b.Clamp(main.cursor), main.want
	var keep []caret
	taken := []buffer.Range{main.sel()}
next:
	for _, c := range others {
		r := c.sel()
		for _, t := range taken {
			if r == t || c.cursor == main.cursor || (r.Start.Less(t.End) && t.Start.Less(r.End)) {
				continue next
			}
		}
		taken = append(taken, r)
		keep = append(keep, c)
	}
	s := &d.caretState
	s.others, s.version, s.cursor, s.anchor = keep, b.Version(), b.Cursor, b.Anchor
}

// shift follows an edit made at another caret.
func (s *caretState) shift(c buffer.Change) {
	r := buffer.Range{Start: c.Start, End: c.OldEnd}
	dl := (c.NewEnd.Line - c.Start.Line) - (c.OldEnd.Line - c.Start.Line)
	for i := range s.live {
		if i != s.cur {
			s.live[i].anchor = shiftPos(s.live[i].anchor, r, c.NewEnd, dl)
			s.live[i].cursor = shiftPos(s.live[i].cursor, r, c.NewEnd, dl)
		}
	}
}

// atCarets runs fn once per caret, last one in the file first, as one undo
// step. kind merges with the keystrokes before, as in BeginGroup.
func (d *Document) atCarets(kind string, fn func(i int)) {
	s, b := &d.caretState, d.Buf
	all := append([]caret{d.mainCaret()}, d.carets()...)
	order := make([]int, len(all))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return all[order[j]].cursor.Less(all[order[i]].cursor) })
	s.live = all
	b.Grouped(kind, func() {
		for _, i := range order {
			s.cur = i
			c := s.live[i]
			b.Anchor, b.Cursor, d.WantCol = c.anchor, c.cursor, c.want
			fn(i)
			s.live[i] = d.mainCaret()
		}
	})
	s.live = nil
	d.setCarets(all[0], all[1:])
}

// caretCommands can run at every caret.
func caretCommand(name string) bool {
	switch name {
	case "newline", "backspace", "delete", "delete-word-left", "delete-word-right", "indent", "unindent":
		return true
	case "move-page-up", "move-page-down", "select-page-up", "select-page-down":
		return false
	}
	return strings.HasPrefix(name, "move-") && !strings.HasPrefix(name, "move-tab") && !strings.HasPrefix(name, "move-lines") ||
		strings.HasPrefix(name, "select-") && name != "select-all" && !strings.Contains(name, "occurrence")
}

// runAtCarets runs a command or types text at all carets; false when there
// is only one or the command is not for them.
func (m *Model) runAtCarets(cmd, text string) bool {
	d := m.doc()
	cs := d.carets()
	if len(cs) == 0 {
		return false
	}
	switch {
	case text != "":
		if !m.readOnlyGuard(d) {
			d.atCarets("carets-type", func(int) { m.insertTyped(text) })
		}
	case cmd == "copy" || cmd == "cut":
		m.copyCarets(cmd == "cut")
	case cmd == "paste":
		if m.readOnlyGuard(d) || m.clipboard == "" {
			return true
		}
		// As many lines as carets: one each, in order.
		lines := strings.Split(strings.TrimSuffix(m.clipboard, "\n"), "\n")
		rank := caretOrder(append([]caret{d.mainCaret()}, cs...))
		d.atCarets("", func(i int) {
			if len(lines) == len(cs)+1 {
				m.insertBlock(lines[rank[i]])
			} else {
				m.insertBlock(m.clipboard)
			}
		})
	case cmd == "escape":
		d.caretState.others = nil
		m.setStatus("")
	case caretCommand(cmd):
		kind := ""
		if cmd == "backspace" || cmd == "delete" {
			kind = "carets-" + cmd
		}
		d.atCarets(kind, func(int) { m.runCommand(cmd) })
	default:
		return false
	}
	return true
}

// caretOrder gives the place of each caret from the top of the file.
func caretOrder(cs []caret) []int {
	rank := make([]int, len(cs))
	for i := range cs {
		for j := range cs {
			if cs[j].cursor.Less(cs[i].cursor) {
				rank[i]++
			}
		}
	}
	return rank
}

func (m *Model) copyCarets(cut bool) {
	d := m.doc()
	all := append([]caret{d.mainCaret()}, d.carets()...)
	parts := make([]string, len(all))
	for i, k := range caretOrder(all) {
		if r := all[i].sel(); !r.Empty() {
			parts[k] = d.Buf.TextRange(r)
		} else {
			parts[k] = d.Buf.LineString(r.Start.Line)
		}
	}
	text := strings.Join(parts, "\n")
	m.clipboard, m.blockClip = text, ""
	m.cmd(tea.SetClipboard(text))
	if cut && !m.readOnlyGuard(d) {
		d.atCarets("", func(int) {
			if d.Buf.HasSelection() {
				m.deleteSelection()
			}
		})
	}
}

// findNext returns the next occurrence of text after from, wrapping around.
func (d *Document) findNext(text string, word bool, from buffer.Pos) (buffer.Range, bool) {
	b := d.Buf
	want := []rune(text)
	n := b.LineCount()
	for k := 0; k <= n; k++ {
		l := (from.Line + k) % n
		line := b.Line(l)
		for i := 0; i+len(want) <= len(line); i++ {
			if (k == 0 && i < from.Col) || (k == n && i >= from.Col) || string(line[i:i+len(want)]) != text {
				continue
			}
			e := i + len(want)
			if word && ((i > 0 && isWordRune(line[i-1])) || (e < len(line) && isWordRune(line[e]))) {
				continue
			}
			return buffer.Range{Start: buffer.Pos{Line: l, Col: i}, End: buffer.Pos{Line: l, Col: e}}, true
		}
	}
	return buffer.Range{}, false
}

// selectNext selects the word at the cursor, then adds a cursor at its next
// occurrence each time. all adds every one at once.
func (m *Model) selectNext(all bool) {
	d := m.doc()
	b := d.Buf
	if !b.HasSelection() {
		w := b.WordAt(b.Cursor)
		if w.Empty() {
			m.setStatus("No word at the cursor")
			return
		}
		b.Checkpoint()
		b.Anchor, b.Cursor = w.Start, w.End
		d.caretState.others, d.caretState.word = nil, true
		if !all {
			return
		}
	} else if len(d.carets()) == 0 {
		// A selected whole word keeps matching whole words.
		sel := b.Selection()
		d.caretState.word = d.caretState.word && b.WordAt(sel.Start) == sel
	}
	sel := b.Selection()
	if sel.Start.Line != sel.End.Line {
		m.setStatus("Select text on one line to find more of it")
		return
	}
	text := b.TextRange(sel)
	for {
		main := d.mainCaret()
		others := d.carets()
		r, ok := d.findNext(text, d.caretState.word, main.sel().End)
		taken := r == main.sel()
		for _, c := range others {
			taken = taken || c.sel() == r
		}
		if !ok || taken {
			if !all {
				m.setStatus("No more occurrences")
				return
			}
			break
		}
		d.setCarets(caret{r.Start, r.End, -1}, append(append([]caret(nil), others...), main))
		if !all {
			break
		}
	}
	m.caretStatus()
}

// unselectLast drops the cursor that was added last.
func (m *Model) unselectLast() {
	d := m.doc()
	cs := d.carets()
	if len(cs) == 0 {
		d.Buf.Anchor = d.Buf.Cursor
		return
	}
	d.setCarets(cs[len(cs)-1], append([]caret(nil), cs[:len(cs)-1]...))
	m.caretStatus()
}

// addCaretLine adds a cursor one line above or below the outermost one.
func (m *Model) addCaretLine(dir int) {
	d := m.doc()
	main := d.mainCaret()
	all := append([]caret{main}, d.carets()...)
	out := main
	for _, c := range all {
		if (dir < 0) == c.cursor.Less(out.cursor) && c.cursor != out.cursor {
			out = c
		}
	}
	if l := out.cursor.Line + dir; l < 0 || l >= d.Buf.LineCount() {
		return
	}
	b := d.Buf
	b.Checkpoint()
	b.Anchor, b.Cursor, d.WantCol = out.cursor, out.cursor, out.want
	if dir < 0 {
		m.move(mUp, false)
	} else {
		m.move(mDown, false)
	}
	d.setCarets(d.mainCaret(), all)
	m.caretStatus()
}

// toggleCaret adds a cursor at p to those there were, or removes it.
func (m *Model) toggleCaret(before []caret, p buffer.Pos) {
	d := m.doc()
	for i, c := range before {
		if c.cursor == p && len(before) > 1 {
			rest := append(append([]caret(nil), before[:i]...), before[i+1:]...)
			d.setCarets(rest[0], rest[1:])
			m.caretStatus()
			return
		}
	}
	d.setCarets(caret{p, p, -1}, before)
	m.caretStatus()
}

func (m *Model) caretStatus() {
	if n := len(m.doc().carets()); n > 0 {
		m.setStatus(plural(n+1, "cursor") + " (Esc: back to one)")
	} else {
		m.setStatus("")
	}
}

// caretMarks tells the renderer where the extra cursors are.
func (d *Document) caretMarks() (ranges []buffer.Range, at map[int][]int) {
	cs := d.carets()
	if len(cs) == 0 {
		return nil, nil
	}
	at = map[int][]int{}
	for _, c := range cs {
		ranges = append(ranges, c.sel())
		at[c.cursor.Line] = append(at[c.cursor.Line], c.cursor.Col)
	}
	return ranges, at
}
