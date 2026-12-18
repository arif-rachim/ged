package app

import (
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/view"
)

// Problems where WebStorm shows them: a popup describing the problem under
// the mouse or the cursor (Ctrl+F1, F2), a count of errors and warnings in
// the editor's top right corner, and a stripe of marks on its right edge
// standing for the whole file.

// hoverDelay is how long the mouse rests before the popup shows.
var hoverDelay = 500 * time.Millisecond

// problemPop is the popup describing problems.
type problemPop struct {
	diags []diagLine
	// mouse: shown by hovering at (x, y); moving off the problem closes it.
	// Otherwise it hangs off the cursor.
	mouse bool
	x, y  int
	// box is where it was last drawn.
	box pickerBox
}

type hoverRestMsg struct{ seq int }

// problemsAt returns the warnings and errors whose underline covers pos.
func (m *Model) problemsAt(d *Document, pos buffer.Pos) []diagLine {
	var out []diagLine
	for _, dg := range m.docDiags(d) {
		if dg.line != pos.Line || dg.line >= d.Buf.LineCount() {
			continue
		}
		r := m.diagRange(d, dg, m.diagEncoding(d, dg))
		e := r.End.Col
		if r.End.Line != r.Start.Line {
			e = d.Buf.LineLen(r.Start.Line)
		}
		if pos.Col >= r.Start.Col && pos.Col < max(e, r.Start.Col+1) {
			out = append(out, dg)
		}
	}
	return out
}

// diagEncoding is the position encoding of the server that sent dg.
func (m *Model) diagEncoding(d *Document, dg diagLine) lsp.Encoding {
	for name, list := range m.lsp.diags[d.Abs] {
		for _, x := range list {
			if x.line == dg.line && x.message == dg.message && x.rng == dg.rng {
				return m.encodingOf(d, name)
			}
		}
	}
	return lsp.UTF16
}

// showErrorDescription is Ctrl+F1: the problems at the cursor, or else
// those of its line.
func (m *Model) showErrorDescription() {
	d := m.doc()
	ds := m.problemsAt(d, d.Buf.Cursor)
	if len(ds) == 0 {
		for _, dg := range m.docDiags(d) {
			if dg.line == d.Buf.Cursor.Line {
				ds = append(ds, dg)
			}
		}
	}
	if len(ds) == 0 {
		m.setStatus("No problem at the cursor")
		return
	}
	m.pop = &problemPop{diags: ds}
}

func (m *Model) closeProblemPop() { m.pop = nil }

// popRows lays out the popup: each problem with its severity and source,
// then how to fix it.
func (m *Model) popRows(ds []diagLine) ([]string, int) {
	th := m.theme
	maxW := min(80, max(20, m.width-4))
	type row struct {
		glyph view.Style
		g     string
		text  string
		st    view.Style
	}
	var rows []row
	textW := 0
	for i, dg := range ds {
		if i > 0 {
			rows = append(rows, row{})
		}
		g := th.Panel
		g.FG = m.severityColor(dg.severity)
		glyph := map[int]string{lsp.SevError: "●", lsp.SevWarning: "▲"}[dg.severity]
		if glyph == "" {
			glyph = "ℹ"
		}
		for j, l := range wrapWords(strings.TrimSpace(dg.message), maxW-4) {
			r := row{text: l, st: th.Panel}
			if j == 0 {
				r.glyph, r.g = g, glyph
			}
			rows = append(rows, r)
			textW = max(textW, view.StringWidth(l))
		}
		if dg.source != "" {
			rows = append(rows, row{text: dg.source, st: th.PanelDim})
			textW = max(textW, view.StringWidth(dg.source))
		}
	}
	fix := m.keyHint("show-actions") + " show fixes"
	if m.pop != nil && !m.pop.mouse {
		fix += " · Esc close"
	}
	textW = max(textW, view.StringWidth(fix))
	w := textW + 4
	out := make([]string, 0, len(rows)+4)
	blank := th.Panel.SGR() + strings.Repeat(" ", w)
	out = append(out, blank)
	for _, r := range rows {
		g := r.glyph.SGR() + " " + view.Fit(r.g, 1)
		if r.g == "" {
			g = th.Panel.SGR() + "  "
		}
		out = append(out, g+r.st.SGR()+" "+view.Fit(r.text, textW)+th.Panel.SGR()+" ")
	}
	out = append(out, th.Panel.SGR()+" "+th.Separator.SGR()+strings.Repeat("─", w-2)+th.Panel.SGR()+" ")
	out = append(out, th.Panel.SGR()+"   "+th.PanelDim.SGR()+view.Fit(fix, w-3))
	out = append(out, blank)
	return out, w
}

