package e2e

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestRunScript(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("no npm")
	}
	s := Start(t, Options{Files: map[string]string{
		"package.json": "{\n  \"scripts\": {\n    \"hello\": \"echo it-works && sleep 30\"\n  }\n}\n",
		"a.txt":        "text\n",
	}, Args: []string{"a.txt"}, LeavePATH: true})
	s.WaitFor("text")
	s.Press("alt+x")
	s.WaitFor("npm run hello")
	s.Press("enter")
	s.WaitFor("running…")
	s.WaitFor("│it-works")
	s.Press("ctrl+c")
	s.WaitFor("stopped after")
}

// goRun starts ged on a Go project where go itself can be run.
func goRun(t *testing.T, files map[string]string, args ...string) *Session {
	t.Helper()
	if testing.Short() {
		t.Skip("runs go test (-short)")
	}
	old := waitTimeout
	waitTimeout = 60 * time.Second // go may have to compile the standard library
	t.Cleanup(func() { waitTimeout = old })
	s := Start(t, Options{Files: files, Args: args, Env: goplsEnv(t)})
	s.waitActive(strings.Split(args[0], ":")[0])
	return s
}

func TestRunGoTests(t *testing.T) {
	s := goRun(t, map[string]string{
		"go.mod":    "module x\n\ngo 1.21\n",
		"a_test.go": "package x\n\nimport \"testing\"\n\nfunc TestGood(t *testing.T) {}\n\nfunc TestBad(t *testing.T) {\n\tt.Error(\"oh no\")\n}\n",
	}, "a_test.go:5:3")
	s.WaitFor("▶")
	s.Press("alt+X") // the test at the cursor
	s.WaitFor("Run: TestGood")
	s.WaitFor("✓ done in")
	s.Press("esc")
	x, y := s.Locate("▶  7")
	s.Click(x, y)
	s.WaitFor("Run: TestBad")
	s.WaitFor("✗ failed in")
	s.WaitFor("oh no")
	// A click on the place in the output opens it.
	x, y = s.Locate("a_test.go:8")
	s.Click(x+1, y)
	s.Click(x+1, y)
	s.WaitMatch(` 8:\d+ `)
	// Repair it and run the same test again.
	s.GotoLine("8:1")
	s.Press("end")
	for range len(`t.Error("oh no")`) {
		s.Press("backspace")
	}
	s.Press("shift+f10")
	s.WaitFor("✓ done in")
}

func TestStopAndShowRun(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.txt": "text\n"}, Args: []string{"a.txt"}})
	s.WaitFor("text")
	s.Run("Stop")
	s.WaitFor("Nothing is running")
	s.Press("alt+x")
	s.WaitFor("Nothing to run")
}
