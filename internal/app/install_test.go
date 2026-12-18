package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// installHarness has a fake npm (a shell script) and no other tools.
func installHarness(t *testing.T, npm string) *harness {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	bin := filepath.Join(home, "bin")
	os.MkdirAll(bin, 0o755)
	if npm != "" {
		if err := os.WriteFile(filepath.Join(bin, "npm"), []byte("#!/bin/sh\n"+npm), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	h := newHarness(t, map[string]string{"a.ts": "let a = 1\n", "b.ts": "let b = 1\n"}, "a.ts")
	h.update(lspFailedMsg{name: "typescript", msg: "not installed"})
	return h
}

const fakeNpm = `[ "$1 $2" = "install --prefix" ] || exit 9
/bin/mkdir -p "$3/node_modules/.bin"
echo '#!/bin/sh' > "$3/node_modules/.bin/tsgo"
/bin/chmod +x "$3/node_modules/.bin/tsgo"
`

func TestInstallServerWhenAsked(t *testing.T) {
	h := installHarness(t, fakeNpm)
	if h.m.prompt == nil || !strings.Contains(h.m.prompt.input.Prompt, "JavaScript / TypeScript") {
		t.Fatalf("no question, status %q", h.m.Status())
	}
	h.typeText("y") // typed before the question could be read
	if h.m.prompt == nil || len(h.m.lsp.install.running) != 0 {
		t.Fatal("a key typed as the question opened answered it")
	}
	h.clock.t = h.clock.t.Add(time.Second)
	h.typeText("y")
	s := h.m.lsp.specs["typescript"]
	if cmd, ok := s.Resolve(); !ok || !s.Managed() || !strings.HasPrefix(cmd[0], os.Getenv("XDG_DATA_HOME")) {
		t.Fatalf("resolved %v, status %q", cmd, h.m.Status())
	}
	if !strings.HasPrefix(h.m.Status(), "Installed") || h.m.prompt != nil {
		t.Fatalf("status %q", h.m.Status())
	}
	if got := h.m.doc().Buf.Text(); got != "let a = 1\n" {
		t.Fatalf("text changed: %q", got)
	}
}

func TestInstallFailureIsShown(t *testing.T) {
	h := installHarness(t, "echo 'npm error code E404' >&2\necho 'npm error 404 Not Found' >&2\nexit 1\n")
	h.clock.t = h.clock.t.Add(time.Second)
	h.typeText("y")
	if s := h.m.Status(); !strings.Contains(s, "Could not install") || !strings.Contains(s, "404 Not Found") {
		t.Fatalf("status %q", s)
	}
	if h.m.prompt != nil {
		t.Fatal("asked again after a failure")
	}
}

func TestInstallDeclined(t *testing.T) {
	h := installHarness(t, fakeNpm)
	h.clock.t = h.clock.t.Add(time.Second)
	h.typeText("v")
	if !installDeclined("typescript") || installDeclined("go") {
		t.Fatal("answer not remembered")
	}
	h.m = h.newModel("a.ts")
	h.update(lspFailedMsg{name: "typescript", msg: "not installed"})
	if h.m.prompt != nil {
		t.Fatal("asked again in the next session")
	}
}

func TestNoInstallQuestionWithoutNpm(t *testing.T) {
	h := installHarness(t, "")
	if h.m.prompt != nil {
		t.Fatal("offered something it cannot do")
	}
	h.m.RunCommand("install-servers")
	scr := strings.Join(h.m.Render(), "\n")
	for _, want := range []string{"needs npm or uv", "needs go", "install by hand"} {
		if !strings.Contains(scr, want) {
			t.Errorf("list lacks %q", want)
		}
	}
}
