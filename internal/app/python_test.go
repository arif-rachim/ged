package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arif-rachim/ged/internal/langs"
)

// The activated virtual environment reaches the Python server: a package
// installed only there resolves, and basedpyright runs in standard mode.
// (basedpyright finds a .venv in the root by itself, so the environment is
// outside the project here.)
func TestPythonServerUsesProjectVenv(t *testing.T) {
	if testing.Short() {
		t.Skip("integration")
	}
	if _, ok := langs.Specs(nil)["python"].Resolve(); !ok {
		t.Skip("python server not installed")
	}
	root := t.TempDir()
	venv := filepath.Join(t.TempDir(), "env")
	if out, err := exec.Command("python3", "-m", "venv", "--without-pip", venv).CombinedOutput(); err != nil {
		t.Skipf("no venv: %v %s", err, out)
	}
	site, _ := filepath.Glob(filepath.Join(venv, "lib", "python3*", "site-packages"))
	if len(site) == 0 {
		t.Skip("no site-packages")
	}
	os.WriteFile(filepath.Join(site[0], "venvonly.py"), []byte("def hi() -> int:\n    return 1\n"), 0o644)
	main := "import venvonly\n\nvenvonly.hi()\nprint(no_such_name)\n"
	os.WriteFile(filepath.Join(root, "main.py"), []byte(main), 0o644)
	t.Setenv("VIRTUAL_ENV", venv)
	t.Setenv("CONDA_PREFIX", "")

	m, msgs, _ := serverModelIn(t, "python", root, "main.py")
	abs := filepath.Join(root, "main.py")
	pump(t, m, msgs, "problems", func() bool { return len(m.lsp.diags[abs]["python"]) > 0 })
	var got []string
	for _, dg := range m.lsp.diags[abs]["python"] {
		got = append(got, dg.message)
	}
	all := strings.Join(got, " | ")
	if !strings.Contains(all, "no_such_name") {
		t.Fatalf("expected the undefined name: %s", all)
	}
	if strings.Contains(all, "venvonly") {
		t.Errorf("the venv package did not resolve: %s", all)
	}
	if strings.Contains(all, "not used") {
		t.Errorf("basedpyright should be in standard mode: %s", all)
	}
}

// Ctrl+Alt+O sorts imports with Ruff's server.
func TestOptimizeImportsWithRuff(t *testing.T) {
	if _, err := exec.LookPath("ruff"); err != nil {
		t.Skip("ruff not installed")
	}
	m, msgs, drain := serverModel(t, "python", "main.py", map[string]string{
		"pyproject.toml": "[project]\nname = \"x\"\n",
		"main.py":        "import sys\nimport os\n\nprint(os, sys)\n",
	})
	pump(t, m, msgs, "ruff", func() bool {
		for _, c := range m.clients(m.Active()) {
			if c.Name == "ruff" {
				return true
			}
		}
		return false
	})
	m.RunCommand("optimize-imports")
	drain()
	pump(t, m, msgs, "sorted imports", func() bool {
		drain()
		return strings.HasPrefix(m.Active().Buf.Text(), "import os\nimport sys\n")
	})
}
