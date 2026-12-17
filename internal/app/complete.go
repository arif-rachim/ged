package app

import (
	"sort"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/view"
)

// completionDelay debounces automatic completion requests while typing.
const completionDelay = 80 * time.Millisecond

// completionRows is the most suggestions the popup shows at once.
const completionRows = 10

// completion is the open autocomplete popup.
type completion struct {
	doc   *Document
	line  int // cursor line when requested
	start int // column where the completed word starts
	enc   lsp.Encoding
	items []lsp.CompletionItem
	shown []int // indexes into items matching the typed prefix
	sel   int
	top   int
}

type compTickMsg struct {
	seq     int
	trigger string
}

type lspCompletionMsg struct {
	seq      int
	doc      *Document
	line     int
	start    int
	enc      lsp.Encoding
	items    []lsp.CompletionItem
	err      error
	explicit bool
}

func isWordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// wordStart returns the column where the word left of the cursor starts.
func wordStart(line []rune, col int) int {
	s := min(col, len(line))
	for s > 0 && isWordRune(line[s-1]) {
		s--
	}
	return s
}

// completionClient returns the primary server when it offers completion.
func (m *Model) completionClient(d *Document) *lsp.Client {
	c := m.primary(d)
	if c == nil || !c.Has("completionProvider") {
		return nil
	}
	return c
}

// triggerCompletion is the "complete" command (Ctrl+Space).
func (m *Model) triggerCompletion() {
	d := m.doc()
	if m.completionClient(d) == nil {
		if c := m.needPrimary(d, "completion"); c != nil {
			m.setStatus(d.Lang.Name + " language server has no completion")
		}
		return
	}
	m.lsp.compSeq++
	m.requestCompletion("", true)
}

// scheduleCompletion asks for completion after a short pause in typing.
func (m *Model) scheduleCompletion(trigger string) {
	if m.completionClient(m.doc()) == nil {
		return
	}
	m.lsp.compSeq++
	seq := m.lsp.compSeq
	m.cmd(tea.Tick(completionDelay, func(time.Time) tea.Msg { return compTickMsg{seq: seq, trigger: trigger} }))
}

func (m *Model) onCompTick(msg compTickMsg) {
	if msg.seq == m.lsp.compSeq {
		m.requestCompletion(msg.trigger, false)
	}
}

func (m *Model) requestCompletion(trigger string, explicit bool) {
	d := m.doc()
	c := m.completionClient(d)
	if c == nil {
		return
	}
	m.flushDoc(d)
	cur := d.Buf.Cursor
	seq, pos, u := m.lsp.compSeq, m.cursorPosition(d, c), uri(d)
	start := wordStart(d.Buf.Line(cur.Line), cur.Col)
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		items, err := c.Completion(ctx, u, pos, trigger)
		return lspCompletionMsg{seq: seq, doc: d, line: cur.Line, start: start, enc: c.Encoding, items: items, err: err, explicit: explicit}
	})
}

func (m *Model) onCompletion(msg lspCompletionMsg) {
	if msg.seq != m.lsp.compSeq || msg.doc != m.doc() || m.picker != nil || m.prompt != nil {
		return
	}
	if msg.err != nil {
		if msg.explicit {
			m.setError("completion: " + msg.err.Error())
		}
		return
	}
	cur := msg.doc.Buf.Cursor
	if cur.Line != msg.line || cur.Col < msg.start {
		return
	}
	m.lsp.comp = &completion{doc: msg.doc, line: msg.line, start: msg.start, enc: msg.enc, items: msg.items}
	if !m.filterCompletion() && msg.explicit {
		m.setStatus("No suggestions")
	}
}

// filterCompletion narrows the list to the typed prefix; it closes the
// popup and returns false when nothing matches.
func (m *Model) filterCompletion() bool {
	p := m.lsp.comp
	if p == nil {
		return false
	}
	d := p.doc
	cur := d.Buf.Cursor
	if d != m.doc() || cur.Line != p.line || cur.Col < p.start {
		m.closeCompletion()
		return false
	}
	typed := string(d.Buf.Line(cur.Line)[p.start:cur.Col])
	q := strings.ToLower(typed)
	type cand struct{ i, rank int }
	var cs []cand
	for i, it := range p.items {
		f := it.Filter()
		lf := strings.ToLower(f)
		switch {
		case q == "" || strings.HasPrefix(f, typed):
			cs = append(cs, cand{i, 0})
		case strings.HasPrefix(lf, q):
			cs = append(cs, cand{i, 1})
		case subsequence(lf, q):
			cs = append(cs, cand{i, 2})
		}
	}
	sort.SliceStable(cs, func(a, b int) bool {
		if cs[a].rank != cs[b].rank {
			return cs[a].rank < cs[b].rank
		}
		return p.items[cs[a].i].Sort() < p.items[cs[b].i].Sort()
	})
	p.shown = p.shown[:0]
	for _, c := range cs {
		p.shown = append(p.shown, c.i)
	}
	// Nothing left, or the only match is exactly what was typed.
	if len(p.shown) == 0 || (len(p.shown) == 1 && p.items[p.shown[0]].Text() == typed) {
		m.closeCompletion()
		return false
	}
	p.sel, p.top = 0, 0
	return true
}

