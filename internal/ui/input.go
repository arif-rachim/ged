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
	// anchor is the other end of the selection while selecting.
	anchor    int
	selecting bool
}

// String returns the value.
func (in *Input) String() string { return string(in.Value) }

// Set replaces the value and moves the cursor to the end.
func (in *Input) Set(s string) {
	in.Value = []rune(s)
	in.Cur = len(in.Value)
	in.selecting = false
}

// SelectAll selects the whole value.
func (in *Input) SelectAll() {
	in.anchor, in.Cur, in.selecting = 0, len(in.Value), true
}

func (in *Input) selection() (start, end int) {
	if !in.selecting {
		return in.Cur, in.Cur
	}
	a := min(in.anchor, len(in.Value))
	return min(a, in.Cur), max(a, in.Cur)
}

// Selected returns the selected text.
func (in *Input) Selected() string {
	a, b := in.selection()
	return string(in.Value[a:b])
}

// DeleteSelection deletes the selected text; false when there is none.
func (in *Input) DeleteSelection() bool {
	a, b := in.selection()
	in.selecting = false
	if a == b {
		return false
	}
	in.Value = append(in.Value[:a:a], in.Value[b:]...)
	in.Cur = a
	return true
}

// move puts the cursor at pos; sel extends the selection to it.
func (in *Input) move(pos int, sel bool) {
	if sel && !in.selecting {
		in.anchor = in.Cur
	}
	in.selecting = sel
	in.Cur = max(0, min(pos, len(in.Value)))
}

// Insert inserts text at the cursor in place of the selection.
func (in *Input) Insert(s string) {
	in.DeleteSelection()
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
	a, b := in.selection()
	switch k.Keystroke() {
	case "backspace", "shift+backspace", "ctrl+backspace", "alt+backspace", "ctrl+w", "delete":
		if in.DeleteSelection() {
			return true, true
		}
	}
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
		if a == b {
			a--
		}
		in.move(a, false)
		return false, true
	case "right":
		if a == b {
			b++
		}
		in.move(b, false)
		return false, true
	case "home", "ctrl+a":
		in.move(0, false)
		return false, true
	case "end", "ctrl+e":
		in.move(len(in.Value), false)
		return false, true
	case "shift+left":
		in.move(in.Cur-1, true)
		return false, true
	case "shift+right":
		in.move(in.Cur+1, true)
		return false, true
	case "shift+home":
		in.move(0, true)
		return false, true
	case "shift+end":
		in.move(len(in.Value), true)
		return false, true
	case "ctrl+u":
		in.Set("")
		return true, true
	}
	if k.Text != "" && k.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
		in.Insert(k.Text)
		return true, true
	}
	return false, false
}

// Render draws the prompt and value in width cells, the selected text on the
// background selBG, and returns the cursor x position.
func (in *Input) Render(width int, st view.Style, selBG int) (string, int) {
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
	a, b := in.selection()
	if a, b = max(a, start), max(b, start); a == b {
		return st.SGR() + view.Fit(prompt+text, width) + view.Reset, cx
	}
	sel := st
	sel.BG = selBG
	line := st.SGR() + prompt + string(in.Value[start:a]) + sel.SGR() + string(in.Value[a:b]) + view.Reset + st.SGR() + string(in.Value[b:])
	return view.FitANSI(line, width, st) + view.Reset, cx
}
