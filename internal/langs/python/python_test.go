package python

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// file is an open file for the tests; Ancestors goes by indentation.
type file struct {
	path  string
	lines []string
}

func (f file) Path() string      { return f.path }
func (f file) LineCount() int    { return len(f.lines) }
func (f file) Line(i int) string { return f.lines[i] }
func (f file) Text() string      { return strings.Join(f.lines, "\n") }
func (f file) Ancestors(line int) []int {
	var out []int
	in := indent(f.lines[line])
	for l := line - 1; l >= 0 && in > 0; l-- {
		if w := indent(f.lines[l]); strings.TrimSpace(f.lines[l]) != "" && w < in {
			out = append([]int{l}, out...)
			in = w
		}
	}
	return out
}

func indent(s string) int { return len(s) - len(strings.TrimLeft(s, " ")) }

func setup(t *testing.T, files map[string]string) (project, func(string) file) {
	t.Helper()
	t.Setenv("VIRTUAL_ENV", "")
	t.Setenv("CONDA_PREFIX", "")
	root := t.TempDir()
	for name, text := range files {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		mode := os.FileMode(0o644)
		if strings.Contains(name, "/bin/") {
			mode = 0o755
		}
		if err := os.WriteFile(p, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	return project(root), func(name string) file {
		data, _ := os.ReadFile(filepath.Join(root, name))
		return file{filepath.Join(root, name), strings.Split(string(data), "\n")}
	}
}

func TestVenvInterpreterAndServerSettings(t *testing.T) {
	p, _ := setup(t, map[string]string{".venv/bin/python": "", "app/main.py": ""})
	py := filepath.Join(string(p), ".venv", "bin", "python")
	if got := Interpreter(p, filepath.Join(string(p), "app")); got != py {
		t.Errorf("interpreter %q", got)
	}
	s := serverSettings(string(p))
	if s["python"].(map[string]any)["pythonPath"] != py {
		t.Errorf("settings %v", s)
	}
	if s["basedpyright"] == nil {
		t.Error("basedpyright should be set to standard without a config")
	}
	os.WriteFile(filepath.Join(string(p), "pyproject.toml"), []byte("[tool.basedpyright]\ntypeCheckingMode = \"strict\"\n"), 0o644)
	if s := serverSettings(string(p)); s["basedpyright"] != nil {
		t.Errorf("the project's own config must win: %v", s)
	}
}

func TestActivatedEnv(t *testing.T) {
	p, _ := setup(t, map[string]string{"x.py": ""})
	env := t.TempDir()
	os.MkdirAll(filepath.Join(env, "bin"), 0o755)
	os.WriteFile(filepath.Join(env, "bin", "python"), nil, 0o755)
	t.Setenv("VIRTUAL_ENV", env)
	if got := Interpreter(p, string(p)); got != filepath.Join(env, "bin", "python") {
		t.Errorf("interpreter %q", got)
	}
}

func TestRunScript(t *testing.T) {
	p, open := setup(t, map[string]string{
		".venv/bin/python": "",
		"tools/gen.py":     "import sys\n\ndef main():\n    pass\n\nif __name__ == \"__main__\":\n    main()\n",
	})
	f := open("tools/gen.py")
	tk, ok := taskAt(p, f, 5)
	if !ok || tk.Dir != filepath.Join(string(p), "tools") || tk.Args[1] != "gen.py" || !strings.HasSuffix(tk.Args[0], ".venv/bin/python") {
		t.Fatalf("main block: %v %v", ok, tk)
	}
	if _, ok := taskAt(p, f, 2); ok {
		t.Error("def main is not a run line")
	}
	if ft, ok := fileTask(p, f); !ok || ft.Name != "python gen.py" {
		t.Errorf("file task %v", ft)
	}
}

func TestUnittestWithoutPytest(t *testing.T) {
	p, open := setup(t, map[string]string{
		".venv/bin/python":   "",
		"setup.py":           "",
		"tests/__init__.py":  "",
		"tests/test_user.py": "import unittest\n\nclass TestUser(unittest.TestCase):\n    def test_name(self):\n        pass\n\ndef test_free():\n    pass\n",
	})
	f := open("tests/test_user.py")
	tk, ok := taskAt(p, f, 3)
	if !ok || strings.Join(tk.Args[1:], " ") != "-m unittest tests.test_user.TestUser.test_name" {
		t.Fatalf("method: %v %v", ok, tk)
	}
	if _, ok := taskAt(p, f, 6); ok {
		t.Error("unittest cannot run a bare function")
	}
	if ft, _ := fileTask(p, f); strings.Join(ft.Args[1:], " ") != "-m unittest tests.test_user" {
		t.Errorf("file: %v", ft)
	}
	// With pytest in the environment the same lines use pytest.
	os.WriteFile(filepath.Join(string(p), ".venv", "bin", "pytest"), nil, 0o755)
	tk, _ = taskAt(p, f, 6)
	if strings.Join(tk.Args[1:], " ") != "-m pytest tests/test_user.py::test_free" {
		t.Errorf("pytest: %v", tk)
	}
}

func TestDjangoRunserver(t *testing.T) {
	p, _ := setup(t, map[string]string{"site/manage.py": "", "site/app/views.py": ""})
	ts := projectTasks(p, filepath.Join(string(p), "site", "app"))
	if len(ts) == 0 || ts[0].Name != "manage.py runserver" || ts[0].Dir != filepath.Join(string(p), "site") {
		t.Errorf("tasks %v", ts)
	}
}

func TestRuffRoot(t *testing.T) {
	p, _ := setup(t, map[string]string{"pkg/pyproject.toml": "", "pkg/a/x.py": ""})
	got := ruffRoot(filepath.Join(string(p), "pkg", "a", "x.py"), string(p), nil)
	if kitHasRuff() && got != filepath.Join(string(p), "pkg") {
		t.Errorf("root %q", got)
	}
}

func kitHasRuff() bool { return ruffRoot(os.TempDir()+"/x.py", os.TempDir(), nil) != "" }

func TestInstallTask(t *testing.T) {
	p, _ := setup(t, map[string]string{".venv/bin/python": "", "pyproject.toml": "", "app/main.py": ""})
	got := InstallTask(p, filepath.Join(string(p), "app"), "requests")
	want := []string{filepath.Join(string(p), ".venv", "bin", "python"), "-m", "pip", "install", "requests"}
	if strings.Join(got.Args, " ") != strings.Join(want, " ") || got.Dir != string(p) {
		t.Errorf("pip: %+v", got)
	}
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "uv"), []byte("#!/bin/sh\n"), 0o755)
	t.Setenv("PATH", bin)
	os.WriteFile(filepath.Join(string(p), "uv.lock"), nil, 0o644)
	if got := InstallTask(p, filepath.Join(string(p), "app"), "requests"); strings.Join(got.Args, " ") != "uv add requests" {
		t.Errorf("uv: %+v", got)
	}
}
