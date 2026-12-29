package app

import (
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/arif-rachim/ged/internal/keymap"
	"github.com/arif-rachim/ged/internal/ui"
	"github.com/arif-rachim/ged/internal/view"
)

// prompt is a popup with one input (go to line, find...) or a question.
type prompt struct {
	input    ui.Input
	noInput  bool // confirm questions: only onKey keys are accepted
	onChange func(s string)
	onSubmit func(s string)
	onCancel func()
	// onKey sees every key first; return true when handled.
	onKey func(key string) bool
	// info is shown below the input (match counter, toggles, keys).
	info func() string
	// keepCursor moves the popup away from the cursor line (find in file).
	keepCursor bool
	// box and answers are from the last render (mouse hit testing).
	box     pickerBox
	answers string
}

// picker is a popup with an input and a result list (Search Everywhere,
// go to file, command palette, definition targets).
type picker struct {
	listed string // the input the list belongs to (Search Everywhere)
	title  string
	input  ui.Input
	list   ui.List
	tabs   []string
	tab    int
	more   int // results not shown
	query  func(q string, tab int)
	accept func(it *ui.Item, newTab bool)
	// onPrefix lets Search Everywhere switch tabs from a typed prefix.
	status string
	seq    int // increases on every query so stale async results are dropped
	// lastRows keeps the scored rows so late LSP results can be merged.
	lastRows []scored
	// onKey sees every key first; return true when handled.
	onKey func(key string) bool
	// waiting: the list is still for an older query; enterQueued: open the
	// first result when it arrives (find in files).
	waiting, enterQueued bool
	// onClick replaces accept for the mouse and keeps the popup open.
	onClick func(it *ui.Item)
	// footer is a line of hints below the list.
	footer func() string
	// box is where the popup was last drawn (mouse hit testing).
	box pickerBox
}

type pickerBox struct{ x, y, w, h, listY, listH int }

// panel is the bottom results panel (find in files, usages, callers).
type panel struct {
	title  string
	list   ui.List
	accept func(it *ui.Item)
	// expand is called with Right/Left on tree panels (call hierarchy).
	expand  func(it *ui.Item, open bool)
	onKey   func(key string) bool
	info    string
	focused bool
	// apply carries out a previewed change (replace in files).
	apply func()
	// applyLabel names it in the panel's menu.
	applyLabel string
}

func (m *Model) openPrompt(p *prompt) {
	m.closeMenu()
	if m.statusErr {
		m.setStatus("") // an old error is not about this prompt
	}
	m.prompt = p
}

func (m *Model) closePrompt() { m.prompt = nil }

// ask shows a one-key question. Keys are lower-case letters; Esc cancels.
func (m *Model) ask(question string, answers map[string]func()) {
	m.openPrompt(&prompt{
		input:   ui.Input{Prompt: question},
		noInput: true,
		onKey: func(key string) bool {
			if f, ok := answers[key]; ok {
				m.closePrompt()
				f()
				return true
			}
			if key == "esc" || key == "ctrl+c" {
				m.closePrompt()
				if f, ok := answers["esc"]; ok {
					f()
				}
				return true
			}
			return true
		},
	})
}

func (m *Model) promptKey(msg tea.KeyPressMsg) {
	p := m.prompt
	key := keymap.FromTea(msg.Key())
	if p.onKey != nil && p.onKey(key) {
		return
	}
	switch key {
	case "esc":
		m.closePrompt()
		if p.onCancel != nil {
			p.onCancel()
		}
		return
	case "enter":
		if p.onSubmit != nil {
			p.onSubmit(p.input.String())
		}
		return
	}
	if p.noInput {
		return
	}
	changed, handled := m.inputClipboardKey(&p.input, key)
	if !handled {
		changed, handled = p.input.Handle(msg.Key())
	}
	if changed {
		m.promptChanged(p)
	}
	if !handled {
		// Let global commands (save, quit...) through.
		if cmd, ok := m.keys.Lookup(key); ok && cmd != "escape" && cmd != "newline" {
			m.runCommand(cmd)
		}
	}
}

func (m *Model) promptChanged(p *prompt) {
	if m.statusErr {
		m.setStatus("")
	}
	if p.onChange != nil {
		p.onChange(p.input.String())
	}
}

func (m *Model) openPicker(p *picker) {
	m.closeMenu()
	m.picker = p
	p.query(p.input.String(), p.tab)
}

func (m *Model) closePicker() { m.picker = nil }

