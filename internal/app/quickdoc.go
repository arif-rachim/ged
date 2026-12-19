package app

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/view"
)

// Quick documentation: what the language servers know about a name, in a
// popup at the cursor, or under the mouse when it rests on the name.

const docRows = 16 // rows of text; the rest scrolls

type docPop struct {
	text  string // Markdown
	rows  []string
	width int // the window width rows were made for
	top   int
	// mouse: shown at (x, y) until the mouse leaves word.
	mouse bool
	x, y  int
	doc   *Document
	word  buffer.Range
	box   pickerBox
}

type lspHoverMsg struct {
	parts []string
	err   error
	pop   *docPop
	seq   int // of the resting mouse
}

func (m *Model) hover() {
	d := m.doc()
	if len(m.clients(d)) == 0 {
		m.needPrimary(d, "hover")
		return
	}
	m.askDocs(&docPop{doc: d}, d.Buf.Cursor)
}

// hoverDocs shows the documentation of the name under the resting mouse.
func (m *Model) hoverDocs(mo tea.Mouse) {
	if !m.cfg.HoverDocs {
		return
	}
	if p, word, ok := m.nameUnder(mo); ok {
		m.askDocs(&docPop{doc: m.doc(), mouse: true, x: mo.X, y: mo.Y, word: word}, p)
	}
}

// nameUnder returns the name under a cell of the focused editor.
func (m *Model) nameUnder(mo tea.Mouse) (buffer.Pos, buffer.Range, bool) {
	var none buffer.Range
	d := m.doc()
	reg, row := m.regionAt(mo.Y)
	x := mo.X - m.editorX()
	if reg != regEditor || m.inTree(mo) || m.inOtherPane(mo.X) || row < len(m.sticky(d, d.View, m.editorHeight())) {
		return buffer.Pos{}, none, false
	}
	p, gutter := m.posAt(x, row)
	if gutter || p.Line >= d.Buf.LineCount() || p.Col >= d.Buf.LineLen(p.Line) || d.inText(p) {
		return p, none, false
	}
	word := d.Buf.WordAt(p)
	if word.Empty() || p.Less(word.Start) || !p.Less(word.End) || isCode(d.Lang) && m.symbolAt(d, p) == "" {
		return p, none, false
	}
	return p, word, true
}

func (m *Model) askDocs(pop *docPop, p buffer.Pos) {
	d := pop.doc
	m.flushDoc(d)
	type req struct {
		c   *lsp.Client
		pos lsp.Position
	}
	var reqs []req
	for _, c := range m.clients(d) {
		if c.Has("hoverProvider") {
			reqs = append(reqs, req{c, lsp.Position{Line: p.Line, Character: lsp.ToLSPChar(d.Buf.Line(p.Line), p.Col, c.Encoding)}})
		}
	}
	if len(reqs) == 0 && pop.mouse {
		return
	}
	u, seq := uri(d), m.mouse.restSeq
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		msg := lspHoverMsg{pop: pop, seq: seq}
		for _, r := range reqs {
			t, err := r.c.Hover(ctx, u, r.pos)
			if err != nil {
				if msg.err == nil {
					msg.err = err
				}
				continue
			}
			if t = strings.TrimSpace(t); t != "" {
				if len(reqs) > 1 {
					t = "## " + r.c.Name + "\n" + t
				}
				msg.parts = append(msg.parts, t)
			}
		}
		return msg
	})
}

func (m *Model) onHover(msg lspHoverMsg) {
	p := msg.pop
	if p.mouse && (msg.seq != m.mouse.restSeq || len(msg.parts) == 0 || m.popupOpen()) {
		return // it moved on, or there is nothing to say
	}
	if p.doc != m.doc() {
		return
	}
	if len(msg.parts) == 0 {
		if msg.err != nil {
			m.setError("hover: " + msg.err.Error())
		} else {
			m.setStatus("No hover information")
		}
		return
	}
	p.text = strings.Join(msg.parts, "\n\n")
	m.lsp.hover = p
}

// popupOpen reports anything that a popup at the mouse would be in the way
// of.
func (m *Model) popupOpen() bool {
	return m.pop != nil || m.peek != nil || m.mouse.dragging || m.menu.open || m.picker != nil || m.prompt != nil || m.lsp.comp != nil || m.lsp.hover != nil
}

// scroll moves the text n rows; false when all of it is visible.
func (p *docPop) scroll(n int) bool {
	last := len(p.rows) - p.box.listH
	if last <= 0 {
		return false
	}
	p.top = max(0, min(last, p.top+n))
	return true
}

func (m *Model) renderHover(lines []string, cx, cy int) {
	p := m.lsp.hover
	if p == nil || p.doc != m.doc() {
		return
	}
	ax, ay := p.x, p.y
	if !p.mouse {
		if cx < 0 {
			return
		}
		ax, ay = cx, cy
	}
	th := m.theme
	if p.width != m.width {
		p.rows, p.width = renderMarkdown(p.text, min(84, max(16, m.width-8)), th), m.width
	}
	// Below the name, or above when there is more room.
	below, above := len(lines)-2-ay, ay
	const frame = 2 // an empty row above and below
	want := min(len(p.rows), docRows) + frame
	room := below
	if want > below && above > below {
		room = above
	}
	listH := min(want, room) - frame
	if listH < 1 {
		return
	}
	p.top = max(0, min(p.top, len(p.rows)-listH))
	inner := 0
	for _, r := range p.rows {
		inner = max(inner, ansi.StringWidth(r))
	}
	more := ""
	if n := len(p.rows) - p.top - listH; n > 0 || p.top > 0 {
		more = "↓ " + plural(n, "more line")
		if n <= 0 {
			more = "↑ start"
		}
		if !p.mouse {
			more += " · PgUp/PgDn"
		}
		inner = max(inner, view.StringWidth(more))
	}
	w := min(m.width, inner+4)
	blank := th.Panel.SGR() + strings.Repeat(" ", w)
	rows := []string{blank}
	for _, r := range p.rows[p.top : p.top+listH] {
		rows = append(rows, th.Panel.SGR()+"  "+view.FitANSI(r, w-4, th.Panel)+th.Panel.SGR()+"  ")
	}
	if more != "" {
		rows = append(rows, th.PanelDim.SGR()+"  "+view.Fit(more, w-2))
	} else {
		rows = append(rows, blank)
	}
	x := max(0, min(ax-2, m.width-w))
	y := ay + 1
	if room != below {
		y = ay - len(rows)
	}
	m.drawPopup(lines, rows, x, y, w)
	p.box = pickerBox{x: x, y: y, w: w, h: len(rows), listH: listH}
}
