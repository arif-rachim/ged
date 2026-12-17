package app

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/view"
)

// blockSel is a rectangular (column) selection, made with Ctrl+drag or
// Alt+drag. Columns are screen columns, so tabs and wide characters line up
// the way they look. A block without width is a caret on every line.
//
// The buffer itself has no selection meanwhile, only its cursor at the
// moving corner. The block counts only as long as neither text nor cursor
// changed behind its back, so every other command simply ends it.
type blockSel struct {
	line0, col0 int // where the drag started
	line1, col1 int // the moving corner
	version     int
	cursor      buffer.Pos
}

func (s *blockSel) lines() (first, last int) {
	return min(s.line0, s.line1), max(s.line0, s.line1)
}
func (s *blockSel) cols() (left, right int) { return min(s.col0, s.col1), max(s.col0, s.col1) }
func (s *blockSel) wide() bool              { return s.col0 != s.col1 }

// blockSel returns the active block selection or nil.
func (d *Document) blockSel() *blockSel {
	s, b := d.block, d.Buf
	if s == nil || s.version != b.Version() || s.cursor != b.Cursor || b.HasSelection() {
		return nil
	}
	return s
}

// setBlock makes s the selection and puts the cursor at its moving corner.
func (d *Document) setBlock(s blockSel) {
	b := d.Buf
	col, _ := d.blockCol(s.line1, s.col1)
	b.SetCursor(buffer.Pos{Line: s.line1, Col: col}, false)
	s.version, s.cursor = b.Version(), b.Cursor
	d.block = &s
	d.WantCol = -1
}

// blockCol returns the first character of a line that starts at or after a
// screen column; ok is false when the line ends before that column.
func (d *Document) blockCol(line, vcol int) (col int, ok bool) {
	vc := 0
	text := d.Buf.Line(line)
	for i, r := range text {
		if vc >= vcol {
			return i, true
		}
		vc += view.RuneWidth(r, vc, d.Indent.TabWidth)
	}
	return len(text), vc >= vcol
}

// blockRange is the part of a line inside the block. ok is false when the
// line is too short to reach it.
func (d *Document) blockRange(s *blockSel, line int) (start, end int, ok bool) {
	left, right := s.cols()
	start, ok = d.blockCol(line, left)
	end, _ = d.blockCol(line, right)
	return start, end, ok
}

// blockMark tells the renderer what to highlight on a line.
func (d *Document) blockMark() func(line int) (start, end int, ok bool) {
	s := d.blockSel()
	if s == nil {
		return nil
	}
	first, last := s.lines()
	return func(line int) (int, int, bool) {
		if line < first || line > last {
			return 0, 0, false
		}
		return d.blockRange(s, line)
	}
}

func (d *Document) blockText(s *blockSel) string {
	var out []string
	first, last := s.lines()
	for l := first; l <= last; l++ {
		a, e, _ := d.blockRange(s, l)
		out = append(out, string(d.Buf.Line(l)[a:e]))
	}
	return strings.Join(out, "\n")
}

// blockReplace puts text in place of the block on every line that reaches
// it, and leaves a caret after it on each line, ready for more typing.
func (m *Model) blockReplace(d *Document, s *blockSel, text string) {
	if m.readOnlyGuard(d) {
		return
	}
	b := d.Buf
	if s.wide() {
		b.Checkpoint()
		b.BeginGroup("")
	} else {
		b.BeginGroup("block-type") // merges with the keystrokes before
	}
	first, last := s.lines()
	for l := first; l <= last; l++ {
		if a, e, ok := d.blockRange(s, l); ok {
			b.Replace(buffer.Range{Start: buffer.Pos{Line: l, Col: a}, End: buffer.Pos{Line: l, Col: e}}, text)
		}
	}
	left, _ := s.cols()
	for _, r := range text {
		left += view.RuneWidth(r, left, d.Indent.TabWidth)
	}
	n := *s
	n.col0, n.col1 = left, left
	d.setBlock(n)
}

