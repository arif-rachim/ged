//go:build !windows

package e2e

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

// Helpers on top of harness_test.go for tests of whole features.

// Run starts a command by its title from the command palette.
func (s *Session) Run(title string) {
	s.t.Helper()
	s.Press("alt+a")
	s.WaitTab("Actions")
	s.Type(title)
	s.WaitFirstResult(title, title)
	s.Press("enter")
	s.waitScreen("the palette to close", func(string) bool { return !s.tabChosen("Actions") })
}

// GotoLine moves the cursor with the go to line prompt ("3:5").
func (s *Session) GotoLine(at string) {
	s.t.Helper()
	s.Press("ctrl+g")
	s.WaitFor("Go to line[:column]")
	s.Type(at + "\n")
	s.WaitGone("Go to line[:column]")
}

// RightClick opens the context menu of the place where text is.
func (s *Session) RightClick(text string) {
	s.t.Helper()
	x, y := s.Locate(text)
	s.emu.SendMouse(uv.MouseClickEvent{X: x + 1, Y: y, Button: uv.MouseRight})
	s.emu.SendMouse(uv.MouseReleaseEvent{X: x + 1, Y: y, Button: uv.MouseRight})
	time.Sleep(50 * time.Millisecond)
}

// Choose clicks an entry of the open menu. The last match counts, because a
// menu is drawn over text that may say the same.
func (s *Session) Choose(label string) {
	s.t.Helper()
	s.WaitFor("│  " + label)
	x, y := s.Locate("│  " + label)
	s.Click(x+3, y)
}

// ClickMod clicks with a modifier key held.
func (s *Session) ClickMod(x, y int, mod uv.KeyMod) {
	s.t.Helper()
	s.emu.SendMouse(uv.MouseClickEvent{X: x, Y: y, Button: uv.MouseLeft, Mod: mod})
	s.emu.SendMouse(uv.MouseReleaseEvent{X: x, Y: y, Button: uv.MouseLeft, Mod: mod})
	time.Sleep(50 * time.Millisecond)
}

// Wheel turns the mouse wheel n notches down (up when negative).
func (s *Session) Wheel(x, y, n int) {
	s.t.Helper()
	b := uv.MouseWheelDown
	if n < 0 {
		b, n = uv.MouseWheelUp, -n
	}
	for range n {
		s.emu.SendMouse(uv.MouseWheelEvent{X: x, Y: y, Button: b})
		time.Sleep(10 * time.Millisecond)
	}
}

// Paste sends text the way a terminal pastes it.
func (s *Session) Paste(text string) {
	s.t.Helper()
	s.Send("\x1b[200~" + strings.ReplaceAll(text, "\n", "\r") + "\x1b[201~")
}

// bg is the background colour n cells after the start of text.
func (s *Session) bg(text string, n int) color.Color {
	s.t.Helper()
	x, y := s.Locate(text)
	if c := s.emu.CellAt(x+n, y); c != nil {
		return c.Style.Bg
	}
	return nil
}

// Save saves and waits until the file has the text.
func (s *Session) Save(name, want string) {
	s.t.Helper()
	s.Press("ctrl+s")
	s.WaitFile(name, want)
}

// one starts ged with a single file and waits until it is shown.
func one(t *testing.T, name, text string, config ...string) *Session {
	t.Helper()
	s := Start(t, Options{Files: map[string]string{name: text}, Args: []string{name}, Config: strings.Join(config, "\n")})
	s.waitActive(name)
	return s
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

func exists(s *Session, name string) bool {
	_, err := os.Stat(filepath.Join(s.Root, name))
	return err == nil
}

func init() {
	for k, v := range map[string]string{
		"alt+up": "\x1b[1;3A", "alt+down": "\x1b[1;3B",
		"alt+shift+up": "\x1b[1;4A", "alt+shift+down": "\x1b[1;4B",
		"ctrl+alt+up": "\x1b[1;7A", "ctrl+alt+down": "\x1b[1;7B",
		"ctrl+alt+shift+up": "\x1b[1;8A", "ctrl+alt+shift+down": "\x1b[1;8B",
		"ctrl+left": "\x1b[1;5D", "ctrl+right": "\x1b[1;5C",
		"ctrl+shift+left": "\x1b[1;6D", "ctrl+shift+right": "\x1b[1;6C",
		"shift+pgdown": "\x1b[6;2~", "ctrl+shift+end": "\x1b[1;6F",
		"ctrl+backspace": "\x1b[127;5u", "ctrl+delete": "\x1b[3;5~",
		"shift+f10": "\x1b[21;2~", "shift+f11": "\x1b[23;2~", "ctrl+f2": "\x1b[1;5Q",
		"ctrl+shift+f": "\x1b[102;6u", "ctrl+shift+z": "\x1b[122;6u",
	} {
		namedKeys[k] = v
	}
}
