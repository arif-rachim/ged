package app

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// fakeClipboard is a clipboard shared with other programs.
type fakeClipboard struct {
	text string
	err  error
}

func (f *fakeClipboard) Read() (string, error) { return f.text, f.err }
func (f *fakeClipboard) Write(s string) error {
	if f.err == nil {
		f.text = s
	}
	return f.err
}

func clipHarness(t *testing.T, text, onClipboard string) (*harness, *fakeClipboard) {
	h := newHarness(t, map[string]string{"a.txt": text}, "a.txt")
	sys := &fakeClipboard{text: onClipboard}
	h.m.clip.sys = sys
	return h, sys
}

func (h *harness) wantBuf(want string) {
	h.t.Helper()
	if got := h.m.Active().Buf.Text(); got != want {
		h.t.Fatalf("text %q, want %q", got, want)
	}
}

func TestPasteFromOtherProgram(t *testing.T) {
	h, sys := clipHarness(t, "one\n", "a\r\nb")
	h.ctrl('v')
	h.wantBuf("a\nbone\n")
	// A line of another program goes where the cursor is, a line copied in
	// ged above the current one.
	sys.text = "x\n"
	h.ctrl('v')
	h.wantBuf("a\nbx\none\n")
	h.key(tea.KeyEnd, 0)
	h.ctrl('c')
	if sys.text != "one\n" {
		t.Fatalf("copied %q", sys.text)
	}
	h.ctrl('v')
	h.wantBuf("a\nbx\none\none\n")
	sys.text = "" // a picture
	h.ctrl('v')
	h.wantBuf("a\nbx\none\none\n")
	if !strings.Contains(h.m.Status(), "no text") {
		t.Fatalf("status %q", h.m.Status())
	}
}

func TestClipboardInFind(t *testing.T) {
	h, sys := clipHarness(t, "one two three\n", "two")
	h.ctrl('f')
	h.ctrl('v')
	if got := h.m.prompt.input.String(); got != "two" {
		t.Fatalf("input %q", got)
	}
	if b := h.m.Active().Buf; b.TextRange(b.Selection()) != "two" {
		t.Fatal("the match is not selected")
	}
	h.key(tea.KeyLeft, tea.ModShift)
	h.ctrl('c')
	if sys.text != "o" {
		t.Fatalf("copied %q", sys.text)
	}
	h.ctrl('a')
	h.ctrl('x')
	if sys.text != "two" || h.m.prompt.input.String() != "" {
		t.Fatalf("cut %q, left %q", sys.text, h.m.prompt.input.String())
	}
	h.key(tea.KeyInsert, tea.ModShift)
	h.key(tea.KeyEscape, 0)
	h.ctrl('f') // the last query is selected: a paste replaces it
	sys.text = "three\n"
	h.ctrl('v')
	if got := h.m.prompt.input.String(); got != "three" {
		t.Fatalf("input %q", got)
	}
	h.wantBuf("one two three\n")
}

func TestClipboardInPicker(t *testing.T) {
	h, sys := clipHarness(t, "one\n", "a.txt")
	h.m.RunCommand("goto-file")
	h.ctrl('v')
	if got := h.m.picker.input.String(); got != "a.txt" {
		t.Fatalf("input %q", got)
	}
	sys.text = ""
	h.ctrl('c')
	if sys.text != "a.txt" {
		t.Fatalf("copied %q", sys.text)
	}
	h.wantBuf("one\n")
}

func TestPasteAnswersNoQuestion(t *testing.T) {
	h, _ := clipHarness(t, "one\n", "two")
	h.m.ask("Sure? [Y]es [N]o", map[string]func(){"y": func() {}})
	h.update(tea.PasteMsg{Content: "two"})
	h.wantBuf("one\n")
}

func TestTerminalPasteAtEveryCursor(t *testing.T) {
	h, _ := clipHarness(t, "one\ntwo\n", "")
	h.m.RunCommand("add-caret-below")
	h.update(tea.PasteMsg{Content: "1\r2"})
	h.wantBuf("1one\n2two\n")
}

func TestCopyFromTree(t *testing.T) {
	h, sys := clipHarness(t, "one\n", "")
	h.m.RunCommand("toggle-project-tree")
	h.ctrl('c')
	if !h.m.tree.focused || sys.text != "a.txt" {
		t.Fatalf("copied %q", sys.text)
	}
}

// What is typed while the clipboard is read comes after the paste.
func TestTypingWaitsForPaste(t *testing.T) {
	h, _ := clipHarness(t, "", "ab")
	h.m.syncCmds = false
	h.ctrl('v')
	h.typeText("c")
	h.ctrl('v')
	h.typeText("d")
	h.wantBuf("")
	h.m.Update(clipReadMsg{id: h.m.clip.id, text: "ab"})
	h.wantBuf("abc")
	h.m.Update(clipReadMsg{id: h.m.clip.id, text: "ab"})
	h.wantBuf("abcabd")
}

func TestPasteThroughTerminal(t *testing.T) {
	h, sys := clipHarness(t, "", "")
	sys.err = errors.New("none")
	h.m.syncCmds = false
	read := func() { h.m.Update(clipReadMsg{id: h.m.clip.id, err: sys.err}) }

	h.ctrl('v')
	read()
	h.m.Update(tea.ClipboardMsg{Content: "x"})
	h.wantBuf("x")

	// No answer: what was copied in ged, and no more waiting.
	h.ctrl('v')
	read()
	h.m.Update(clipTimeoutMsg{h.m.clip.id})
	h.wantBuf("xx")
	h.ctrl('v')
	read()
	h.wantBuf("xxx")

	// Nothing to paste: say how, and take a late answer once.
	h.m.clipboard, h.m.clip.silent = "", false
	h.ctrl('v')
	read()
	h.m.Update(clipTimeoutMsg{h.m.clip.id})
	if !strings.Contains(h.m.Status(), "Ctrl+Shift+V") {
		t.Fatalf("status %q", h.m.Status())
	}
	h.m.Update(tea.ClipboardMsg{Content: "y"})
	h.m.Update(tea.ClipboardMsg{Content: "y"})
	h.wantBuf("xxxy")
}
