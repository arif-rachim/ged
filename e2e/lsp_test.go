//go:build !windows

package e2e

import (
	"fmt"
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
	s.Press("shift+f6")
	s.WaitFor("Rename hello to")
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

func TestGoplsCallHierarchy(t *testing.T) {
	s := startGopls(t, "util.go:4:7")
	s.WaitFor("func hello()")
	s.Press("alt+h")
	s.WaitFor("Callers of hello")
	s.WaitFor("1 caller")
	if strings.Contains(s.Screen(), "text match") {
		t.Fatal("gopls is running, so the result should be exact")
	}
}

func TestGoplsUsagesOfVariable(t *testing.T) {
	s := startGopls(t, "main.go")
	s.Press("ctrl+end")
	s.Type("\nvar total = 1\n\nfunc sum() int { return total }\n")
	s.Press("ctrl+s")
	s.Press("ctrl+g")
	s.Type("8:6\n")
	s.WaitCursor(8, 6)
	s.Press("alt+h")
	s.WaitFor("Call hierarchy works on functions")
	s.Press("alt+f7")
	s.WaitFor("Usages of total")
	s.WaitFor("1 usage in 1 file")
	s.WaitMatch(`(?m)│ +sum\s*$`) // grouped by function
}

// The same name in another function is another variable: gopls knows.
func TestGoplsHighlightsOnlyTheSameSymbol(t *testing.T) {
	s := startGopls(t, "util.go")
	s.Press("ctrl+end")
	s.Type("\nfunc a() int { val := 1; return val }\n\nfunc b() int { val := 2; return val }\n")
	s.Press("ctrl+s")
	s.Press("ctrl+g")
	s.Type("6:16\n")
	s.WaitCursor(6, 16)
	// Highlighted cells have another ground than the "f" of "func".
	marked := func(line string) int {
		x0, y := s.Locate(line)
		ground := fmt.Sprint(s.emu.CellAt(x0, y).Style.Bg)
		n := 0
		for x := 0; x < termW; x++ {
			if c := s.emu.CellAt(x, y); c != nil && c.Content == "v" && fmt.Sprint(c.Style.Bg) != ground {
				n++
			}
		}
		return n
	}
	s.waitScreen("highlights", func(string) bool { return marked("func a()") == 2 })
	if n := marked("func b()"); n != 0 {
		t.Fatalf("%d highlights in the other function", n)
	}
}

// Opening a file whose server is missing offers to install it; npm is a
// script that puts a file where the real one would.
func TestInstallMissingServer(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, "bin", "npm"), "#!/bin/sh\nmkdir -p \"$3/node_modules/.bin\"\n"+
		"printf '#!/bin/sh\\nexec sleep 30\\n' > \"$3/node_modules/.bin/tsgo\"\nchmod +x \"$3/node_modules/.bin/tsgo\"\n")
	if err := os.Chmod(filepath.Join(home, "bin", "npm"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := Start(t, Options{
		Files: map[string]string{"a.ts": "let a = 1\n"}, Args: []string{"a.ts"}, Home: home, W: 80,
		InstallPrompt: true, Env: []string{"PATH=" + filepath.Join(home, "bin") + ":/usr/bin:/bin"},
	})
	s.WaitFor("language server (npm)?") // the whole question fits
	time.Sleep(700 * time.Millisecond)  // keys are ignored at first
	s.Type("y")
	s.WaitFor("Installed the JavaScript")
	if _, err := os.Stat(filepath.Join(home, ".data", "ged", "servers", "typescript", "node_modules", ".bin", "tsgo")); err != nil {
		t.Fatal(err)
	}
}

func TestGoplsParameterInfoAndActions(t *testing.T) {
	s := startGopls(t, "util.go")
	s.Press("ctrl+end")
	s.Type("\nfunc twice(number int, label string) int { return number }\n\nvar n = twice(")
	s.WaitFor("│ twice(number int, label string) int │")
	s.Type("1, \"\"")
	s.Press("end")
	s.Press("enter")
	s.Type("var  m  =  strings.ToUpper(\"x\"")
	s.Press("end")
	s.Press("alt+enter")
	s.WaitFor("Add import")
	t.Log("\n" + s.Screen())
	s.Press("enter")
	s.WaitFor("import \"strings\"")
	s.Press("alt+l")
	s.WaitFor("var m = strings.ToUpper(\"x\")")
}
