package app

import (
	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/view"
)

// Rows of the editor. A row shows a line, or with soft wrap a part of one.
// The viewport says which row is first and at what width lines wrap, so the
// same file can be in both panes.

// place is a row: part number part of a line.
type place struct{ line, part int }

// parts are the visual columns where the rows of a line start.
func (d *Document) parts(line, wrap int) []int {
	if wrap <= 0 || line >= d.Buf.LineCount() {
		return []int{0}
	}
	return view.Wrap(d.Buf.Line(line), d.Indent.TabWidth, wrap, d.inlays(line))
}

// placeOf is the row of visual column vc of a line.
func (d *Document) placeOf(line, vc, wrap int) place {
	p := place{line: line}
	for i, from := range d.parts(line, wrap) {
		if from <= vc {
			p.part = i
		}
	}
	return p
}

// move goes n rows down (up when negative). It stops at the first row, and
// then ok is false; below the last line it goes on.
func (d *Document) move(p place, n, wrap int) (q place, ok bool) {
	if wrap <= 0 {
		row := d.folds.row(p.line) + n
		return place{line: d.folds.line(max(0, row))}, row >= 0
	}
	for n > 0 {
		left := len(d.parts(p.line, wrap)) - 1 - p.part
		if n <= left {
			return place{p.line, p.part + n}, true
		}
		n -= left + 1
		p = place{line: d.step(p.line, 1)}
	}
	for n < 0 {
		if -n <= p.part {
			return place{p.line, p.part + n}, true
		}
		if d.folds.row(p.line) == 0 {
			return place{}, false
		}
		n += p.part + 1
		p.line = d.step(p.line, -1)
		p.part = len(d.parts(p.line, wrap)) - 1
	}
	return p, true
}

// distance counts the rows from a to b, at most limit; -1 when b is above.
func (d *Document) distance(a, b place, wrap, limit int) int {
	if b.line < a.line || b.line == a.line && b.part < a.part {
		return -1
	}
	if wrap <= 0 {
		return min(limit, d.folds.row(b.line)-d.folds.row(a.line))
	}
	n := -a.part
	for l := a.line; l < b.line && n < limit; l = d.step(l, 1) {
		n += len(d.parts(l, wrap))
	}
	return min(limit, n+b.part)
}

// placeAt is the row shown in a row of the editor, and the visual column it
// starts with. Its line is -1 above the first one and possibly past the end.
func (m *Model) placeAt(d *Document, row int) (p place, from int) {
	v := d.View
	if st := m.sticky(d, v, m.editorHeight()); row >= 0 && row < len(st) {
		return place{line: st[row]}, v.Left
	}
	p, ok := d.move(place{v.Top, v.Sub}, row, v.Wrap)
	if !ok {
		return place{line: -1}, v.Left
	}
	if v.Wrap <= 0 {
		return p, v.Left
	}
	return p, d.parts(p.line, v.Wrap)[p.part]
}

// lineAt is the line shown in a row of the editor.
func (m *Model) lineAt(d *Document, row int) int {
	p, _ := m.placeAt(d, row)
	return p.line
}

// rows are the lines shown from the top of v, and with soft wrap which part
// of them.
func (d *Document) rows(v view.Viewport, h int) (lines []int, parts []view.Part) {
	lines = make([]int, h)
	if v.Wrap <= 0 {
		first := d.folds.row(v.Top)
		for i := range lines {
			lines[i] = d.folds.line(first + i)
		}
		return lines, nil
	}
	parts = make([]view.Part, h)
	for i, p := 0, (place{v.Top, v.Sub}); i < h; p = (place{line: d.step(p.line, 1)}) {
		starts := d.parts(p.line, v.Wrap)
		for k := min(p.part, len(starts)-1); k < len(starts) && i < h; k++ {
			lines[i], parts[i] = p.line, view.Part{From: starts[k], To: -1}
			if k+1 < len(starts) {
				parts[i].To = starts[k+1]
			}
			i++
		}
	}
	return lines, parts
}

// cursorPlace is the row of the cursor and its visual column in it.
func (d *Document) cursorPlace(wrap int) (p place, col int) {
	cur := d.Buf.Cursor
	vc := d.visualCol(cur.Line, cur.Col)
	p = d.placeOf(cur.Line, vc, wrap)
	return p, vc - d.parts(cur.Line, wrap)[p.part]
}