// blockDelete removes the block, or one character per line next to the
// carets when it has no width.
func (m *Model) blockDelete(d *Document, s *blockSel, backwards bool) {
	if s.wide() {
		m.blockReplace(d, s, "")
		return
	}
	if m.readOnlyGuard(d) {
		return
	}
	b := d.Buf
	b.BeginGroup("block-delete")
	first, last := s.lines()
	left := s.col0
	for l := first; l <= last; l++ {
		col, ok := d.blockCol(l, s.col0)
		if backwards {
			col--
		}
		if !ok || col < 0 || col >= b.LineLen(l) {
			continue
		}
		if backwards {
			left = min(left, view.VisualCol(b.Line(l), col, d.Indent.TabWidth))
		}
		b.Delete(buffer.Range{Start: buffer.Pos{Line: l, Col: col}, End: buffer.Pos{Line: l, Col: col + 1}})
	}
	n := *s
	n.col0, n.col1 = left, left
	d.setBlock(n)
}

// blockCopy copies (or cuts) the block; false when there is none.
func (m *Model) blockCopy(d *Document, cut bool) bool {
	s := d.blockSel()
	if s == nil || !s.wide() {
		return false
	}
	text := d.blockText(s)
	m.clipboard, m.blockClip = text, text
	m.cmd(tea.SetClipboard(text))
	if cut {
		m.blockReplace(d, s, "")
	}
	return true
}

// blockPaste handles a paste that involves a block; false when it is an
// ordinary one. One line goes to every line of the selected block. Text
// copied as a block goes in as a block, with its corner at the cursor.
func (m *Model) blockPaste(d *Document, text string) bool {
	s := d.blockSel()
	if s != nil && !strings.Contains(text, "\n") {
		m.blockReplace(d, s, text)
		return true
	}
	if text != m.blockClip || !strings.Contains(text, "\n") || (s == nil && d.Buf.HasSelection()) {
		if s != nil && s.wide() { // replace the block by ordinary text
			first, _ := s.lines()
			a, _, _ := d.blockRange(s, first)
			m.blockReplace(d, s, "")
			d.Buf.SetCursor(buffer.Pos{Line: first, Col: a}, false)
		}
		return false
	}
	b := d.Buf
	tab := d.Indent.TabWidth
	line, left := b.Cursor.Line, view.VisualCol(b.Line(b.Cursor.Line), b.Cursor.Col, tab)
	b.Checkpoint()
	b.BeginGroup("")
	if s != nil {
		line, _ = s.lines()
		left, _ = s.cols()
		_, last := s.lines()
		for l := line; l <= last; l++ {
			a, e, _ := d.blockRange(s, l)
			b.Delete(buffer.Range{Start: buffer.Pos{Line: l, Col: a}, End: buffer.Pos{Line: l, Col: e}})
		}
	}
	rows := strings.Split(text, "\n")
	width := 0
	for _, r := range rows {
		width = max(width, view.StringWidth(r))
	}
	for i, r := range rows {
		l := line + i
		if l >= b.LineCount() {
			b.Insert(b.End(), "\n")
		}
		col, ok := d.blockCol(l, left)
		if !ok { // too short: fill up to the column
			if r == "" {
				continue
			}
			r = strings.Repeat(" ", left-view.VisualCol(b.Line(l), col, tab)) + r
		} else if col < b.LineLen(l) { // keep what follows aligned
			r += strings.Repeat(" ", width-view.StringWidth(r))
		}
		b.Insert(buffer.Pos{Line: l, Col: col}, r)
	}
	b.Checkpoint()
	d.setBlock(blockSel{line0: line, col0: left, line1: line + len(rows) - 1, col1: left + width})
	return true
}

// blockDrag extends the block to the cell under the mouse.
func (m *Model) blockDrag(x, row int) {
	d := m.doc()
	ms := &m.mouse
	line, col := m.blockCell(x, row)
	if !ms.moved && line == ms.blockLine && col == ms.blockCol {
		return
	}
	ms.moved = true
	d.Buf.Checkpoint()
	s := blockSel{line0: ms.blockLine, col0: ms.blockCol, line1: line, col1: col}
	d.setBlock(s)
	first, last := s.lines()
	left, right := s.cols()
	m.setStatus("Column selection: " + plural(last-first+1, "line") + " × " + plural(right-left, "column"))
}

// blockCell converts a cell of the text area to a line and screen column.
func (m *Model) blockCell(x, row int) (line, col int) {
	d := m.doc()
	line = max(0, min(d.View.Top+row, d.Buf.LineCount()-1))
	return line, max(0, x-view.GutterWidth(d.Buf.LineCount())) + d.View.Left
}
