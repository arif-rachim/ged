//go:build !windows

package e2e

import (
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

func TestExtendSelection(t *testing.T) {
	s := one(t, "a.ts", "call(alpha, beta)\n")
	s.GotoLine("1:8")
	s.Press("alt+up")             // alpha
	s.Press("alt+up", "alt+down") // wider and back
	s.Type("x")
	s.WaitFor("call(x, beta)")
	s.Press("alt+up", "alt+up") // x, then all arguments
	s.Press("delete")
	s.Save("a.ts", "call()\n")
}

func TestBrackets(t *testing.T) {
	s := one(t, "a.ts", "call([one, two])\nplain\n")
	s.WaitFor("call([one")
	s.Press("end")
	// Both ends of the pair at the cursor are marked.
	s.waitScreen("marked brackets", func(string) bool {
		plain := s.bg("call([one", 0)
		return s.bg("call([one", 4) != plain && s.bg("two])", 4) != plain && s.bg("call([one", 5) == plain
	})
	s.Press("alt+b")
	s.WaitCursor(1, 5)
	s.Press("alt+b")
	s.WaitCursor(1, 16)
	s.GotoLine("2:3")
	s.waitScreen("no marks", func(string) bool { return s.bg("call([one", 4) == s.bg("call([one", 0) })
}

func TestCursorsAboveBelowAndByClick(t *testing.T) {
	s := one(t, "a.txt", "one\ntwo\nthree\nfour\n")
	s.WaitCursor(1, 1)
	s.Press("ctrl+alt+down", "ctrl+alt+down")
	s.WaitFor("3 cursors")
	s.Press("ctrl+alt+up") // takes the last one back
	s.Press("esc")
	s.WaitGone("cursors")
	s.GotoLine("1:1")
	x, y := s.Locate("three")
	s.ClickMod(x, y, uv.ModAlt)
	s.WaitFor("2 cursors")
	s.Type("- ")
	s.Press("esc")
	s.Save("a.txt", "- one\ntwo\n- three\nfour\n")
}

func TestAllOccurrencesAndUnselect(t *testing.T) {
	s := one(t, "a.txt", "cat dog cat\ncat bird\n")
	s.WaitCursor(1, 1)
	s.Run("Add cursors at all occurrences")
	s.WaitFor("3 cursors")
	s.Press("alt+J")
	s.WaitFor("2 cursors")
	// Copy from every cursor, paste at every cursor.
	s.Press("ctrl+c", "right", "ctrl+v", "esc")
	s.Save("a.txt", "catcat dog catcat\ncat bird\n")
}

func TestClipboardAndLines(t *testing.T) {
	s := one(t, "a.txt", "one\ntwo\n")
	s.WaitCursor(1, 1)
	s.Press("ctrl+d")
	s.Press("ctrl+x") // the whole line without a selection
	s.Press("ctrl+end", "ctrl+v")
	s.Save("a.txt", "one\ntwo\none\n")
	s.Press("ctrl+a", "ctrl+c", "ctrl+end", "ctrl+v")
	s.Save("a.txt", "one\ntwo\none\none\ntwo\none\n")
	s.Press("ctrl+z")
	s.Save("a.txt", "one\ntwo\none\n")
	s.Press("ctrl+shift+z")
	s.Save("a.txt", "one\ntwo\none\none\ntwo\none\n")
}

func TestPasteFromTerminal(t *testing.T) {
	s := one(t, "a.ts", "")
	s.Paste("if (a) {\n  b()\n}\n") // as it is: no indentation or brackets added
	s.Save("a.ts", "if (a) {\n  b()\n}\n")
	s.Press("ctrl+z")
	s.Save("a.ts", "")
	s.Press("ctrl+f")
	s.WaitFor("Find")
	s.Paste("needle\n") // one line in a prompt
	s.WaitFor("needle")
}

func TestWordKeysAndIndent(t *testing.T) {
	s := one(t, "a.ts", "let first = second;\nb;\nc;\n")
	s.WaitCursor(1, 1)
	s.Press("ctrl+right")
	s.Press("ctrl+shift+right")
	s.Press("delete")
	s.Press("end")
	s.Press("ctrl+backspace", "ctrl+backspace")
	s.Type("x;")
	s.Press("ctrl+home")
	s.Press("ctrl+delete")
	s.Press("ctrl+shift+end", "tab")
	s.Press("shift+tab", "tab")
	s.Press("ctrl+home", "shift+tab")
	s.Press("ctrl+s")
	s.waitScreen("indented lines", func(string) bool {
		return contains(s.ReadFile("a.ts"), "= x;\n  b;\n  c;\n")
	})
}

func TestColumnCopyPasteDelete(t *testing.T) {
	s := one(t, "a.txt", "ab1\ncd2\nef3\n")
	x, y := s.Locate("ab1")
	drag := func(x1, y1, x2, y2 int) {
		s.emu.SendMouse(uv.MouseClickEvent{X: x1, Y: y1, Button: uv.MouseLeft, Mod: uv.ModAlt})
		s.emu.SendMouse(uv.MouseMotionEvent{X: x2, Y: y2, Button: uv.MouseLeft, Mod: uv.ModAlt})
		s.emu.SendMouse(uv.MouseReleaseEvent{X: x2, Y: y2, Button: uv.MouseLeft, Mod: uv.ModAlt})
	}
	drag(x, y, x+2, y+2)
	s.WaitFor("3 lines × 2 columns")
	s.Press("ctrl+x")
	s.Press("ctrl+home", "end", "ctrl+v")
	s.Save("a.txt", "1ab\n2cd\n3ef\n")
	drag(x, y, x+1, y+2)
	s.WaitFor("3 lines × 1 column")
	s.Press("delete")
	s.Save("a.txt", "ab\ncd\nef\n")
}

func TestTemplatesWithPlaces(t *testing.T) {
	s := one(t, "a.ts", "", "[templates.javascript]", `todo = "// TODO(${1:me}): $0"`)
	s.Type("fori")
	s.Press("esc", "tab")
	s.WaitFor("for (let i = 0; i <")
	s.Press("tab") // keep i
	s.Type("10")
	s.Press("tab")
	s.Type("run(i);")
	s.WaitFor("for (let i = 0; i < 10; i++) {")
	s.WaitFor("run(i);")
	s.Press("ctrl+a", "delete")
	s.Type("todo") // from the configuration
	s.Press("esc", "tab")
	s.WaitFor("// TODO(me):")
	s.Type("you")
	s.Press("tab")
	s.Type("later")
	s.Save("a.ts", "// TODO(you): later")
}

func TestOccurrencesOfSymbolAreMarked(t *testing.T) {
	s := one(t, "a.ts", "const total = 1\nprint(total)\nsubtotal\n// end\n")
	s.GotoLine("1:8")
	s.waitScreen("marked uses", func(string) bool {
		plain := s.bg("print(total)", 0)
		return s.bg("print(total)", 6) != plain && s.bg("print(total)", 10) != plain && s.bg("subtotal", 3) == plain
	})
	s.GotoLine("4:1")
	s.waitScreen("marks gone", func(string) bool { return s.bg("print(total)", 6) == s.bg("print(total)", 0) })
}

func TestMouseSelection(t *testing.T) {
	s := one(t, "a.txt", "one two three\nfour five\nsix\n")
	x, y := s.Locate("two")
	s.Click(x+1, y)
	s.Click(x+1, y) // double click: the word
	s.Type("2")
	s.WaitFor("one 2 three")
	s.Click(x, y+1)
	s.ClickMod(x+3, y+1, uv.ModShift)
	s.Press("delete")
	s.Press("ctrl+s")
	s.waitScreen("shift+click", func(string) bool {
		return contains(s.ReadFile("a.txt"), "four") && len(s.ReadFile("a.txt")) == len("one 2 three\nfour five\nsix\n")-3
	})
	// A click on the line number selects the line.
	lx, ly := s.Locate("3 six")
	s.Click(lx, ly)
	s.Press("delete")
	s.WaitGone("six")
}

func TestWheelScrollsWithoutMovingCursor(t *testing.T) {
	text := ""
	for range 200 {
		text += "line\n"
	}
	s := one(t, "a.txt", text+"the end\n")
	s.WaitCursor(1, 1)
	s.Wheel(60, 10, 60)
	s.WaitFor("the end")
	s.WaitCursor(1, 1)
	s.Wheel(60, 10, -100)
	s.waitScreen("the top", func(string) bool { return s.Lines()[2] != "" && !contains(s.Screen(), "the end") })
}
