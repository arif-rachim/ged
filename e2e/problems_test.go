//go:build !windows

package e2e

import (
	"strings"
	"testing"
)

// xmlProblems has an error on line 2 ("</bb>") and one on line 3 ("<c>").
const xmlProblems = "<a>\n  <b>x</bb>\n  <c>\n</a>\n"

func TestErrorPopupKeys(t *testing.T) {
	s := one(t, "a.xml", xmlProblems)
	s.WaitMatch(`(?m)● 2\s*$`) // the count in the editor's top right corner
	s.Press("f2")
	s.WaitCursor(2, 9)
	s.WaitFor("● </bb> should close <b>")
	s.WaitFor("Alt+Enter show fixes · Esc close")
	s.Press("f2")
	s.WaitFor("● <c> is never closed")
	s.Press("esc")
	s.WaitGone("show fixes")
	s.Press("shift+f2")
	s.WaitCursor(2, 9)
	s.WaitFor("show fixes")
	s.Press("esc")
	s.WaitGone("show fixes")
	s.Press("ctrl+f1")
	s.WaitFor("</bb> should close <b>")
}

func TestErrorPopupMouse(t *testing.T) {
	s := one(t, "a.xml", xmlProblems)
	s.WaitMatch(`(?m)● 2\s*$`)
	x, y := s.Locate("x</bb>")
	s.Move(x+3, y) // on "bb"
	s.WaitFor("● </bb> should close <b>")
	if strings.Contains(s.Screen(), "Esc close") {
		t.Fatal("the mouse popup closes by moving away")
	}
	s.Move(x-3, y-1)
	s.WaitGone("should close")

	// A click on the last mark of the stripe goes to its problem.
	lines := s.Lines()
	for row := len(lines) - 1; row > y; row-- {
		l := lines[row]
		r := []rune(strings.TrimRight(l, " "))
		if len(r) > 0 && r[len(r)-1] == '━' {
			s.Click(len([]rune(l))-1, row)
			s.WaitCursor(3, 4)
			s.WaitFor("<c> is never closed")
			return
		}
	}
	t.Fatalf("no stripe mark below row %d:\n%s", y, s.Screen())
}
