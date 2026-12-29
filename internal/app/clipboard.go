package app

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/ui"
)

// Clipboard is the clipboard shared with other programs.
type Clipboard interface {
	Read() (string, error)
	Write(text string) error
}

// terminalReplyTime is how long Paste waits for a terminal that is asked for
// the clipboard; many never answer.
const terminalReplyTime = 500 * time.Millisecond

// clipState is the way to the clipboard of other programs. Reading it takes
// a moment, so what is typed meanwhile is held back and handled after the
// paste.
type clipState struct {
	sys Clipboard // nil: only ged's own clipboard
	// last is closed when the newest read or write is done; they run in order.
	last chan struct{}

	id      int
	holding bool
	held    []tea.Msg
	target  pasteTarget
	asked   bool // the terminal was asked for this paste
	late    bool // nothing was pasted yet: take the answer when it comes
	silent  bool // the terminal does not answer
}

// pasteTarget is where a paste goes.
type pasteTarget struct {
	doc    *Document
	prompt *prompt
	picker *picker
}

type (
	clipReadMsg struct {
		id   int
		text string
		err  error
	}
	clipTimeoutMsg struct{ id int }
)

func (m *Model) pasteTarget() pasteTarget {
	return pasteTarget{doc: m.doc(), prompt: m.prompt, picker: m.picker}
}

// clipOp runs f after the clipboard work that was started before it.
func (m *Model) clipOp(f func() tea.Msg) {
	prev, done := m.clip.last, make(chan struct{})
	m.clip.last = done
	m.cmd(func() tea.Msg {
		defer close(done)
		if prev != nil {
			<-prev
		}
		return f()
	})
}

// setClipboard makes text the content of the clipboard: ged's own, the
// desktop's, and the terminal's (OSC 52), which also works over SSH.
// block tells that the text was copied as a rectangle.
func (m *Model) setClipboard(text string, block bool) {
	m.clipboard, m.blockClip = text, ""
	if block {
		m.blockClip = text
	}
	m.ownClip = text
	m.cmd(tea.SetClipboard(text))
	if sys := m.clip.sys; sys != nil {
		m.clipOp(func() tea.Msg {
			sys.Write(text) // without one, the terminal has it
			return nil
		})
	}
}

// paste inserts the clipboard where the cursor is: the editor, a prompt or
// the input of a popup.
func (m *Model) paste() {
	c := &m.clip
	if c.sys == nil {
		m.pasteClipboard()
		return
	}
	c.id++
	c.holding, c.asked, c.late = true, false, false
	c.target = m.pasteTarget()
	id, sys := c.id, c.sys
	m.clipOp(func() tea.Msg {
		text, err := sys.Read()
		return clipReadMsg{id, text, err}
	})
}

func (m *Model) onClipRead(msg clipReadMsg) {
	c := &m.clip
	switch {
	case msg.id != c.id || !c.holding:
	case msg.err == nil:
		m.finishPaste(msg.text, true)
	case c.silent:
		m.pasteOwn()
	default:
		c.asked = true
		m.cmd(tea.ReadClipboard)
		m.cmd(tea.Tick(terminalReplyTime, func(time.Time) tea.Msg { return clipTimeoutMsg{msg.id} }))
	}
}

func (m *Model) onClipTimeout(msg clipTimeoutMsg) {
	if c := &m.clip; msg.id == c.id && c.holding {
		c.silent = true
		m.pasteOwn()
	}
}

// onTerminalClipboard takes the terminal's answer. It may come late, when
// the terminal asks the user first.
func (m *Model) onTerminalClipboard(text string) {
	c := &m.clip
	if !c.asked {
		return
	}
	c.asked, c.silent = false, false
	switch {
	case c.holding && text == "": // refused
		m.pasteOwn()
	case c.holding, c.late && text != "":
		m.finishPaste(text, true)
	}
}

// pasteOwn pastes what was copied in ged, as no other clipboard can be read.
func (m *Model) pasteOwn() {
	m.clip.late = m.clipboard == ""
	if m.clip.late {
		m.setError("Cannot read the clipboard here: paste with the terminal's own key (Ctrl+Shift+V, Shift+Insert or Cmd+V)")
	}
	m.finishPaste(m.clipboard, false)
}

