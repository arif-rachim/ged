package app

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/view"
)

// Mouse support: click to place the cursor, drag to select, double click
// selects a word, triple click a line, Shift+click extends the selection,
// Ctrl+click goes to the definition, Ctrl+drag or Alt+drag selects a block, a click in the gutter selects the
// line, the wheel scrolls (Shift+wheel sideways). Tabs, the project tree,
// the results panel, menus and pickers react to clicks and the wheel too. A
// right click opens a context menu (context.go).

const (
	doubleClickTime = 400 * time.Millisecond
	wheelLines      = 3
	// farClick is how many lines a click must move to count as a jump.
	farClick = 10
)

type dragUnit int

const (
	dragChar dragUnit = iota
	dragWord
	dragLine
	dragBlock // a rectangle
)

type mouseState struct {
	dragging bool
	unit     dragUnit
	// origin is the word or line the drag started on (word/line drags).
	origin buffer.Range

	// blockLine and blockCol are where a block drag started. definition is
	// set for Ctrl: without any movement it was a Ctrl+click.
	blockLine, blockCol int
	moved, definition   bool
	carets              []caret // the cursors before an Alt+click

	lastAt     time.Time
	lastX      int
	lastY      int
	clickCount int

	// restSeq counts moves without a button; restX and restY are the last.
	restSeq      int
	restX, restY int
	// counter is where the count of problems was drawn (first editor row).
	counter tabHit
}

// tabHit is where a tab is in the tab bar; cells from close on close it.
type tabHit struct{ x0, x1, close, doc int }

type followKey struct {
	doc            *Document
	cursor, anchor buffer.Pos
	version        int
	h, w           int
}

// screen regions, top to bottom.
type region int

const (
	regNone region = iota
	regMenu
	regTabs
	regEditor
	regCrumbs
	regPanelTitle
	regPanel
	regStatus
)

// regionAt returns which part of the screen row y belongs to and the row
// within that part.
func (m *Model) regionAt(y int) (region, int) {
	if mh := m.menuHeight(); mh > 0 {
		if y == 0 {
			return regMenu, 0
		}
		y -= mh
	}
	if y == 0 {
		return regTabs, 0
	}
	y -= 1 + m.bannerHeight()
	if y < 0 {
		return regNone, 0
	}
	eh := m.editorHeight()
	if y < eh {
		return regEditor, y
	}
	y -= eh
	if ch := m.crumbsHeight(); ch > 0 {
		if y == 0 {
			return regCrumbs, 0
		}
		y -= ch
	}
	if ph := m.panelHeight(); ph > 0 {
		if y == 0 {
			return regPanelTitle, 0
		}
		if y < ph {
			return regPanel, y - 1
		}
		y -= ph
	}
	if y == 0 {
		return regStatus, 0
	}
	return regNone, 0
}

func (m *Model) handleMouse(msg tea.MouseMsg) {
	mo := msg.Mouse()
	switch msg.(type) {
	case tea.MouseWheelMsg:
		m.mouseWheel(mo)
	case tea.MouseClickMsg:
		m.mouseClick(mo)
	case tea.MouseMotionMsg:
		if m.mouse.dragging && mo.Button == tea.MouseLeft {
			m.mouseDrag(mo)
		} else if mo.Button == tea.MouseNone {
			m.mouseRest(mo)
		}
	case tea.MouseReleaseMsg:
		if m.mouse.dragging {
			m.mouseDrag(mo)
			m.mouse.dragging = false
			m.doc().Buf.Checkpoint()
			if m.mouse.unit == dragBlock && !m.mouse.moved && m.mouse.definition {
				m.runCommand("goto-definition")
			} else if m.mouse.unit == dragBlock && !m.mouse.moved {
				m.toggleCaret(m.mouse.carets, m.doc().Buf.Cursor)
			}
		}
	}
}

