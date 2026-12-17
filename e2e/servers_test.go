//go:build !windows

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeBin is a folder for PATH with scripts in place of real programs.
func fakeBin(t *testing.T, scripts map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range scripts {
		writeFile(t, filepath.Join(dir, name), "#!/bin/sh\n"+body+"\n")
		if err := os.Chmod(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCheckServersFlag(t *testing.T) {
	if coverDir != "" {
		t.Setenv("GOCOVERDIR", coverDir)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("PATH", "/usr/bin:/bin")
	out, _ := execOutput(gedBin, "-check-servers")
	for _, want := range []string{"Python", "CSS/SCSS", "HTML", "Bash", "npm i -g"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q missing in:\n%s", want, out)
		}
	}
}

func TestDeclineInstallAndServerList(t *testing.T) {
	bin := fakeBin(t, map[string]string{"npm": "exit 1"})
	s := Start(t, Options{Files: map[string]string{"a.css": "a {}\n"}, Args: []string{"a.css"}, InstallPrompt: true, Env: []string{"PATH=" + bin + ":/usr/bin:/bin"}})
	s.WaitFor("language server (npm)?")
	time.Sleep(700 * time.Millisecond)
	s.Type("n")
	s.WaitFor("Later: Code menu")
	s.Run("Install language servers")
	s.WaitFor("Language servers")
	for _, n := range []string{"CSS", "HTML", "Bash", "YAML"} {
		s.WaitFor(n)
	}
	s.Type("CSS")
	s.WaitFirstResult("CSS", "CSS")
	s.Press("enter")
	s.WaitFor("Could not install the CSS")
}

// A missing package is offered; nothing is installed before it is chosen.
func TestSuggestionInstallsPackage(t *testing.T) {
	path := serverPath(t, "tsgo")
	old := waitTimeout
	waitTimeout = 45 * time.Second
	t.Cleanup(func() { waitTimeout = old })
	bin := fakeBin(t, map[string]string{"npm": "echo \"called: $*\" | tee called.txt"})
	s := Start(t, Options{Files: map[string]string{
		"package.json": "{}\n", "tsconfig.json": `{"compilerOptions":{"module":"esnext","moduleResolution":"bundler"},"include":["*"]}`,
		"a.ts": "import { z } from 'zod'\nz.string()\n",
	}, Args: []string{"a.ts"}, Env: []string{"PATH=" + bin + ":" + path}})
	s.WaitFor("Alt+Enter: Install zod")
	if exists(s, "called.txt") {
		t.Fatal("installed without asking")
	}
	s.Press("alt+enter")
	s.WaitMatch(`(?m)│ +Install zod.*│`)
	s.Press("enter")
	s.WaitFor("called: install zod")
	s.WaitFor("✓ done in")
}

func TestProblemsInProject(t *testing.T) {
	old := waitTimeout
	waitTimeout = 60 * time.Second
	t.Cleanup(func() { waitTimeout = old })
	files := map[string]string{"bad/bad.go": "package bad\n\nvar X = missing\n"}
	for k, v := range goProject {
		files[k] = v
	}
	s := Start(t, Options{Files: files, Args: []string{"main.go"}, Env: goplsEnv(t)})
	s.WaitFor("LSP: gopls")
	s.WaitGone("(starting…)")
	for range 30 { // gopls may still be reading the project
		s.Press("alt+E")
		time.Sleep(time.Second)
		if strings.Contains(s.Screen(), "Problems in project") {
			break
		}
	}
	s.WaitFor("Problems in project")
	s.WaitFor("undefined: missing")
	s.WaitFor("bad/bad.go")
}

func TestGoplsImplementationAndType(t *testing.T) {
	s := startGopls(t, "util.go")
	s.Press("ctrl+end")
	s.Paste("\ntype Speaker interface{ Speak() }\n\ntype Dog struct{}\n\nfunc (Dog) Speak() {}\n\nvar rex Dog\n")
	s.Press("ctrl+s")
	s.GotoLine("6:7")
	s.Press("alt+i")
	s.WaitMatch(` 8:\d+ `)
	s.GotoLine("12:6")
	s.Press("alt+t")
	s.WaitMatch(` 8:\d+ `)
}

// Code intelligence still works after a restart of the servers.
func TestRestartServers(t *testing.T) {
	s := startGopls(t, "main.go:4:3")
	s.Run("Restart language servers")
	s.WaitFor("LSP: gopls")
	s.WaitGone("(starting…)")
	s.Press("f12")
	s.waitActive("util.go")
}
