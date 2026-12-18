package app

import (
	"slices"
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
	// client answered; nil for words from the open files.
	client     *lsp.Client
	incomplete bool // the server has more once the word is longer
	moved      bool // the user chose an entry with the arrows
	// afterSpace: opened by a space, so Enter still means a new line.
	afterSpace bool
	box        pickerBox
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

	client     *lsp.Client
	incomplete bool
	trigger    string
}

// lspImportMsg carries what belongs to an accepted suggestion elsewhere in
// the file. before is the text up to the suggestion when it was accepted.
type lspImportMsg struct {
	doc    *Document
	before string
	edits  []lsp.TextEdit
	enc    lsp.Encoding
	err    error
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
	m.lsp.compSeq++
	if m.completionClient(d) == nil {
		if !m.openWords() {
			m.setStatus("No suggestions")
		}
		return
	}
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
		items, incomplete, err := c.Completion(ctx, u, pos, trigger)
		return lspCompletionMsg{seq: seq, doc: d, line: cur.Line, start: start, enc: c.Encoding, items: items, err: err, explicit: explicit,
			client: c, incomplete: incomplete, trigger: trigger}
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
	// A longer list replacing the open one keeps the entry the user chose.
	var chosen lsp.CompletionItem
	old := m.lsp.comp
	keep := old != nil && old.moved && old.line == msg.line && old.start == msg.start
	if keep {
		chosen = old.items[old.shown[old.sel]]
	}
	items := append(msg.items[:len(msg.items):len(msg.items)], m.postfixItems(msg.doc.Buf.Line(msg.line), msg.start, msg.items)...)
	p := &completion{doc: msg.doc, line: msg.line, start: msg.start, enc: msg.enc, items: items,
		client: msg.client, incomplete: msg.incomplete, afterSpace: msg.trigger == " "}
	m.lsp.comp = p
	if !m.filterCompletion() {
		if msg.explicit {
			m.setStatus("No suggestions")
		}
		return
	}
	for k, i := range p.shown {
		if it := p.items[i]; keep && it.Label == chosen.Label && it.Info() == chosen.Info() {
			p.sel, p.moved = k, true
			p.top = max(0, k-completionRows+1)
			break
		}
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
		case q != "" && it.Text() == typed:
			cs = append(cs, cand{i, -1}) // complete already: Enter must not change it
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
	if len(p.shown) == 0 || (len(p.shown) == 1 && p.done(p.shown[0], typed)) {
		m.closeCompletion()
		return false
	}
	p.sel, p.top, p.moved = 0, 0, false
	return true
}

// done reports whether accepting item i would change nothing.
func (p *completion) done(i int, typed string) bool {
	it := p.items[i]
	if it.Text() != typed || len(it.AdditionalTextEdits) > 0 {
		return false
	}
	// Servers that resolve name the module of an import here.
	return p.client == nil || !p.client.ResolvesCompletion() || it.LabelDetails.Description == ""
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
	case "enter":
		// Enter is a new line again when there is nothing to accept.
		cur := p.doc.Buf.Cursor
		typed := string(p.doc.Buf.Line(cur.Line)[min(p.start, cur.Col):cur.Col])
		if !p.moved && (p.done(p.shown[p.sel], typed) || (p.afterSpace && typed == "")) {
			m.closeCompletion()
			m.lsp.compSeq++
			return false
		}
		m.acceptCompletion()
	case "tab":
		if p.moved || !m.expandTemplate() && !m.postfixChosen() {
			m.acceptCompletion()
		}
	case "down", "ctrl+n":
		p.sel, p.moved = (p.sel+1)%len(p.shown), true
	case "up", "ctrl+p":
		p.sel, p.moved = (p.sel-1+len(p.shown))%len(p.shown), true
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

// postfixChosen expands the postfix template before the cursor, unless the
// list has a member of that name.
func (m *Model) postfixChosen() bool {
	p := m.lsp.comp
	cur := p.doc.Buf.Cursor
	typed := string(p.doc.Buf.Line(cur.Line)[min(p.start, cur.Col):cur.Col])
	for _, it := range p.items {
		if it.Kind != kindPostfix && it.Label == typed {
			return false
		}
	}
	return m.expandPostfix()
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
	if it.Kind == kindPostfix {
		b.Checkpoint()
		b.SetCursor(b.Replace(buffer.Range{Start: buffer.Pos{Line: cur.Line, Col: p.start}, End: cur}, it.Label), false)
		m.expandPostfix()
		return
	}
	line := b.Line(cur.Line)
	start, end, text := p.start, cur.Col, it.Text()
	if r, t, ok := it.Edit(); ok && r.Start.Line == cur.Line && r.End.Line == cur.Line {
		start = lsp.FromLSPChar(line, r.Start.Character, p.enc)
		end = max(cur.Col, lsp.FromLSPChar(line, r.End.Character, p.enc))
		text = t
	}
	start = min(start, cur.Col)
	before := b.TextRange(buffer.Range{End: buffer.Pos{Line: cur.Line, Col: start}})
	r := buffer.Range{Start: buffer.Pos{Line: cur.Line, Col: start}, End: buffer.Pos{Line: cur.Line, Col: end}}
	snip, stops := it.Snippet()
	if k := strings.IndexByte(snip, '('); k > 0 && end < len(line) && line[end] == '(' {
		snip, stops, text = "", nil, snip[:k] // the call has its brackets already
	}
	if snip != "" {
		m.insertSnippet(r, snip, stops)
	} else {
		b.Checkpoint()
		b.BeginGroup("")
		b.SetCursor(b.Replace(r, text), false)
		b.Checkpoint()
		d.WantCol = -1
	}
	if strings.HasSuffix(strings.TrimSpace(snip), ")") {
		m.signatureAfterKey("(")
	}
	m.addImport(p, it, before)
}

// addImport makes the changes a suggestion needs elsewhere, asking the
// server for them when it did not send them along.
func (m *Model) addImport(p *completion, it lsp.CompletionItem, before string) {
	msg := lspImportMsg{doc: p.doc, before: before, edits: it.AdditionalTextEdits, enc: p.enc}
	if len(msg.edits) > 0 {
		m.onImport(msg)
		return
	}
	c := p.client
	if c == nil || len(it.Raw) == 0 || !c.ResolvesCompletion() {
		return
	}
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		full, err := c.ResolveCompletion(ctx, it)
		msg.edits, msg.err = full.AdditionalTextEdits, err
		return msg
	})
}

