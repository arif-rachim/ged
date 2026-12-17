//go:build !windows

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// goplsEnv returns PATH and Go settings for a session that runs gopls,
// or skips the test when gopls is missing or -short is set.
func goplsEnv(t *testing.T) []string {
	t.Helper()
	if testing.Short() {
		t.Skip("language server test (-short)")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go not on PATH")
	}
	gopls, err := exec.LookPath("gopls")
	if err != nil {
		gp, _ := execOutput(goBin, "env", "GOPATH")
		cand := filepath.Join(strings.TrimSpace(strings.Split(gp, string(os.PathListSeparator))[0]), "bin", "gopls")
		if _, err := os.Stat(cand); err != nil {
			t.Skip("gopls not installed (go install golang.org/x/tools/gopls@latest)")
		}
		gopls = cand
	}
	env := []string{
		"PATH=" + filepath.Dir(gopls) + string(os.PathListSeparator) + filepath.Dir(goBin) + string(os.PathListSeparator) + "/usr/bin:/bin",
		"GOTOOLCHAIN=local",
		"GOFLAGS=-mod=mod",
	}
	for _, k := range []string{"GOPATH", "GOCACHE", "GOMODCACHE", "GOROOT"} {
		v, _ := execOutput(goBin, "env", k)
		env = append(env, k+"="+strings.TrimSpace(v))
	}
	return env
}

var goProject = map[string]string{
	"go.mod":  "module example.com/demo\n\ngo 1.22\n",
	"main.go": "package main\n\nfunc main() {\n\thello()\n\thello()\n}\n",
	"util.go": "package main\n\n// hello prints a greeting.\nfunc hello() {}\n",
}

// startGopls opens file in a Go project and waits for gopls to be ready.
func startGopls(t *testing.T, args ...string) *Session {
	t.Helper()
	old := waitTimeout
	waitTimeout = 60 * time.Second // gopls may need to load the module first
	t.Cleanup(func() { waitTimeout = old })
	s := Start(t, Options{Files: goProject, Args: args, Env: goplsEnv(t)})
	s.WaitFor("LSP: gopls")
	s.WaitGone("(starting…)")
	return s
}

func TestLSPGoToDefinition(t *testing.T) {
	s := startGopls(t, "main.go:4:3")
	s.WaitCursor(4, 3)
	s.Press("f12")
	s.WaitFor("// hello prints a greeting.")
	s.waitActive("util.go")
	s.WaitCursor(4, 11) // "hello" selected

	s.Press("alt+[") // back
	s.waitActive("main.go")
	s.WaitCursor(4, 3)
}

func TestLSPHover(t *testing.T) {
	s := startGopls(t, "main.go:4:3")
	s.Press("ctrl+k")
	s.WaitFor("func hello()")
	s.WaitFor("hello prints a greeting.")
}

func TestLSPFindUsages(t *testing.T) {
	s := startGopls(t, "util.go:4:7")
	s.Press("alt+f7")
	s.WaitFor("main.go")
	s.WaitFor("2 usages in 1 file")
	s.WaitMatch(`4:2\s+hello\(\)`)
	s.WaitMatch(`5:2\s+hello\(\)`)
	s.Press("down", "enter") // second usage
	s.waitActive("main.go")
	s.WaitCursor(5, 7) // "hello" selected
}

func TestLSPDiagnostics(t *testing.T) {
	s := startGopls(t, "main.go:4:1")
	s.Press("end")
	s.Type("\n\tundefinedThing()")
	s.WaitFor("undefinedThing()")
	s.Press("alt+e")
	s.WaitFor("undefined: undefinedThing")
}

func TestLSPRename(t *testing.T) {
	s := startGopls(t, "main.go:4:3")
	s.Press("f2")
	s.WaitFor("Rename hello to:")
	// The prompt starts with the old name; replace it.
	for range len("hello") {
		s.Press("backspace")
	}
	s.Type("greet")
	s.Press("enter")
	s.WaitFor("greet()")
	s.WaitGone("hello()")
	s.Press("ctrl+s")
	s.WaitFile("main.go", "package main\n\nfunc main() {\n\tgreet()\n\tgreet()\n}\n")
	s.WaitFile("util.go", "package main\n\n// greet prints a greeting.\nfunc greet() {}\n")
}
