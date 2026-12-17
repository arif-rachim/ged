package app

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/arif-rachim/ged/internal/keymap"
	"github.com/arif-rachim/ged/internal/ui"
	"github.com/arif-rachim/ged/internal/view"
)

// prompt is the one-line input at the bottom (go to line, find, confirm...).
type prompt struct {
	input    ui.Input
	noInput  bool // confirm questions: only onKey keys are accepted
	onChange func(s string)
	onSubmit func(s string)
	onCancel func()
	// onKey sees every key first; return true when handled.
	onKey func(key string) bool
	// info is shown right-aligned (match counter, toggles).
	info func() string
}

// picker is a popup with an input and a result list (Search Everywhere,
// go to file, command palette, definition targets).
type picker struct {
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
}

func (m *Model) openPrompt(p *prompt) {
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
	changed, handled := p.input.Handle(msg.Key())
	if changed && p.onChange != nil {
		p.onChange(p.input.String())
	}
	if !handled {
		// Let global commands (save, quit...) through.
		if cmd, ok := m.keys.Lookup(key); ok && cmd != "escape" && cmd != "newline" {
			m.runCommand(cmd)
		}
	}
}

func (m *Model) openPicker(p *picker) {
	m.picker = p
	p.query(p.input.String(), p.tab)
}

func (m *Model) closePicker() { m.picker = nil }

func (m *Model) pickerKey(msg tea.KeyPressMsg) {
	p := m.picker
	key := keymap.FromTea(msg.Key())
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
	changed, _ := p.input.Handle(msg.Key())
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
	return false
}

// renderPicker draws the popup centred over the editor.
func (m *Model) renderPicker(lines []string, top, height int) (int, int) {
	p := m.picker
	th := m.theme
	w := m.width * 3 / 4
	if w < 40 {
		w = min(m.width, 40)
	}
	if w > 120 {
		w = 120
	}
	h := height * 2 / 3
	if h < 6 {
		h = min(height, 6)
	}
	x := (m.width - w) / 2
	y := top + 1
	rows := make([]string, 0, h)
	// Title + tabs.
	var sb strings.Builder
	sb.WriteString(" " + p.title)
	for i, t := range p.tabs {
		if i == p.tab {
			sb.WriteString("  [" + t + "]")
		} else {
			sb.WriteString("   " + t + " ")
		}
	}
	st := th.PanelSel
	rows = append(rows, st.SGR()+view.Fit(sb.String(), w-len(p.status)-1)+view.Fit(p.status+" ", len(p.status)+1)+view.Reset)
	line, cx := p.input.Render(w, th.Panel)
	rows = append(rows, line)
	listH := h - 2
	if p.more > 0 {
		listH--
	}
	rows = append(rows, p.list.Render(w, listH, th)...)
	p.box = pickerBox{x: x, y: y, w: w, h: len(rows), listY: y + 2, listH: listH}
	if p.more > 0 {
		rows = append(rows, th.PanelDim.SGR()+view.Fit("  "+itoa(p.more)+" more…", w)+view.Reset)
	}
	for i, r := range rows {
		if y+i < len(lines) {
			lines[y+i] = overlayLine(lines[y+i], r, x, w, m.width)
		}
	}
	return x + cx, y + 1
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
