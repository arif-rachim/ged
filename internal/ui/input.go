// Package ui holds small reusable widgets: a one-line input and a
// selectable list used by pickers and result panels.
package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/view"
)

// Input is a single-line text field.
type Input struct {
	Prompt string
	Value  []rune
	Cur    int
}

// String returns the value.
func (in *Input) String() string { return string(in.Value) }

// Set replaces the value and moves the cursor to the end.
func (in *Input) Set(s string) {
	in.Value = []rune(s)
	in.Cur = len(in.Value)
}

// Insert inserts text at the cursor (paste).
func (in *Input) Insert(s string) {
	s = strings.ReplaceAll(s, "\n", " ")
	r := []rune(s)
	v := append([]rune(nil), in.Value[:in.Cur]...)
	v = append(v, r...)
	in.Value = append(v, in.Value[in.Cur:]...)
	in.Cur += len(r)
}

// Handle applies an editing key. It returns true when the value changed and
// handled=false when the key is not an editing key.
func (in *Input) Handle(k tea.Key) (changed, handled bool) {
	switch k.Keystroke() {
	case "backspace", "shift+backspace":
		if in.Cur > 0 {
			in.Value = append(in.Value[:in.Cur-1], in.Value[in.Cur:]...)
			in.Cur--
			return true, true
		}
		return false, true
	case "ctrl+backspace", "alt+backspace", "ctrl+w":
		if in.Cur == 0 {
			return false, true
		}
		i := in.Cur
		for i > 0 && in.Value[i-1] == ' ' {
			i--
		}
		for i > 0 && in.Value[i-1] != ' ' {
			i--
		}
		in.Value = append(in.Value[:i], in.Value[in.Cur:]...)
		in.Cur = i
		return true, true
	case "delete":
		if in.Cur < len(in.Value) {
			in.Value = append(in.Value[:in.Cur], in.Value[in.Cur+1:]...)
			return true, true
		}
		return false, true
	case "left":
		if in.Cur > 0 {
			in.Cur--
		}
		return false, true
	case "right":
		if in.Cur < len(in.Value) {
			in.Cur++
		}
		return false, true
	case "home", "ctrl+a":
		in.Cur = 0
		return false, true
	case "end", "ctrl+e":
		in.Cur = len(in.Value)
		return false, true
	case "ctrl+u":
		in.Value = nil
		in.Cur = 0
		return true, true
	}
	if k.Text != "" && k.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
		in.Insert(k.Text)
		return true, true
	}
	return false, false
}

// Render draws the prompt and value in width cells and returns the cursor
// x position.
func (in *Input) Render(width int, st view.Style) (string, int) {
	prompt := in.Prompt
	pw := view.StringWidth(prompt)
	avail := width - pw - 1
	if avail < 1 {
		avail = 1
	}
	// Scroll the value so the cursor stays visible.
	start := 0
	for view.StringWidth(string(in.Value[start:in.Cur])) > avail {
		start++
	}
	text := string(in.Value[start:])
	cx := pw + view.StringWidth(string(in.Value[start:in.Cur]))
	return st.SGR() + view.Fit(prompt+text, width) + view.Reset, cx
}