func (m *Model) mouseWheel(mo tea.Mouse) {
	dy, dx := 0, 0
	switch mo.Button {
	case tea.MouseWheelUp:
		dy = -wheelLines
	case tea.MouseWheelDown:
		dy = wheelLines
	case tea.MouseWheelLeft:
		dx = -wheelLines
	case tea.MouseWheelRight:
		dx = wheelLines
	}
	if mo.Mod&tea.ModShift != 0 {
		dx, dy = dy, 0
	}
	m.pop = nil
	if p := m.lsp.hover; p != nil && p.box.has(mo) {
		p.scroll(dy)
		return
	}
	if m.peek != nil {
		if m.peek.box.has(mo) {
			m.peek.scroll(dy)
			return
		}
		m.peek = nil
	}
	if m.menu.open {
		return
	}
	if p := m.lsp.comp; p != nil && p.box.has(mo) {
		p.sel, p.moved = max(0, min(len(p.shown)-1, p.sel+dy)), true
		p.top = max(min(p.top, p.sel), p.sel-p.box.listH+1)
		return
	}
	if p := m.picker; p != nil {
		p.list.Move(dy)
		return
	}
	if m.inTree(mo) {
		if t := m.tree; len(t.rows) > 0 {
			t.sel = max(0, min(len(t.rows)-1, t.sel+dy))
		}
		return
	}
	reg, _ := m.regionAt(mo.Y)
	switch reg {
	case regPanel, regPanelTitle:
		m.panel.list.Move(dy)
	case regEditor:
		if m.inOtherPane(mo.X) {
			o := &m.split.other
			o.doc.scrollRows(&o.view, dy)
			o.view.Left = max(0, o.view.Left+dx)
			return
		}
		m.closeCompletion()
		m.lsp.hover = nil
		d := m.doc()
		d.scrollRows(&d.View, dy)
		d.View.Left = max(0, d.View.Left+dx)
	}
}

// clickCount returns 1, 2 or 3 for single, double and triple clicks.
func (m *Model) countClick(mo tea.Mouse) int {
	ms := &m.mouse
	now := m.now()
	if ms.clickCount > 0 && ms.clickCount < 3 && mo.X == ms.lastX && mo.Y == ms.lastY && now.Sub(ms.lastAt) <= doubleClickTime {
		ms.clickCount++
	} else {
		ms.clickCount = 1
	}
	ms.lastAt, ms.lastX, ms.lastY = now, mo.X, mo.Y
	return ms.clickCount
}

func (m *Model) mouseClick(mo tea.Mouse) {
	n := m.countClick(mo)
	m.pop = nil
	if p := m.lsp.hover; p != nil {
		m.lsp.hover = nil
		if p.box.has(mo) {
			return
		}
	}
	if m.peekClick(mo) {
		return
	}
	if p := m.picker; p != nil {
		m.pickerClick(p, mo)
		return
	}
	if m.prompt != nil && !m.menu.open {
		m.promptClick(m.prompt, mo)
		return
	}
	if m.menuClick(mo) || m.completionClick(mo) {
		return
	}
	if mo.Button == tea.MouseRight {
		m.mouse.clickCount = 0
		m.contextClick(mo)
		return
	}
	if m.inTree(mo) {
		m.treeClick(mo, n)
		return
	}
	reg, row := m.regionAt(mo.Y)
	if reg == regEditor {
		if m.inOtherPane(mo.X) {
			m.switchPane()
		}
		mo.X -= m.editorX()
	} else {
		mo.X -= m.treeWidth()
	}
	switch reg {
	case regCrumbs:
		if mo.Button == tea.MouseLeft {
			m.crumbClick(mo.X)
		}
	case regTabs:
		for _, h := range m.tabHits {
			if mo.X >= h.x0 && mo.X < h.x1 && h.doc < len(m.docs) {
				switch mo.Button {
				case tea.MouseLeft:
					if h.close > 0 && mo.X >= h.close {
						m.switchTo(h.doc)
						m.closeActive()
						return
					}
					m.goToTab(h.doc)
				case tea.MouseMiddle:
					m.switchTo(h.doc)
					m.closeActive()
				}
				return
			}
		}
	case regPanelTitle:
		if mo.Button == tea.MouseLeft {
			m.panel.focused = true
			m.focus = focusPanel
			m.tree.focused = false
		}
	case regPanel:
		if mo.Button != tea.MouseLeft {
			return
		}
		p := m.panel
		p.focused = true
		m.focus = focusPanel
		m.tree.focused = false
		i := p.list.Top + row
		if i < 0 || i >= len(p.list.Items) || p.list.Items[i].Header {
			return
		}
		p.list.Sel = i
		if n >= 2 && p.accept != nil {
			p.accept(&p.list.Items[i])
		}
	case regEditor:
		if c := m.mouse.counter; row == 0 && mo.X+m.editorX() >= c.x0 && mo.X+m.editorX() < c.x1 && mo.Button == tea.MouseLeft {
			m.showDiagnostics()
			return
		}
		if sw := m.stripeWidth(m.doc()); sw > 0 && mo.X >= m.paneWidth()-sw {
			if mo.Button == tea.MouseLeft {
				m.stripeClick(row)
			}
			return
		}
		m.editorClick(mo, row, n)
	}
}

