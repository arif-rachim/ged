//go:build !windows

package e2e

import (
	"testing"
	"time"
)

func TestInsight(t *testing.T) {
	old := waitTimeout
	waitTimeout = 60 * time.Second
	t.Cleanup(func() { waitTimeout = old })
	s := Start(t, Options{Files: map[string]string{
		"go.mod":  "module example.com/demo\n\ngo 1.22\n",
		"main.go": "package main\n\nfunc main() {\n\ttotal := add(1, 2)\n\tprintln(total)\n}\n",
		"util.go": "package main\n\n// add sums.\nfunc add(first, second int) int {\n\treturn first + second\n}\n",
	}, Args: []string{"main.go:4:12"}, Env: goplsEnv(t)})
	s.WaitFor("total int := add(first: 1, second: 2)")
	s.Run("Quick definition")
	s.WaitFor("util.go:4")
	s.WaitFor("return first + second")
	s.Press("esc")
	s.WaitGone("return first")

	// The name changes in the text while it is typed, the file after Enter.
	s.GotoLine("5:11")
	s.Press("shift+f6")
	s.WaitFor("Rename total to")
	s.Type("sum")
	s.WaitFor("println(sum")
	s.WaitFor("sum int := add(")
	s.Press("enter")
	s.WaitFor("2 occurrences in 1 file")
	s.Save("main.go", "package main\n\nfunc main() {\n\tsum := add(1, 2)\n\tprintln(sum)\n}\n")

	s.Run("Show or hide inlay hints")
	s.WaitFor("sum := add(1, 2)")
}