// setWrap gives both panes the width their lines wrap at.
func (m *Model) setWrap() {
	width := func(d *Document, pane int) int {
		if !m.cfg.SoftWrap {
			return 0
		}
		return max(10, pane-1) // the cursor fits behind the text
	}
	d := m.doc()
	if w := width(d, m.textWidth()); w != d.View.Wrap {
		d.View.Wrap, d.View.Sub = w, 0
		m.followed = followKey{}
	}
	if o := &m.split.other; m.split.on && o.doc != nil {
		l, r := m.panes()
		if m.split.right {
			r = l
		}
		if w := width(o.doc, r-view.GutterWidth(o.doc.Buf.LineCount())); w != o.view.Wrap {
			o.view.Wrap, o.view.Sub = w, 0
		}
	}
}

func (m *Model) toggleSoftWrap() {
	m.cfg.SoftWrap = !m.cfg.SoftWrap
	m.setStatus("Soft wrap " + onOff(m.cfg.SoftWrap))
}

// follow scrolls to the cursor, in visible rows, and keeps it out from
// under the sticky lines.
func (m *Model) follow(d *Document, h, w int) {
	for _, p := range append([]caret{d.mainCaret()}, d.carets()...) {
		d.folds.reveal(p.cursor.Line)
	}
	wrap := d.View.Wrap
	cur, col := d.cursorPlace(wrap)
	if wrap <= 0 {
		v := view.Viewport{Top: d.folds.row(d.View.Top), Left: d.View.Left}
		v.Follow(d.folds.row(cur.line), col, h, w)
		v.Top = d.folds.line(v.Top)
		d.View = v
	} else {
		margin := 2
		if h < 8 {
			margin = 0
		}
		top := place{d.View.Top, d.View.Sub}
		if n := d.distance(top, cur, wrap, h); n < margin {
			top, _ = d.move(cur, -margin, wrap)
		} else if n >= h-margin {
			top, _ = d.move(cur, margin+1-h, wrap)
		}
		d.setTop(top)
		d.View.Left = 0
	}
	for top := (place{d.View.Top, d.View.Sub}); top != (place{}) && d.distance(top, cur, wrap, h) < len(m.sticky(d, d.View, h)); {
		top, _ = d.move(top, -1, wrap)
		d.setTop(top)
	}
}

func (d *Document) setTop(p place) { d.View.Top, d.View.Sub = p.line, p.part }

// scrollRows moves a viewport n rows, up to the last line.
func (d *Document) scrollRows(v *view.Viewport, n int) {
	p, _ := d.move(place{v.Top, v.Sub}, n, v.Wrap)
	if p.line >= d.Buf.LineCount() {
		p = place{line: d.step(d.Buf.LineCount()-1, 0)}
	}
	v.Top, v.Sub = p.line, p.part
}

func (m *Model) centerCursor(d *Document) {
	h := m.editorHeight()
	d.folds.reveal(d.Buf.Cursor.Line)
	m.setWrap()
	wrap := d.View.Wrap
	cur, _ := d.cursorPlace(wrap)
	top, _ := d.move(cur, -(h / 3), wrap)
	// Don't scroll past the end when the whole tail fits on screen.
	last := d.Buf.LineCount() - 1
	end := place{last, len(d.parts(last, wrap)) - 1}
	if d.distance(top, end, wrap, h) < h-1 {
		top, _ = d.move(end, 1-h, wrap)
	}
	d.setTop(top)
}

// moveWrapped is where the cursor goes n rows up or down in wrapped text.
func (m *Model) moveWrapped(n, wrap int) buffer.Pos {
	d := m.doc()
	b := d.Buf
	at, col := d.cursorPlace(wrap)
	if d.WantCol < 0 {
		d.WantCol = col
	}
	to, ok := d.move(at, n, wrap)
	switch {
	case !ok:
		return buffer.Pos{}
	case to.line >= b.LineCount():
		l := d.step(b.LineCount()-1, 0)
		return buffer.Pos{Line: l, Col: b.LineLen(l)}
	}
	starts := d.parts(to.line, wrap)
	vc := starts[to.part] + d.WantCol
	if to.part+1 < len(starts) {
		vc = min(vc, starts[to.part+1]-1)
	}
	return buffer.Pos{Line: to.line, Col: d.colAt(to.line, vc)}
}