// renderProblemPop draws the popup below (or above) the mouse or cursor.
func (m *Model) renderProblemPop(lines []string, cx, cy int) {
	p := m.pop
	if p == nil {
		return
	}
	ax, ay := p.x, p.y
	if !p.mouse {
		if cx < 0 {
			return
		}
		ax, ay = cx, cy
	}
	rows, w := m.popRows(p.diags)
	w = min(w, m.width)
	h := min(len(rows), max(1, len(lines)-2))
	x := max(0, min(ax-2, m.width-w))
	y := ay + 1
	if y+h > len(lines)-1 {
		y = max(0, ay-h)
	}
	for i := 0; i < h && y+i < len(lines); i++ {
		lines[y+i] = overlayLine(lines[y+i], view.FitANSI(rows[i], w, m.theme.Panel)+view.Reset, x, w, m.width)
	}
	p.box = pickerBox{x: x, y: y, w: w, h: h}
}

// wrapWords breaks text into lines of at most w cells at spaces.
func wrapWords(text string, w int) []string {
	var out []string
	for _, para := range strings.Split(text, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			for view.StringWidth(word) > w {
				if line != "" {
					out = append(out, line)
					line = ""
				}
				cut := strings.TrimRight(view.Fit(word, w), " ")
				if cut == "" {
					break
				}
				out = append(out, cut)
				word = word[len(cut):]
			}
			switch {
			case line == "":
				line = word
			case view.StringWidth(line)+1+view.StringWidth(word) <= w:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		out = append(out, line)
	}
	for len(out) > 1 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// ---- the mouse resting on a problem ----------------------------------------

// mouseRest notes where the mouse moved without a button; the popup shows
// when it stays there for hoverDelay.
func (m *Model) mouseRest(mo tea.Mouse) {
	ms := &m.mouse
	ms.restSeq++
	ms.restX, ms.restY = mo.X, mo.Y
	if p := m.pop; p != nil && p.mouse {
		b := p.box
		inside := mo.X >= b.x && mo.X < b.x+b.w && mo.Y >= b.y && mo.Y < b.y+b.h
		if !inside && !sameDiags(m.problemsUnder(mo), p.diags) {
			m.pop = nil
		}
	}
	if p := m.lsp.hover; p != nil && p.mouse && !p.box.has(mo) {
		if _, word, ok := m.nameUnder(mo); !ok || word != p.word {
			m.lsp.hover = nil
		}
	}
	if m.pop != nil || m.lsp.hover != nil || !m.cfg.Mouse {
		return
	}
	seq := ms.restSeq
	m.cmd(tea.Tick(hoverDelay, func(time.Time) tea.Msg { return hoverRestMsg{seq} }))
}

func (m *Model) onHoverRest(msg hoverRestMsg) {
	ms := &m.mouse
	if msg.seq != ms.restSeq || m.popupOpen() {
		return
	}
	mo := tea.Mouse{X: ms.restX, Y: ms.restY}
	if ds := m.problemsUnder(mo); len(ds) > 0 {
		m.pop = &problemPop{diags: ds, mouse: true, x: mo.X, y: mo.Y}
		return
	}
	m.hoverDocs(mo)
}

// problemsUnder returns the problems under a cell of the focused editor:
// on underlined text, or on a mark of the stripe.
func (m *Model) problemsUnder(mo tea.Mouse) []diagLine {
	if m.inTree(mo) || m.inOtherPane(mo.X) {
		return nil
	}
	reg, row := m.regionAt(mo.Y)
	if reg != regEditor {
		return nil
	}
	d := m.doc()
	x := mo.X - m.editorX()
	if sw := m.stripeWidth(d); sw > 0 && x >= m.paneWidth()-sw {
		return m.stripeProblems(d, row)
	}
	if row < len(m.sticky(d, d.View, m.editorHeight())) {
		return nil
	}
	pos, gutter := m.posAt(x, row)
	if gutter || pos.Col >= d.Buf.LineLen(pos.Line) && pos.Col > 0 {
		return nil
	}
	return m.problemsAt(d, pos)
}

func sameDiags(a, b []diagLine) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].line != b[i].line || a[i].message != b[i].message {
			return false
		}
	}
	return true
}