func (m *Model) pickerKey(msg tea.KeyPressMsg) {
	p := m.picker
	key := keymap.FromTea(msg.Key())
	if p.onKey != nil && p.onKey(key) {
		return
	}
	switch key {
	case "esc":
		m.closePicker()
		return
	case "up", "ctrl+p":
		p.list.Move(-1)
		return
	case "down", "ctrl+n":
		p.list.Move(1)
		return
	case "pgup":
		p.list.Move(-10)
		return
	case "pgdown":
		p.list.Move(10)
		return
	case "tab", "shift+tab":
		if len(p.tabs) > 0 {
			d := 1
			if key == "shift+tab" {
				d = len(p.tabs) - 1
			}
			p.tab = (p.tab + d) % len(p.tabs)
			p.query(p.input.String(), p.tab)
		}
		return
	case "enter", "ctrl+enter":
		it := p.list.Selected()
		m.closePicker()
		if it != nil && p.accept != nil {
			p.accept(it, key == "ctrl+enter")
		}
		return
	}
	if cmd, ok := m.keys.Lookup(key); ok && (cmd == "quit" || cmd == "toggle-libraries") {
		m.runCommand(cmd)
		return
	}
	changed, handled := m.inputClipboardKey(&p.input, key)
	if !handled {
		changed, _ = p.input.Handle(msg.Key())
	}
	if changed {
		p.query(p.input.String(), p.tab)
	}
}

func (m *Model) panelKey(msg tea.KeyPressMsg) bool {
	p := m.panel
	key := keymap.FromTea(msg.Key())
	if p.onKey != nil && p.onKey(key) {
		return true
	}
	switch key {
	case "esc":
		if p.focused {
			p.focused = false
		} else {
			m.panel = nil
		}
		return true
	case "up":
		p.list.Move(-1)
		return true
	case "down":
		p.list.Move(1)
		return true
	case "pgup":
		p.list.Move(-10)
		return true
	case "pgdown":
		p.list.Move(10)
		return true
	case "right", "left":
		if p.expand != nil {
			if it := p.list.Selected(); it != nil {
				p.expand(it, key == "right")
			}
		}
		return true
	case "enter":
		if it := p.list.Selected(); it != nil && p.accept != nil {
			p.accept(it)
		}
		return true
	}
	if cmd, _ := m.keys.Lookup(key); cmd == "copy" {
		if it := p.list.Selected(); it != nil {
			m.copyText(it.Label)
		}
		return true
	}
	return false
}

// popupWidth is the outer width of centred popups.
func (m *Model) popupWidth() int {
	w := m.width * 3 / 4
	if w < 40 {
		w = min(m.width, 40)
	}
	return min(w, 120)
}

// frame puts a border around rows that are exactly inner cells wide, with
// an empty row of padding at the bottom.
func (m *Model) frame(rows []string, inner int) []string {
	th := m.theme
	edge := th.PanelEdge.SGR()
	line := strings.Repeat("─", max(0, inner))
	out := make([]string, 0, len(rows)+3)
	out = append(out, edge+"╭"+line+"╮"+view.Reset)
	for _, r := range append(rows[:len(rows):len(rows)], th.Panel.SGR()+strings.Repeat(" ", max(0, inner))) {
		out = append(out, edge+"│"+view.Reset+r+edge+"│"+view.Reset)
	}
	return append(out, edge+"╰"+line+"╯"+view.Reset)
}

// padded puts one panel-coloured cell on both sides of a rendered row.
func (m *Model) padded(row string) string {
	pad := m.theme.Panel.SGR() + " " + view.Reset
	return pad + row + pad
}

// drawPopup lays rows over the screen with the top left corner at (x, y).
func (m *Model) drawPopup(lines, rows []string, x, y, w int) {
	for i, r := range rows {
		if y+i >= 0 && y+i < len(lines) {
			lines[y+i] = overlayLine(lines[y+i], r, x, w, m.width)
		}
	}
}

