package app

import (
	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/view"
	"slices"
)

// Split editor: two files, or two places of one file, side by side. The
// focused pane is the ordinary editor; of the other one only what is needed
// to draw it and to go back to it is kept. Both share the tabs.

const splitMin = 60 // narrower: only the focused pane is shown

type pane struct {
	doc            *Document
	view           view.Viewport
	cursor, anchor buffer.Pos
}

type splitState struct {
	on    bool
	right bool // the focused pane is the right one
	other pane
}

func (m *Model) splitShown() bool { return m.split.on && m.mainWidth() >= splitMin }

// panes returns the widths of the left and right pane.
func (m *Model) panes() (left, right int) {
	w := m.mainWidth()
	if !m.splitShown() {
		return w, 0
	}
	left = (w - 1) / 2
	return left, w - 1 - left
}

// paneWidth is the width of the focused pane.
func (m *Model) paneWidth() int {
	l, r := m.panes()
	if m.splitShown() && m.split.right {
		return r
	}
	return l
}

// editorX is the column where the focused pane starts.
func (m *Model) editorX() int {
	if l, _ := m.panes(); m.splitShown() && m.split.right {
		return m.treeWidth() + l + 1
	}
	return m.treeWidth()
}

// inOtherPane reports whether column x is in the pane without focus.
func (m *Model) inOtherPane(x int) bool {
	if !m.splitShown() {
		return false
	}
	l, _ := m.panes()
	return (x-m.treeWidth() <= l) == m.split.right
}

func (m *Model) thisPane() pane {
	d := m.doc()
	return pane{d, d.View, d.Buf.Cursor, d.Buf.Anchor}
}

func (m *Model) splitRight() {
	if m.split.on {
		// Already split: show this file on the other side.
		here := m.thisPane()
		m.split.other = here
		m.switchPane()
		return
	}
	m.split = splitState{on: true, right: true, other: m.thisPane()}
	if !m.splitShown() {
		m.setStatus("The window is too narrow to show both sides")
		return
	}
	m.setStatus(m.keyHint("switch-pane") + " goes to the other side, " + m.keyHint("unsplit") + " closes the split")
}

func (m *Model) unsplit() {
	if !m.split.on {
		m.setStatus("The editor is not split")
	}
	m.split = splitState{}
}

func (m *Model) switchPane() {
	s := &m.split
	if !s.on {
		m.splitRight()
		return
	}
	i := -1
	for j, d := range m.docs {
		if d == s.other.doc {
			i = j
		}
	}
	if i < 0 {
		m.unsplit()
		return
	}
	m.closeCompletion()
	m.closeSignature()
	m.lsp.hover = nil
	prev, o := m.doc(), s.other
	prev.Buf.Checkpoint()
	s.other, s.right = m.thisPane(), !s.right
	m.active = i
	b := o.doc.Buf
	b.Anchor, b.Cursor = b.Clamp(o.anchor), b.Clamp(o.cursor)
	o.doc.View, o.doc.WantCol = o.view, -1
	m.followed = m.followNow() // stay where it was scrolled to
	if prev != o.doc {
		m.onSwitchAway(prev)
	}
}

// shiftPane keeps the other pane in place when its file is edited here.
func (m *Model) shiftPane(d *Document, c buffer.Change) {
	o := &m.split.other
	if !m.split.on || o.doc != d {
		return
	}
	dl := c.NewEnd.Line - c.OldEnd.Line
	r := buffer.Range{Start: c.Start, End: c.OldEnd}
	o.cursor, o.anchor = shiftPos(o.cursor, r, c.NewEnd, dl), shiftPos(o.anchor, r, c.NewEnd, dl)
	if dl != 0 && c.Start.Line < o.view.Top {
		o.view.Top = max(c.Start.Line, o.view.Top+dl)
	}
}

// editorFrame is what to draw of a document. The pane without focus shows no
// cursor and no selection.
func (m *Model) editorFrame(d *Document, v view.Viewport, w, h int, focused bool) view.Frame {
	v.Top = max(0, min(v.Top, d.Buf.LineCount()-1))
	if top := d.folds.line(d.folds.row(v.Top)); top != v.Top {
		v.Top, v.Sub = top, 0
	}
	rows, parts := d.rows(v, h)
	st := m.sticky(d, v, h)
	copy(rows, st)
	for i, l := range st {
		if parts != nil {
			parts[i] = view.Part{To: -1}
			if starts := d.parts(l, v.Wrap); len(starts) > 1 {
				parts[i].To = starts[1]
			}
		}
	}
	f := view.Frame{
		Buf: d.Buf, Rows: rows, Parts: parts, Ruler: m.cfg.Ruler, Sticky: len(st), Left: v.Left, Width: w, Height: h,
		TabWidth: d.Indent.TabWidth, Spans: d.coloredSpans(slices.Min(rows), slices.Max(rows)), Inlays: d.inlays, Gutter: m.gutterFor(d), Changes: m.changeMarks(d),
		Folded: d.folds.has, Passive: !focused, Theme: m.theme,
	}
	if m.cfg.IndentGuides && isCode(d.Lang) {
		f.Guides = d.guides
	}
	if f.Gutter == nil {
		f.Gutter = map[int]view.GutterMark{}
	}
	for _, l := range rows {
		if _, taken := f.Gutter[l]; taken || (!focused && !d.folds.has(l) && !m.runMark(d, l)) {
			continue
		}
		if m.runMark(d, l) && !d.folds.has(l) {
			f.Gutter[l] = view.GutterMark{Char: '▶', Style: m.theme.GitAdded}
		} else if r, ok := m.foldMark(d, l); ok {
			f.Gutter[l] = view.GutterMark{Char: r, Style: m.theme.GutterCur}
		}
	}
	if m.cfg.UsageCounts {
		f.Quiet = d.useText
	}
	if !focused {
		f.Marks = map[int][]view.Mark{}
		m.rainbowMarks(d, rows, f.Marks)
		return f
	}
	top, last := rows[0], rows[0]
	for _, l := range rows {
		top, last = min(top, l), max(last, l)
	}
	f.Marks = m.marksFor(d, top, last-top+1)
	m.rainbowMarks(d, rows, f.Marks)
	f.Notes = m.notes(d)
	f.SideWidth = m.sideWidth(d)
	f.Side = func(line int) string { return m.sideText(d, line) }
	f.Block = d.blockMark()
	f.Ranges, f.Carets = d.caretMarks()
	return f
}

// renderEditor draws one or both panes.
func (m *Model) renderEditor(h int) []string {
	d := m.doc()
	here := m.decorate(d, view.Render(m.editorFrame(d, d.View, m.paneWidth()-m.stripeWidth(d), h, true)))
	if !m.splitShown() {
		return here
	}
	l, r := m.panes()
	w := r
	if m.split.right {
		w = l
	}
	there := view.Render(m.editorFrame(m.split.other.doc, m.split.other.view, w, h, false))
	left, right := here, there
	if m.split.right {
		left, right = there, here
	}
	sep := m.theme.Divider.SGR() + "│" + view.Reset
	for i := range left {
		left[i] += sep + right[i]
	}
	return left
}
