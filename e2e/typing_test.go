//go:build !windows

package e2e

import "testing"

func TestTypingHelp(t *testing.T) {
	s := one(t, "a.js", "\n")
	s.Type("user.notnull")
	s.Press("tab")
	s.WaitFor("if (user !== null) {")
	s.Type("save(user")
	s.Press("alt+;")
	s.WaitCursor(3, 3)
	s.Press("up", "alt+w")
	s.WaitFor("Surround with")
	s.Type("try / c")
	s.Press("enter")
	s.WaitFor("} catch (err) {")
	s.GotoLine("3:6")
	s.Press("alt+u")
	s.Save("a.js", "if (user !== null) {\n  try {\n    SAVE(user);\n  } catch (err) {\n    \n  }\n  \n}\n")
}

func TestTagPairAndClipboardHistory(t *testing.T) {
	s := one(t, "a.html", "<div>\n  <p>one</p>\n</div>\n")
	s.GotoLine("1:5")
	for range 3 {
		s.Press("backspace")
	}
	s.Type("main")
	s.WaitFor("</main>")
	s.GotoLine("2:1")
	s.Press("ctrl+c", "down", "ctrl+c", "down", "alt+v")
	s.WaitFor("Clipboard history")
	s.Press("down", "enter")
	s.Save("a.html", "<main>\n  <p>one</p>\n</main>\n  <p>one</p>\n")
}