func (m *Model) pickerClick(p *picker, mo tea.Mouse) {
	b := p.box
	if mo.X < b.x || mo.X >= b.x+b.w || mo.Y < b.y || mo.Y >= b.y+b.h {
		m.closePicker()
		return
	}
	if mo.Button != tea.MouseLeft || mo.Y < b.listY || mo.Y >= b.listY+b.listH {
		return
	}
	i := p.list.Top + mo.Y - b.listY
	if i < 0 || i >= len(p.list.Items) || p.list.Items[i].Header {
		return
	}
	p.list.Sel = i
	it := p.list.Items[i]
	if p.onClick != nil {
		p.onClick(&it)
		return
	}
	m.closePicker()
	if p.accept != nil {
		p.accept(&it, false)
	}
}

// posAt converts a cell in the text area to a buffer position. inGutter
// reports a click on the line numbers.
func (m *Model) posAt(x, row int) (p buffer.Pos, inGutter bool) {
	d := m.doc()
	b := d.Buf
	gw := m.gutterWidth(d)
	at, from := m.placeAt(d, row)
	line := at.line
	if line < 0 {
		return buffer.Pos{}, x < gw
	}
	if line >= b.LineCount() {
		return b.End(), x < gw
	}
	vc := max(0, x-gw) + from
	if starts := d.parts(line, d.View.Wrap); at.part+1 < len(starts) {
		vc = min(vc, starts[at.part+1]-1) // behind the text is the end of the row
	}
	text := b.Line(line)
	col := d.colAt(line, vc)
	// Clicking on the right half of a character puts the cursor after it.
	if col < len(text) {
		start := d.visualCol(line, col)
		w := view.RuneWidth(text[col], start, d.Indent.TabWidth)
		if w > 1 && vc-start >= (w+1)/2 && text[col] != '\t' {
			col++
		}
	}
	return buffer.Pos{Line: line, Col: col}, x < gw
}

func (m *Model) editorClick(mo tea.Mouse, row, n int) {
	m.closeSignature()
	if mo.Button != tea.MouseLeft {
		return
	}
	d := m.doc()
	b := d.Buf
	m.closeCompletion()
	m.lsp.hover = nil
	if m.panel != nil {
		m.panel.focused = false
	}
	m.tree.focused = false
	m.focus = focusEditor
	p, gutter := m.posAt(mo.X, row)
	_, from := m.placeAt(d, row)
	behind := mo.X - m.gutterWidth(d) - d.lineWidth(p.Line) + from // cells behind the text
	ms := &m.mouse
	ms.dragging = true
	if row < len(m.sticky(d, d.View, m.editorHeight())) {
		// Go to the block; the text scrolls, so this is not a drag.
		ms.dragging = false
		m.recordJump()
		b.SetCursor(b.SmartHome(buffer.Pos{Line: p.Line}), false)
		return
	}
	if mo.X < m.sideWidth(d) {
		ms.dragging = false
		m.sideClick(d, p.Line)
		return
	}
	if mo.X == m.sideWidth(d) && !d.folds.has(p.Line) && m.runMark(d, p.Line) {
		if t, ok := m.taskAt(d, p.Line); ok {
			ms.dragging = false
			m.startTask(t)
			return
		}
	}
	if _, ok := d.foldFrom(p.Line); ok && mo.X == m.sideWidth(d) {
		m.mouse.dragging = false
		m.toggleFold(p.Line)
		return
	}
	if d.folds.has(p.Line) && behind > 0 {
		m.mouse.dragging = false
		m.unfoldLine(p.Line) // the dots
		return
	}
	if m.notes(d)[p.Line] == "" && m.cfg.UsageCounts && d.useText(p.Line) != "" && behind > 1 && behind <= 2+view.StringWidth(d.useText(p.Line)) {
		ms.dragging = false
		m.clickUses(p.Line)
		return
	}
	if m.notes(d)[p.Line] != "" && behind > 1 {
		ms.dragging = false
		m.runCommand("show-actions")
		return
	}
	if _, changed := m.changeMarks(d)[p.Line]; changed && mo.X == m.gutterWidth(d)-1 {
		ms.dragging = false
		b.SetCursor(buffer.Pos{Line: p.Line}, false)
		m.openContextMenu(mo.X+m.editorX(), mo.Y, []menuItem{m.cmdItem("show-change", ""), m.cmdItem("revert-change", ""), m.cmdItem("git-diff", "")},
			[]menuItem{m.cmdItem("prev-change", ""), m.cmdItem("next-change", "")})
		return
	}
	b.Checkpoint()
	d.WantCol = -1
	d.block = nil
	switch {
	case gutter:
		ms.unit = dragLine
		ms.origin = lineRange(b, p.Line)
		if mo.Mod&tea.ModShift != 0 {
			m.extendTo(p)
			return
		}
		b.Anchor, b.Cursor = ms.origin.Start, ms.origin.End
	case mo.Mod&tea.ModShift != 0:
		ms.unit = dragChar
		b.SetCursor(p, true)
	case mo.Mod&(tea.ModCtrl|tea.ModSuper|tea.ModAlt) != 0:
		ms.carets = append([]caret{d.mainCaret()}, d.carets()...)
		ms.unit = dragBlock
		ms.blockLine, ms.blockCol = m.blockCell(mo.X, row)
		ms.moved, ms.definition = false, mo.Mod&tea.ModAlt == 0
		b.SetCursor(p, false)
	case n == 2:
		ms.unit = dragWord
		ms.origin = b.WordAt(p)
		if ms.origin.Empty() {
			ms.origin = buffer.Range{Start: p, End: b.Clamp(b.Right(p))}
		}
		b.Anchor, b.Cursor = ms.origin.Start, ms.origin.End
	case n == 3:
		ms.unit = dragLine
		ms.origin = lineRange(b, p.Line)
		b.Anchor, b.Cursor = ms.origin.Start, ms.origin.End
	default:
		ms.unit = dragChar
		if p.Line-b.Cursor.Line > farClick || b.Cursor.Line-p.Line > farClick {
			m.recordJump()
		}
		b.SetCursor(p, false)
	}
}

