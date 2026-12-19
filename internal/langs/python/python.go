// Package python is ged's Python support: the language server, ruff/black,
// pytest and the live templates. New PyCharm-like features go here.
package python

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/langs/kit"
	"github.com/arif-rachim/ged/internal/lsp"
)

// Support is Python's entry in internal/langs.
var Support = &kit.Support{
	Name:  "Python",
	Langs: []*lang.Language{lang.Python},
	Servers: []*lsp.Spec{{
		Name:  "python",
		Title: "Python",
		Short: "Python",
		Commands: [][]string{
			{"basedpyright-langserver", "--stdio"},
			{"ty", "server"},
			{"pyright-langserver", "--stdio"},
		},
		RootMarkers: []string{"pyproject.toml", "setup.py", "setup.cfg", ".git"},
		Install:     "pip install basedpyright  (or: uv tool install ty, npm i -g pyright)",
		Packages:    lsp.Packages{Npm: []string{"basedpyright"}, Uv: "basedpyright"},
	}},
	Templates: []kit.TemplateSet{{Key: "python", Langs: []*lang.Language{lang.Python}, Items: map[string]string{
		"def":  "def ${1:name}($2):\n\t$0",
		"cl":   "class ${1:Name}:\n\tdef __init__(self$2):\n\t\t$0",
		"if":   "if $1:\n\t$0",
		"for":  "for ${1:item} in ${2:items}:\n\t$0",
		"try":  "try:\n\t$1\nexcept ${2:Exception} as e:\n\t$0",
		"main": "if __name__ == \"__main__\":\n\t$0",
		"pr":   "print($1)$0",
		"with": "with ${1:open(path)} as ${2:f}:\n\t$0",
	}}},
	Formatter:    formatter,
	FormatHint:   ": install ruff or black",
	TaskAt:       taskAt,
	FileTask:     fileTask,
	ProjectTasks: projectTasks,
	RunMarks:     func(path string) bool { return strings.HasSuffix(path, ".py") },
}

// projectMarkers say where a Python project starts.
var projectMarkers = []string{"pyproject.toml", "pytest.ini", "setup.py", "setup.cfg", "requirements.txt"}

// venvs are the virtual environments ged looks for, in this order.
var venvs = []string{".venv", "venv"}

// Interpreter is the Python of the project that dir is in: a virtual
// environment from dir up to the project root, else python3 (or python).
func Interpreter(p kit.Project, dir string) string {
	for kit.Within(p.Root(), dir) {
		for _, rel := range []string{"bin/python", "Scripts/python.exe"} {
			for _, v := range venvs {
				py := filepath.Join(dir, v, filepath.FromSlash(rel))
				if _, err := os.Stat(py); err == nil {
					return py
				}
			}
		}
		dir = filepath.Dir(dir)
	}
	if _, err := exec.LookPath("python3"); err != nil {
		return "python"
	}
	return "python3"
}

// Root is the Python project dir is in, else the ged project.
func Root(p kit.Project, dir string) string {
	if r := kit.Nearest(p, dir, projectMarkers...); r != "" {
		return r
	}
	return p.Root()
}

func formatter(c kit.FormatContext) *kit.Tool {
	for _, n := range []string{"ruff", "black"} {
		args := map[string][]string{"ruff": {"format", "--stdin-filename", c.File, "-"}, "black": {"-q", "--stdin-filename", c.File, "-"}}[n]
		for _, venv := range venvs {
			if b, dir := kit.LocalBin(c.Project, c.File, venv, "bin", n); b != "" {
				return &kit.Tool{Name: n, Args: append([]string{b}, args...), Dir: dir}
			}
		}
		if t := kit.OnPath(c.File, n, args...); t != nil {
			return t
		}
	}
	return nil
}

var (
	testRe  = regexp.MustCompile(`^\s*(?:async\s+)?def (test\w*)\(`)
	classRe = regexp.MustCompile(`^\s*class (Test\w*)\b`)
)

func isTestFile(base string) bool {
	return strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py")
}

// taskAt runs the pytest test or test class that starts on line.
func taskAt(p kit.Project, f kit.File, line int) (kit.Task, bool) {
	dir, base := filepath.Dir(f.Path()), filepath.Base(f.Path())
	if !strings.HasSuffix(base, ".py") {
		return kit.Task{}, false
	}
	text := f.Line(line)
	m := testRe.FindStringSubmatch(text)
	if m == nil {
		m = classRe.FindStringSubmatch(text)
	}
	if m == nil || !isTestFile(base) {
		return kit.Task{}, false
	}
	root := Root(p, dir)
	id := rel(root, f.Path())
	for _, l := range f.Ancestors(line) {
		if c := classRe.FindStringSubmatch(f.Line(l)); c != nil {
			id += "::" + c[1]
		}
	}
	return kit.Task{Name: m[1], Dir: root, Args: []string{Interpreter(p, dir), "-m", "pytest", id + "::" + m[1]}}, true
}

// fileTask runs every test of a test_*.py file.
func fileTask(p kit.Project, f kit.File) (kit.Task, bool) {
	dir, base := filepath.Dir(f.Path()), filepath.Base(f.Path())
	if !strings.HasPrefix(base, "test_") || !strings.HasSuffix(base, ".py") {
		return kit.Task{}, false
	}
	root := Root(p, dir)
	return kit.Task{Name: base, Dir: root, Args: []string{Interpreter(p, dir), "-m", "pytest", rel(root, f.Path())}}, true
}

func projectTasks(p kit.Project, dir string) []kit.Task {
	if d := kit.Nearest(p, dir, projectMarkers...); d != "" {
		return []kit.Task{{Name: "pytest", Dir: d, Args: []string{Interpreter(p, d), "-m", "pytest"}}}
	}
	return nil
}

// rel is path relative to root with forward slashes, as pytest wants it.
func rel(root, path string) string {
	if r, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(r, "..") {
		return filepath.ToSlash(r)
	}
	return filepath.ToSlash(path)
}
