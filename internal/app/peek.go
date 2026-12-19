package app

import (
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/highlight"
	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/symbols"
	"github.com/arif-rachim/ged/internal/view"
)

// Quick definition (Ctrl+Shift+I): the code of the symbol at the cursor in
// a popup, without leaving the file.

const peekRows = 16

type peekState struct {
	target     resultTarget
	title      string
	buf        *buffer.Buffer
	spans      [][]highlight.Span
	tab        int
	first, end int // the lines of the definition
	top        int // first line shown
	more       []resultTarget
	box        pickerBox
}

func (m *Model) quickDefinition() {
	d := m.doc()
	word := m.wordAtCursor()
	c := m.primary(d)
	if c == nil || !c.Has("definitionProvider") {
		syms := m.sym.ix.Lookup(word)
		if len(syms) == 0 && !d.Untitled() {
			for _, s := range symbols.Scan(d.Abs, d.Lang.ID, d.Buf.Text()) {
				if s.Name == word {
					syms = append(syms, s)
				}
			}
		}
		if word == "" || len(syms) == 0 {
			m.setStatus("No definition found")
			return
		}
		var ts []resultTarget
		for _, s := range syms {
			ts = append(ts, resultTarget{abs: s.Path, line: s.Line, col: s.Col})
		}
		m.openPeek(ts)
		return
	}
	m.flushDoc(d)
	pos, u := m.cursorPosition(d, c), uri(d)
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		locs, err := c.Locations(ctx, "definition", u, pos)
		return lspLocationsMsg{kind: "quick definition", locs: locs, enc: c.Encoding, err: err, word: word}
	})
}

// openPeek shows the first target; Tab goes through the others.
func (m *Model) openPeek(ts []resultTarget) {
	t := ts[0]
	var text string
	tab := 4
	if i := m.findDoc(t.abs); i >= 0 {
		text, tab = m.docs[i].Buf.Text(), m.docs[i].Indent.TabWidth
	} else {
		data, err := os.ReadFile(t.abs)
		if err != nil {
			m.setError(err.Error())
			return
		}
		text = string(data)
	}
	l := lang.Detect(t.abs, firstLine(text))
	p := &peekState{target: t, title: relPath(m.root, t.abs) + ":" + itoa(t.line+1), buf: buffer.New(text), tab: tab, more: ts[1:]}
	if h := highlight.New(l.Lexer); h != nil && len(text) < 1<<20 {
		p.spans = h.Highlight(text)
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	p.first, p.end = definitionLines(lines, min(t.line, len(lines)-1), tab)
	p.top = p.first
	m.peek = p
}

// definitionLines finds the lines of the definition that starts at line:
// with the comment above it, down to the end of its block.
func definitionLines(lines []string, line, tab int) (first, end int) {
	indent := func(l int) int {
		w := 0
		for _, r := range lines[l] {
			switch r {
			case ' ':
				w++
			case '\t':
				w += tab
			default:
				return w
			}
		}
		return -1
	}
	first, end = line, line
	for first > 0 && line-first < 10 {
		t := strings.TrimSpace(lines[first-1])
		if t == "" || !strings.HasPrefix(t, "//") && !strings.HasPrefix(t, "#") && !strings.HasPrefix(t, "*") && !strings.HasPrefix(t, "/*") && !strings.HasPrefix(t, "@") {
			break
		}
		first--
	}
	w := indent(line)
	for l := line + 1; l < len(lines); l++ {
		n := indent(l)
		if n < 0 {
			continue
		}
		if n > w {
			end = l
			continue
		}
		if t := strings.TrimSpace(lines[l]); n == w && strings.ContainsRune(")]}", rune(t[0])) {
			end = l
			if strings.HasSuffix(t, "{") || strings.HasSuffix(t, ":") || strings.HasSuffix(t, "(") {
				continue // the end of the parameters, not of the block
			}
		}
		break
	}
	return first, end
}

func (p *peekState) scroll(n int) {
	p.top = max(p.first, min(p.top+n, p.end-p.rows()+1))
}

func (p *peekState) rows() int { return min(p.end-p.first+1, max(1, p.box.listH)) }

// peekKey handles a key while the popup is open; false: it closed and the
// key does its own work.
func (m *Model) peekKey(key string) bool {
	p := m.peek
	switch key {
	case "up":
		p.scroll(-1)
	case "down":
		p.scroll(1)
	case "pgup":
		p.scroll(-p.rows())
	case "pgdown":
		p.scroll(p.rows())
	case "tab":
		if len(p.more) > 0 {
			m.openPeek(append(append([]resultTarget(nil), p.more...), p.target))
		}
	case "enter":
		m.peek = nil
		m.jumpTo(p.target)
	case "esc":
		m.peek = nil
	default:
		m.peek = nil
		return false
	}
	return true
}

// peekClick opens the file for a click inside and closes the popup.
func (m *Model) peekClick(mo tea.Mouse) bool {
	p := m.peek
	if p == nil {
		return false
	}
	m.peek = nil
	if p.box.has(mo) && mo.Button == tea.MouseLeft {
		m.jumpTo(p.target)
		return true
	}
	return false
}

func (m *Model) renderPeek(lines []string, cx, cy int) {
	p := m.peek
	if p == nil {
		return
	}
	th := m.theme
	w := m.popupWidth()
	inner := max(1, w-2)
	p.box.listH = max(1, min(peekRows, len(lines)-8))
	h := p.rows()
	p.scroll(0)
	rows := []string{th.PanelHead.SGR() + view.Fit(" "+p.title, inner) + view.Reset}
	rows = append(rows, view.Render(view.Frame{Buf: p.buf, Top: p.top, Width: inner, Height: h, TabWidth: p.tab, Spans: p.spans, Passive: true, Theme: th})...)
	hint := "Enter open · Esc close"
	if h < p.end-p.first+1 {
		hint = "↑↓ scroll · " + hint
	}
	if len(p.more) > 0 {
		hint = "Tab next of " + itoa(len(p.more)+1) + " · " + hint
	}
	rows = append(rows, th.PanelDim.SGR()+view.Fit(" "+hint, inner)+view.Reset)
	rows = m.frame(rows, inner)
	rows = append(rows[:len(rows)-2], rows[len(rows)-1]) // no padding
	x := max(0, min(cx-2, m.width-w))
	y := cy + 1
	if y+len(rows) > len(lines)-1 {
		y = max(0, cy-len(rows))
		if cy < len(rows) {
			y = max(0, len(lines)-1-len(rows))
		}
	}
	p.box = pickerBox{x: x, y: y, w: w, h: len(rows), listH: p.box.listH}
	m.drawPopup(lines, rows, x, y, w)
}