func (m *Model) onImport(msg lspImportMsg) {
	if msg.err != nil {
		m.setError("Could not add the import: " + msg.err.Error())
		return
	}
	if len(msg.edits) == 0 || !slices.Contains(m.docs, msg.doc) {
		return
	}
	// The edits are for the text before the suggestion. Typing on after it
	// is fine, but any change above would put them in the wrong place.
	b := msg.doc.Buf
	lines := strings.Split(msg.before, "\n")
	line := func(i int) []rune {
		if i < 0 || i >= len(lines) {
			return nil
		}
		return []rune(lines[i])
	}
	last := len(lines) - 1
	end := buffer.Pos{Line: last, Col: len([]rune(lines[last]))}
	edits, err := lsp.ToRuneEdits(msg.edits, msg.enc, line)
	ok := err == nil && b.TextRange(buffer.Range{End: b.Clamp(end)}) == msg.before
	for _, e := range edits {
		ok = ok && !end.Less(buffer.Pos{Line: e.EndLine, Col: e.EndCol})
	}
	if !ok {
		m.setError("The import was not added: the text around it changed")
		return
	}
	applyRuneEdits(b, edits)
	msg.doc.WantCol = -1
	m.setStatus("Import added")
}

// completionAfterKey keeps the popup in step with what was just done in
// the editor: typed is the inserted text, cmd the command that ran.
func (m *Model) completionAfterKey(typed, cmd string) {
	d := m.doc()
	if d.blockSel() != nil || len(d.carets()) > 0 { // a suggestion would only go to one line
		m.closeCompletion()
		return
	}
	switch {
	case typed != "":
		r := []rune(typed)
		if len(r) == 1 && isWordRune(r[0]) {
			open := m.lsp.comp != nil && m.filterCompletion()
			switch {
			case m.completionClient(d) == nil:
				if !open {
					m.suggestWords()
				}
			case !open || m.lsp.comp.incomplete:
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
	if p == nil {
		return
	}
	p.box = pickerBox{}
	const extra = 3 // border and the empty row at the bottom
	below, above := len(lines)-1-(cy+1), cy-m.topRows()
	rows := min(len(p.shown), completionRows)
	up := below < rows+extra && above > below
	if up {
		rows = min(rows, above-extra)
	} else {
		rows = min(rows, below-extra)
	}
	if cx < 0 || rows <= 0 {
		return
	}
	// Fewer rows than usual must still show the selected one.
	top := max(0, min(p.top, len(p.shown)-rows))
	if p.sel >= top+rows {
		top = p.sel - rows + 1
	}
	lw, kw, dw := 0, 0, 0
	for _, i := range p.shown {
		it := p.items[i]
		lw = max(lw, view.StringWidth(it.Label))
		kw = max(kw, view.StringWidth(lsp.CompletionKindName(it.Kind)))
		dw = max(dw, view.StringWidth(firstLine(it.Info())))
	}
	lw = min(lw, 40)
	inner := 1 + lw + 2 + kw + 1
	if dw > 0 {
		inner += 1 + min(dw, 30)
	}
	inner = min(inner, m.width-2)
	if inner < 4 {
		return
	}
	var out []string
	for _, i := range p.shown[top : top+rows] {
		it := p.items[i]
		row := " " + view.Fit(it.Label, lw) + "  " + view.Fit(lsp.CompletionKindName(it.Kind), kw)
		if dw > 0 {
			row += "  " + firstLine(it.Info())
		}
		st := m.theme.Panel
		if i == p.shown[p.sel] {
			st = m.theme.PanelSel
		}
		out = append(out, st.SGR()+view.Fit(row, inner)+view.Reset)
	}
	w := inner + 2
	// Align the labels with the start of the completed word.
	x := max(0, cx-(p.doc.Buf.Cursor.Col-p.start)-2)
	x = min(x, max(0, m.width-w))
	y := cy + 1
	if up {
		y = cy - rows - extra
	}
	m.drawPopup(lines, m.frame(out, inner), x, y, w)
	p.box = pickerBox{x: x, y: y, w: w, h: rows + extra, listY: y + 1, listH: rows}
	p.top = top
}

// topRows is the number of rows above the editor that stay visible.
func (m *Model) topRows() int { return m.menuHeight() + 1 }

// completionClick accepts the clicked suggestion; true when the click was
// on the popup.
func (m *Model) completionClick(mo tea.Mouse) bool {
	p := m.lsp.comp
	if p == nil || !p.box.has(mo) {
		return false
	}
	if i := mo.Y - p.box.listY; mo.Button == tea.MouseLeft && i >= 0 && i < p.box.listH {
		p.sel = p.top + i
		m.acceptCompletion()
	}
	return true
}

func (b pickerBox) has(mo tea.Mouse) bool {
	return mo.X >= b.x && mo.X < b.x+b.w && mo.Y >= b.y && mo.Y < b.y+b.h
}
