package e2e

import "testing"

func TestFoldAndSplit(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.go": "package a\n\nfunc f() {\n\thidden()\n}\n\nvar last = 1\n", "b.txt": "other file\n"}, Args: []string{"a.go:3"}, Config: "project_tree = false\n"})
	s.WaitCursor(3, 1)
	s.Send("\x1b-") // Alt+-
	s.WaitGone("hidden()")
	s.WaitFor("func f() { ⋯")
	s.Press("down")
	s.WaitCursor(5, 1)
	s.Press("up")
	s.WaitCursor(3, 1)
	s.Send("\x1b=")
	s.WaitFor("hidden()")
	s.Send("\x1b\\") // Alt+Backslash
	s.WaitFor("goes to the other side")
	s.Press("alt+n")
	s.Type("b.tx")
	s.WaitFor("b.txt")
	s.Press("enter")
	s.WaitFor("other file")
	s.WaitFor("var last = 1")
	s.Send("\x1b|")
	s.WaitGone("var last = 1")
}