// renderPicker draws the popup centred over the editor.
func (m *Model) renderPicker(lines []string, top, height int) (int, int) {
	p := m.picker
	th := m.theme
	w := m.popupWidth()
	inner := max(1, w-2)
	cw := max(1, inner-2)
	x := (m.width - w) / 2
	y := top
	// Title and tabs, the chosen one on a lighter ground as in WebStorm's
	// Search Everywhere; the count on the right.
	var sb strings.Builder
	sb.WriteString(th.PanelHead.SGR() + " " + p.title + "  ")
	for i, t := range p.tabs {
		st := th.PanelDim
		if i == p.tab {
			st = th.PanelTab
		}
		sb.WriteString(st.SGR() + " " + t + " " + th.Panel.SGR() + " ")
	}
	sw := view.StringWidth(p.status) + 1
	rows := []string{view.FitANSI(sb.String(), inner-sw, th.Panel) + th.PanelDim.SGR() + view.Fit(p.status+" ", sw) + view.Reset}
	line, cx := p.input.Render(cw, th.Panel, th.Selection)
	rows = append(rows, m.padded(line), th.Separator.SGR()+strings.Repeat("─", inner)+view.Reset)
	var footer []string
	if p.more > 0 {
		footer = append(footer, itoa(p.more)+" more…")
	}
	if p.footer != nil {
		footer = append(footer, p.footer())
	}
	// Border, title, input, line, footer, padding, border.
	listH := max(1, min(height, height*2/3+3)-6-len(footer))
	for _, l := range p.list.Render(cw, listH, th) {
		rows = append(rows, m.padded(l))
	}
	for _, f := range footer {
		rows = append(rows, m.padded(th.PanelDim.SGR()+view.Fit(f, cw)+view.Reset))
	}
	rows = m.frame(rows, inner)
	p.box = pickerBox{x: x, y: y, w: w, h: len(rows), listY: y + 4, listH: listH}
	m.drawPopup(lines, rows, x, y, w)
	return x + 2 + cx, y + 2
}

var answerRe = regexp.MustCompile(`\[(\w)\][^\[]*`)

// renderPrompt draws a prompt as a popup like the pickers: title, input (or
// the answers of a question), hints and errors. It returns the cursor cell.
func (m *Model) renderPrompt(lines []string, top, cursorY int) (int, int) {
	p := m.prompt
	th := m.theme
	w := m.popupWidth()
	inner := max(1, w-2)
	cw := max(1, inner-2)
	text := func(st view.Style, s string) string { return m.padded(st.SGR() + view.Fit(s, cw) + view.Reset) }

	title, answers := strings.TrimRight(p.input.Prompt, ": "), ""
	if p.noInput {
		if i := strings.Index(title, "["); i > 0 {
			title, answers = strings.TrimSpace(title[:i]), title[i:]
		}
	}
	rows := []string{th.PanelHead.SGR() + view.Fit(" "+title, inner) + view.Reset}
	cx := 0
	if p.noInput {
		rows = append(rows, text(th.Panel, ""), text(th.PanelHit, answers))
	} else {
		in := p.input
		in.Prompt = "› "
		var line string
		line, cx = in.Render(cw, th.Panel, th.Selection)
		rows = append(rows, m.padded(line))
		if p.info != nil {
			rows = append(rows, text(th.PanelDim, p.info()))
		}
		if m.statusErr && m.status != "" {
			st := th.Panel
			st.FG = th.Error.FG
			rows = append(rows, text(st, m.status))
		}
	}
	rows = m.frame(rows, inner)
	x, y := (m.width-w)/2, top
	if p.keepCursor && cursorY >= y && cursorY < y+len(rows) {
		y = cursorY + 1 // do not cover the match
	}
	y = max(0, min(y, len(lines)-1-len(rows)))
	p.box = pickerBox{x: x, y: y, w: w, h: len(rows), listY: y + 3, listH: 1}
	p.answers = answers
	m.drawPopup(lines, rows, x, y, w)
	if p.noInput {
		return -1, -1
	}
	return x + 2 + cx, y + 2
}

// promptClick: a click on an answer gives it, a click outside cancels an
// input. A question stays until it is answered.
func (m *Model) promptClick(p *prompt, mo tea.Mouse) {
	b := p.box
	if mo.X < b.x || mo.X >= b.x+b.w || mo.Y < b.y || mo.Y >= b.y+b.h {
		if !p.noInput {
			m.closePrompt()
			if p.onCancel != nil {
				p.onCancel()
			}
		}
		return
	}
	if !p.noInput || mo.Button != tea.MouseLeft || mo.Y != b.listY {
		return
	}
	for _, a := range answerRe.FindAllStringSubmatchIndex(p.answers, -1) {
		label := strings.TrimRight(p.answers[a[0]:a[1]], " ")
		if x := mo.X - b.x - 2; x >= a[0] && x < a[0]+len(label) {
			p.onKey(strings.ToLower(p.answers[a[2]:a[3]]))
			return
		}
	}
}

// overlayLine replaces cells [x, x+w) of an already rendered line.
func overlayLine(bg string, popup string, x, w, total int) string {
	left := ansi.TruncateWc(bg, x, "")
	if lw := ansi.StringWidthWc(left); lw < x {
		left += strings.Repeat(" ", x-lw)
	}
	right := ansi.TruncateLeftWc(bg, x+w, "")
	return left + view.Reset + popup + view.Reset + right
}