func subsequence(s, q string) bool {
	for _, r := range q {
		i := strings.IndexRune(s, r)
		if i < 0 {
			return false
		}
		s = s[i+len(string(r)):]
	}
	return true
}

func (m *Model) closeCompletion() {
	m.lsp.comp = nil
}

// completionKey handles keys while the popup is open; true when used.
func (m *Model) completionKey(key string) bool {
	p := m.lsp.comp
	if p == nil {
		return false
	}
	switch key {
	case "tab":
		m.acceptCompletion()
	case "down", "ctrl+n":
		p.sel = (p.sel + 1) % len(p.shown)
	case "up", "ctrl+p":
		p.sel = (p.sel - 1 + len(p.shown)) % len(p.shown)
	case "esc":
		m.closeCompletion()
	default:
		return false
	}
	if p.sel < p.top {
		p.top = p.sel
	} else if p.sel >= p.top+completionRows {
		p.top = p.sel - completionRows + 1
	}
	return true
}

// acceptCompletion replaces the typed word with the selected suggestion.
func (m *Model) acceptCompletion() {
	p := m.lsp.comp
	m.closeCompletion()
	m.lsp.compSeq++ // drop requests still in flight
	if p == nil || len(p.shown) == 0 {
		return
	}
	d := p.doc
	if m.readOnlyGuard(d) {
		return
	}
	it := p.items[p.shown[p.sel]]
	b := d.Buf
	cur := b.Cursor
	line := b.Line(cur.Line)
	start, end, text := p.start, cur.Col, it.Text()
	if r, t, ok := it.Edit(); ok && r.Start.Line == cur.Line && r.End.Line == cur.Line {
		start = lsp.FromLSPChar(line, r.Start.Character, p.enc)
		end = max(cur.Col, lsp.FromLSPChar(line, r.End.Character, p.enc))
		text = t
	}
	start = min(start, cur.Col)
	b.Checkpoint()
	b.BeginGroup("")
	e := b.Replace(buffer.Range{Start: buffer.Pos{Line: cur.Line, Col: start}, End: buffer.Pos{Line: cur.Line, Col: end}}, text)
	b.SetCursor(e, false)
	b.Checkpoint()
	d.WantCol = -1
}

// completionAfterKey keeps the popup in step with what was just done in
// the editor: typed is the inserted text, cmd the command that ran.
func (m *Model) completionAfterKey(typed, cmd string) {
	if m.lsp.mgr == nil && m.lsp.comp == nil {
		return
	}
	d := m.doc()
	if d.blockSel() != nil { // a suggestion would only go to one line
		m.closeCompletion()
		return
	}
	switch {
	case typed != "":
		r := []rune(typed)
		if len(r) == 1 && isWordRune(r[0]) {
			if m.lsp.comp == nil || !m.filterCompletion() {
				m.scheduleCompletion("")
			}
			return
		}
		m.closeCompletion()
		if c := m.completionClient(d); c != nil && len(r) == 1 {
			for _, t := range c.TriggerCharacters() {
				if t == typed {
					m.scheduleCompletion(typed)
					return
				}
			}
		}
		m.lsp.compSeq++
	case cmd == "backspace" && m.lsp.comp != nil:
		m.filterCompletion()
	case cmd == "complete":
	default:
		m.closeCompletion()
		m.lsp.compSeq++
	}
}

// renderCompletion draws the popup under (or above) the cursor.
func (m *Model) renderCompletion(lines []string, cx, cy int) {
	p := m.lsp.comp
	if p == nil || cx < 0 || len(p.shown) == 0 {
		return
	}
	rows := min(len(p.shown), completionRows)
	lw, kw, dw := 0, 0, 0
	for _, i := range p.shown {
		it := p.items[i]
		lw = max(lw, view.StringWidth(it.Label))
		kw = max(kw, view.StringWidth(lsp.CompletionKindName(it.Kind)))
		dw = max(dw, view.StringWidth(firstLine(it.Detail)))
	}
	lw = min(lw, 40)
	w := 1 + lw + 2 + kw + 1
	if dw > 0 {
		w += 1 + min(dw, 30)
	}
	w = min(w, m.width)
	// Align the labels with the start of the completed word.
	x := max(0, cx-(p.doc.Buf.Cursor.Col-p.start)-1)
	x = min(x, max(0, m.width-w))
	y := cy + 1
	if y+rows >= len(lines)-1 {
		y = max(1, cy-rows)
	}
	for r := 0; r < rows && y+r < len(lines); r++ {
		k := p.top + r
		if k >= len(p.shown) {
			break
		}
		it := p.items[p.shown[k]]
		row := " " + view.Fit(it.Label, lw) + "  " + view.Fit(lsp.CompletionKindName(it.Kind), kw)
		if dw > 0 {
			row += "  " + firstLine(it.Detail)
		}
		st := m.theme.Panel
		if k == p.sel {
			st = m.theme.PanelSel
		}
		lines[y+r] = overlayLine(lines[y+r], st.SGR()+view.Fit(row, w)+view.Reset, x, w, m.width)
	}
}