// lineRange is a whole line including its line break.
func lineRange(b *buffer.Buffer, line int) buffer.Range {
	start := buffer.Pos{Line: line}
	if line+1 < b.LineCount() {
		return buffer.Range{Start: start, End: buffer.Pos{Line: line + 1}}
	}
	return buffer.Range{Start: start, End: buffer.Pos{Line: line, Col: b.LineLen(line)}}
}

func (m *Model) mouseDrag(mo tea.Mouse) {
	if m.picker != nil {
		return
	}
	// Rows above or below the text area scroll by selecting past the edge.
	x, row := mo.X-m.editorX(), mo.Y-m.menuHeight()-1-m.bannerHeight()
	if m.mouse.unit == dragBlock {
		m.blockDrag(x, row)
		return
	}
	p, _ := m.posAt(x, row)
	m.extendTo(p)
}

// extendTo extends the selection to p in the unit the drag started with.
func (m *Model) extendTo(p buffer.Pos) {
	d := m.doc()
	b := d.Buf
	ms := &m.mouse
	d.WantCol = -1
	switch ms.unit {
	case dragChar:
		b.SetCursor(p, true)
	case dragWord, dragLine:
		r := b.WordAt(p)
		if ms.unit == dragLine {
			r = lineRange(b, p.Line)
		}
		if r.Empty() {
			r = buffer.Range{Start: p, End: p}
		}
		if r.Start.Less(ms.origin.Start) {
			b.Anchor, b.Cursor = ms.origin.End, r.Start
		} else {
			b.Anchor, b.Cursor = ms.origin.Start, r.End
		}
	}
}

// inTree reports whether a mouse event is over the project tree side
// panel, which spans from below the tab bar to above the status bar.
func (m *Model) inTree(mo tea.Mouse) bool {
	tw := m.treeWidth()
	top := m.menuHeight()
	bottom := top + 1 + m.bannerHeight() + m.editorHeight() + m.crumbsHeight() + m.panelHeight()
	return tw > 0 && mo.X < tw && mo.Y >= top && mo.Y < bottom
}

// treeClick: a click selects a row and focuses the tree; a click on a
// folder opens or closes it; a double click on a file opens it; the
// buttons in the title create a file and select the opened file.
func (m *Model) treeClick(mo tea.Mouse, n int) {
	if mo.Button != tea.MouseLeft {
		return
	}
	t := m.tree
	m.focusTree()
	row := mo.Y - m.menuHeight() - 1 // below the tree's title
	if row == -1 {
		target := m.treeWidth() - 1 - view.StringWidth(treeTarget)
		switch {
		case mo.X >= target+view.StringWidth(treeTarget): // separator
		case mo.X >= target:
			m.mouse.clickCount = 0
			m.runCommand("reveal-in-project-tree")
		case mo.X >= target-view.StringWidth(treeNew):
			m.mouse.clickCount = 0
			m.runCommand("new-file")
		}
		return
	}
	i := t.top + row
	if row < 0 || i < 0 || i >= len(t.rows) {
		return
	}
	t.sel = i
	r := t.rows[i]
	switch {
	case r.dir:
		m.toggleFolder(r.path)
	case n >= 2:
		t.focused = false
		m.status = ""
		m.openAt(r.path, 0, 0, true)
	}
}