// ---- the stripe and the count ------------------------------------------------

// problemCounts counts the errors and warnings of d.
func (m *Model) problemCounts(d *Document) (errs, warns int) {
	for _, dg := range m.docDiags(d) {
		switch dg.severity {
		case lsp.SevError:
			errs++
		case lsp.SevWarning:
			warns++
		}
	}
	return errs, warns
}

// stripeWidth is 1 when d has problems to mark on the right edge.
func (m *Model) stripeWidth(d *Document) int {
	if e, w := m.problemCounts(d); e+w > 0 && m.paneWidth() > 20 {
		return 1
	}
	return 0
}

// stripeRow is the stripe row that stands for line.
func stripeRow(line, lines, h int) int {
	if lines <= 0 || h <= 0 {
		return 0
	}
	return min(h-1, line*h/lines)
}

// stripeProblems lists the problems marked on stripe row r.
func (m *Model) stripeProblems(d *Document, r int) []diagLine {
	var out []diagLine
	n, h := d.Buf.LineCount(), m.editorHeight()
	for _, dg := range m.docDiags(d) {
		if dg.severity <= lsp.SevWarning && dg.line < n && stripeRow(dg.line, n, h) == r {
			out = append(out, dg)
		}
	}
	return out
}

// decorate adds the stripe and the count to the focused pane's lines.
func (m *Model) decorate(d *Document, lines []string) []string {
	th := m.theme
	sw := m.stripeWidth(d)
	if sw == 0 {
		m.mouse.counter = tabHit{}
		return lines
	}
	h, n := len(lines), d.Buf.LineCount()
	marks := make([]int, h) // the worst severity on each row (0 none)
	for _, dg := range m.docDiags(d) {
		if dg.severity > lsp.SevWarning || dg.line >= n {
			continue
		}
		r := stripeRow(dg.line, n, h)
		if marks[r] == 0 || dg.severity < marks[r] {
			marks[r] = dg.severity
		}
	}
	top := stripeRow(d.View.Top, n, h)
	bottom := stripeRow(min(n-1, d.View.Top+h-1), n, h)
	for i := range lines {
		st := th.Base
		if n > h && i >= top && i <= bottom {
			st.BG = th.Panel.BG // where the window is in the file
		}
		cell := " "
		if marks[i] != 0 {
			st.FG = m.severityColor(marks[i])
			cell = "━"
		}
		lines[i] += st.SGR() + cell + view.Reset
	}
	// The count, in the top right corner: "● 3  ▲ 2".
	errs, warns := m.problemCounts(d)
	var parts []string
	plain := 0
	add := func(sev, k int, glyph string) {
		if k == 0 {
			return
		}
		st := th.Base
		st.FG = m.severityColor(sev)
		s := glyph + " " + strconv.Itoa(k)
		parts = append(parts, st.SGR()+s)
		plain += view.StringWidth(s)
	}
	add(lsp.SevError, errs, "●")
	add(lsp.SevWarning, warns, "▲")
	cw := plain + 2*(len(parts)-1) + 2
	pw := m.paneWidth() - sw
	if len(lines) > 0 && pw > cw+10 {
		x := pw - cw
		lines[0] = overlayLine(lines[0], th.Base.SGR()+" "+strings.Join(parts, th.Base.SGR()+"  ")+th.Base.SGR()+" "+view.Reset, x, cw, m.paneWidth())
		m.mouse.counter = tabHit{x0: m.editorX() + x, x1: m.editorX() + x + cw}
	}
	return lines
}

// stripeClick jumps to the problem marked on stripe row r and describes it.
func (m *Model) stripeClick(r int) {
	d := m.doc()
	ds := m.stripeProblems(d, r)
	if len(ds) == 0 {
		// Elsewhere on the stripe: scroll there, as a scroll bar does.
		h := m.editorHeight()
		d.setTop(place{line: max(0, min(d.Buf.LineCount()-1, r*d.Buf.LineCount()/max(1, h)-h/2))})
		return
	}
	dg := ds[0]
	m.recordJump()
	r0 := m.diagRange(d, dg, m.diagEncoding(d, dg))
	d.Buf.SetCursor(buffer.Pos{Line: dg.line, Col: r0.Start.Col}, false)
	d.WantCol = -1
	m.pop = &problemPop{diags: ds}
}
