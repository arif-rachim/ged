package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// runHarness delivers the messages of running programs.
func runHarness(t *testing.T, files map[string]string, open string) (*harness, func(what string, ok func() bool)) {
	h := newHarness(t, files, open)
	msgs := make(chan tea.Msg, 1000)
	h.m.SetSender(func(msg tea.Msg) { msgs <- msg })
	t.Cleanup(h.m.shutdown)
	return h, func(what string, ok func() bool) {
		t.Helper()
		for limit := time.After(60 * time.Second); !ok(); {
			select {
			case msg := <-msgs:
				h.update(msg)
			case <-limit:
				t.Fatalf("timed out: %s\n%s", what, h.screen())
			}
		}
	}
}

func (h *harness) taskNames() string {
	var out []string
	for _, t := range h.m.tasks() {
		out = append(out, t.Name)
	}
	return strings.Join(out, "|")
}

func TestTasksOfProject(t *testing.T) {
	h := newHarness(t, map[string]string{
		"pnpm-lock.yaml":        "",
		"package.json":          "{\n  \"name\": \"dev\",\n  \"scripts\": {\n    \"dev\": \"vite\",\n    \"build\": \"tsc\"\n  },\n  \"devDependencies\": {\n    \"vitest\": \"1\"\n  }\n}\n",
		"src/a.test.ts":         "describe('math', () => {\n  it(\"adds (1+1)\", () => {\n  })\n})\n",
		"py/pyproject.toml":     "[tool.pytest.ini_options]\n",
		"py/tests/test_a.py":    "class TestX:\n    def test_one(self):\n        pass\n\ndef helper():\n    pass\n",
		"go/go.mod":             "module x\n",
		"go/main.go":            "package main\n\nfunc main() {}\n",
		"go/pkg/a_test.go":      "package pkg\n\nfunc TestA(t *testing.T) {\n}\n\nfunc BenchmarkB(b *testing.B) {}\n",
		"node_modules/x/a.json": "",
	}, "package.json")
	if got := h.taskNames(); got != "pnpm run build|pnpm run dev" {
		t.Fatalf("scripts: %s", got)
	}
	at := func(file string, line int) string {
		h.m.openAt(h.path(file), 0, 0, false)
		h.m.Render()
		tk, ok := h.m.taskAt(h.m.doc(), line)
		if !ok {
			return ""
		}
		return relPath(h.m.root, tk.Dir) + "> " + strings.Join(tk.Args, " ")
	}
	for _, c := range []struct {
		file string
		line int
		want string
	}{
		{"package.json", 3, ".> pnpm run dev"},
		{"package.json", 1, ""},
		{"package.json", 7, ""},
		{"src/a.test.ts", 1, `.> vitest run src/a.test.ts -t adds \(1\+1\)`},
		{"go/pkg/a_test.go", 2, "go/pkg> go test -v -run ^TestA$ ."},
		{"go/pkg/a_test.go", 5, "go/pkg> go test -run ^$ -bench ^BenchmarkB$ ."},
		{"go/main.go", 2, "go> go run ."},
		{"py/tests/test_a.py", 4, ""},
	} {
		if got := at(c.file, c.line); got != c.want {
			t.Errorf("%s:%d: %q, want %q", c.file, c.line+1, got, c.want)
		}
	}
	if got := at("py/tests/test_a.py", 1); !strings.HasSuffix(got, "-m pytest tests/test_a.py::TestX::test_one") {
		t.Errorf("pytest: %q", got)
	}
}

func TestRunTestByClick(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go")
	}
	h, wait := runHarness(t, map[string]string{
		"go.mod":    "module x\n\ngo 1.21\n",
		"a_test.go": "package x\n\nimport \"testing\"\n\nfunc TestGood(t *testing.T) {}\n\nfunc TestBad(t *testing.T) {\n\tt.Error(\"oh no\")\n}\n",
	}, "a_test.go")
	h.clickAt(0, ty+6, 0) // the button beside TestBad
	if h.m.run.proc == nil {
		t.Fatalf("not started: %s", h.m.status)
	}
	wait("end", func() bool { return h.m.run.proc == nil })
	p := h.m.run.panel
	if !strings.Contains(p.info, "failed") {
		t.Fatalf("info %q", p.info)
	}
	for i, it := range p.list.Items {
		if strings.Contains(it.Label, "oh no") {
			p.list.Sel = i
		}
		if strings.Contains(it.Label, "TestGood") {
			t.Fatal("ran the other test too")
		}
	}
	h.key(tea.KeyEnter, 0) // opens the line of the failure
	if c := h.m.doc().Buf.Cursor; c.Line != 7 {
		t.Fatalf("went to %v; %+v", c, p.list.Selected())
	}
}

func TestRerunStopsTheOldOne(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	h, wait := runHarness(t, map[string]string{"a.txt": ""}, "a.txt")
	h.m.startTask(task{Name: "server", Dir: h.m.root, Args: []string{"sh", "-c", "echo up $$; sleep 60"}})
	started := func() bool { return len(h.m.run.panel.list.Items) > 1 }
	wait("start", started)
	first := h.m.run.panel.list.Items[1].Label
	h.run("rerun")
	wait("second start", func() bool { return started() && h.m.run.panel.list.Items[1].Label != first })
	h.run("stop-task")
	wait("stop", func() bool { return h.m.run.proc == nil })
	if !strings.Contains(h.m.run.panel.info, "stopped") {
		t.Fatalf("info %q", h.m.run.panel.info)
	}
	h.m.startTask(task{Name: "none", Dir: h.m.root, Args: []string{"no-such-program-x"}})
	if !strings.Contains(h.m.status, "not installed") {
		t.Fatalf("status %q", h.m.status)
	}
}

func TestFileInLine(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"src/a.ts", "a_test.go", "t/test_x.py", "app/[id]/page.tsx"} {
		p := filepath.Join(root, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, nil, 0o644)
	}
	for _, c := range []struct {
		line, file string
		l, col     int
	}{
		{"src/a.ts(3,7): error TS2322: no", "src/a.ts", 2, 6},
		{"src/a.ts:3:7 - error", "src/a.ts", 2, 6},
		{"    a_test.go:8: oh no", "a_test.go", 7, 0},
		{"    at f (" + filepath.Join(root, "src/a.ts") + ":10:2)", "src/a.ts", 9, 1},
		{`  File "` + filepath.Join(root, "t/test_x.py") + `", line 4, in f`, "t/test_x.py", 3, 0},
		{" ❯ app/[id]/page.tsx:5:1", "app/[id]/page.tsx", 4, 0},
		{"http://localhost:5173/", "", 0, 0},
		{"missing.ts:1:1", "", 0, 0},
	} {
		got, ok := fileInLine(c.line, root, root)
		if ok != (c.file != "") || (ok && (got.abs != filepath.Join(root, c.file) || got.line != c.l || got.col != c.col)) {
			t.Errorf("%q: %+v %v", c.line, got, ok)
		}
	}
}