// finishPaste pastes text and then handles what was typed meanwhile. shared
// tells that text is from the clipboard of other programs.
func (m *Model) finishPaste(text string, shared bool) {
	c := &m.clip
	c.holding = false
	if shared {
		c.late = false
		if text = unixLines(text); text == "" {
			m.setStatus("There is no text on the clipboard")
		}
	}
	if text != "" && c.target == m.pasteTarget() {
		m.clipboard = text
		m.pasteClipboard()
	}
	held := c.held
	c.held = nil
	for i, msg := range held {
		m.handleInput(msg)
		if c.holding { // another paste
			c.held = append(c.held, held[i+1:]...)
			return
		}
	}
}

// input handles keys, the mouse and pasted text, after a paste that is
// still on its way.
func (m *Model) input(msg tea.Msg) {
	if m.clip.holding {
		m.clip.held = append(m.clip.held, msg)
		return
	}
	m.handleInput(msg)
}

func (m *Model) handleInput(msg tea.Msg) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		m.handleKey(msg)
	case tea.MouseMsg:
		m.handleMouse(msg)
	case tea.PasteMsg:
		m.handlePaste(msg.Content)
	}
}

// pasteClipboard inserts m.clipboard.
func (m *Model) pasteClipboard() {
	if m.clipboard == "" {
		return
	}
	if m.picker != nil || m.prompt != nil {
		m.pasteInput(m.clipboard)
		return
	}
	m.closeCompletion()
	d := m.doc()
	b := d.Buf
	if len(d.carets()) == 0 && d.blockSel() == nil && m.clipboard == m.ownClip && m.clipboard != m.blockClip &&
		!b.HasSelection() && strings.HasSuffix(m.clipboard, "\n") && strings.Count(m.clipboard, "\n") == 1 {
		// A line copied without a selection goes above the current line.
		if m.readOnlyGuard(d) {
			return
		}
		b.Checkpoint()
		b.BeginGroup("")
		l := b.Cursor.Line
		b.Insert(buffer.Pos{Line: l}, m.clipboard)
		b.SetCursor(buffer.Pos{Line: l + 1, Col: b.Cursor.Col}, false)
		b.Checkpoint()
		return
	}
	m.pasteEditor(m.clipboard)
}

// handlePaste takes text pasted by the terminal itself.
func (m *Model) handlePaste(s string) {
	m.closeMenu()
	m.closeCompletion()
	s = unixLines(s)
	if m.picker != nil || m.prompt != nil {
		m.pasteInput(s)
		return
	}
	m.pasteEditor(s)
}

// pasteEditor inserts s at every cursor of the editor.
func (m *Model) pasteEditor(s string) {
	d := m.doc()
	cs := d.carets()
	if len(cs) == 0 {
		m.insertBlock(s)
		return
	}
	if m.readOnlyGuard(d) || s == "" {
		return
	}
	// As many lines as carets: one each, in order.
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	rank := caretOrder(append([]caret{d.mainCaret()}, cs...))
	d.atCarets("", func(i int) {
		if len(lines) == len(cs)+1 {
			m.insertBlock(lines[rank[i]])
		} else {
			m.insertBlock(s)
		}
	})
}

// pasteInput inserts s, as one line, in the input of the open popup.
func (m *Model) pasteInput(s string) {
	s = strings.Trim(s, "\n")
	if p := m.picker; p != nil {
		p.input.Insert(s)
		p.query(p.input.String(), p.tab)
	} else if p := m.prompt; p != nil && !p.noInput {
		p.input.Insert(s)
		m.promptChanged(p)
	}
}

// inputClipboardKey runs copy, cut, paste and select all in the input of a
// popup, with whatever keys they have in the editor. Without a selection,
// copy and cut take the whole input.
func (m *Model) inputClipboardKey(in *ui.Input, key string) (changed, handled bool) {
	cmd, _ := m.keys.Lookup(key)
	switch cmd {
	case "paste":
		m.paste()
	case "select-all":
		in.SelectAll()
	case "copy", "cut":
		if in.Selected() == "" {
			in.SelectAll()
		}
		if s := in.Selected(); s != "" {
			m.setClipboard(s, false)
			if cmd == "cut" {
				return in.DeleteSelection(), true
			}
		}
	default:
		return false, false
	}
	return false, true
}

// unixLines ends every line with a line feed; most terminals send a carriage
// return for every line break of a paste.
func unixLines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}
