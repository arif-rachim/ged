// Package python is ged's Python support: the language server and its
// interpreter, Ruff (lint and format) or black, running scripts, pytest or
// unittest, Django's runserver and the live templates. New PyCharm-like
// features go here.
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
		SettingsFor: serverSettings,
	}, {
		// Ruff's own server: its lint rules (PyCharm's inspections), fix
		// all and organize imports. Only started when ruff is installed.
		Name:        "ruff",
		Title:       "Ruff",
		Short:       "Python lint",
		Commands:    [][]string{{"ruff", "server"}},
		Secondary:   true,
		Also:        []string{"python"},
		RootFor:     ruffRoot,
		Install:     "pip install ruff  (or: uv tool install ruff)",
		VersionArgs: []string{"--version"},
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

// Interpreter is the Python of the project that dir is in (see Env), else
// python3 (or python).
func Interpreter(p kit.Project, dir string) string {
	if py, ok := Env(p, dir); ok {
		return py
	}
	if _, err := exec.LookPath("python3"); err != nil {
		return "python"
	}
	return "python3"
}

// Env finds the project's own Python: a virtual environment from dir up to
// the project root (.venv, venv), else the activated one ($VIRTUAL_ENV,
// then $CONDA_PREFIX).
func Env(p kit.Project, dir string) (string, bool) {
	for kit.Within(p.Root(), dir) {
		for _, rel := range []string{"bin/python", "Scripts/python.exe"} {
			for _, v := range venvs {
				if py := filepath.Join(dir, v, filepath.FromSlash(rel)); exists(py) {
					return py, true
				}
			}
		}
		dir = filepath.Dir(dir)
	}
	for _, env := range []string{"VIRTUAL_ENV", "CONDA_PREFIX"} {
		if v := os.Getenv(env); v != "" {
			for _, rel := range []string{"bin/python", "python.exe", "Scripts/python.exe"} {
				if py := filepath.Join(v, filepath.FromSlash(rel)); exists(py) {
					return py, true
				}
			}
		}
	}
	return "", false
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// project is a kit.Project for a folder.
type project string

func (p project) Root() string { return string(p) }

// serverSettings tell the language server which Python the project uses,
// so packages in its virtual environment resolve, and keep basedpyright
// as quiet as PyCharm unless the project configures it.
func serverSettings(root string) map[string]any {
	out := map[string]any{}
	if py, ok := Env(project(root), root); ok {
		out["python"] = map[string]any{"pythonPath": py}
	}
	if !configured(root) {
		out["basedpyright"] = map[string]any{"analysis": map[string]any{"typeCheckingMode": "standard"}}
	}
	return out
}

// configured reports a project that sets up pyright itself.
func configured(root string) bool {
	if exists(filepath.Join(root, "pyrightconfig.json")) {
		return true
	}
	data, _ := os.ReadFile(filepath.Join(root, "pyproject.toml"))
	return strings.Contains(string(data), "[tool.basedpyright") || strings.Contains(string(data), "[tool.pyright")
}

// ruffRoot is the folder Ruff runs in: the nearest one with Ruff's or the
// project's config, else the ged project. "" when ruff is not installed.
func ruffRoot(file, projectRoot string, _ []string) string {
	if _, err := exec.LookPath("ruff"); err != nil {
		return ""
	}
	p := project(projectRoot)
	if !kit.Within(projectRoot, file) {
		return filepath.Dir(file)
	}
	if r := kit.Nearest(p, filepath.Dir(file), "ruff.toml", ".ruff.toml", "pyproject.toml"); r != "" {
		return r
	}
	return projectRoot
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
	mainRe  = regexp.MustCompile(`^if\s+__name__\s*==\s*['"]__main__['"]\s*:`)
)

func isTestFile(base string) bool {
	return strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py")
}

// script runs a file the way PyCharm does: its own folder is the working
// directory.
func script(p kit.Project, file string) kit.Task {
	dir, base := filepath.Dir(file), filepath.Base(file)
	return kit.Task{Name: "python " + base, Dir: dir, Args: []string{Interpreter(p, dir), base}}
}

// usesUnittest: neither the interpreter nor the project has pytest, so
// tests run with the standard library's unittest.
func usesUnittest(p kit.Project, dir, py string) bool {
	if root := Root(p, dir); exists(filepath.Join(root, "pytest.ini")) || exists(filepath.Join(root, "conftest.py")) {
		return false
	}
	if data, _ := os.ReadFile(filepath.Join(Root(p, dir), "pyproject.toml")); strings.Contains(string(data), "[tool.pytest") {
		return false
	}
	if filepath.IsAbs(py) {
		bin := filepath.Dir(py)
		return !exists(filepath.Join(bin, "pytest")) && !exists(filepath.Join(bin, "pytest.exe"))
	}
	return !kit.Lookable("pytest")
}

// taskAt runs the script whose main block starts on line, or the test or
// test class there.
func taskAt(p kit.Project, f kit.File, line int) (kit.Task, bool) {
	dir, base := filepath.Dir(f.Path()), filepath.Base(f.Path())
	if !strings.HasSuffix(base, ".py") {
		return kit.Task{}, false
	}
	text := f.Line(line)
	if mainRe.MatchString(text) {
		return script(p, f.Path()), true
	}
	m := testRe.FindStringSubmatch(text)
	if m == nil {
		m = classRe.FindStringSubmatch(text)
	}
	if m == nil || !isTestFile(base) {
		return kit.Task{}, false
	}
	root, py := Root(p, dir), Interpreter(p, dir)
	var classes []string
	for _, l := range f.Ancestors(line) {
		if c := classRe.FindStringSubmatch(f.Line(l)); c != nil {
			classes = append(classes, c[1])
		}
	}
	if usesUnittest(p, dir, py) {
		if len(classes) == 0 && !classRe.MatchString(text) {
			return kit.Task{}, false // unittest only runs methods of TestCase classes
		}
		id := strings.Join(append(append([]string{module(root, f.Path())}, classes...), m[1]), ".")
		return kit.Task{Name: m[1], Dir: root, Args: []string{py, "-m", "unittest", id}}, true
	}
	id := strings.Join(append(append([]string{rel(root, f.Path())}, classes...), m[1]), "::")
	return kit.Task{Name: m[1], Dir: root, Args: []string{py, "-m", "pytest", id}}, true
}

// fileTask runs every test of a test file, or runs any other Python file.
func fileTask(p kit.Project, f kit.File) (kit.Task, bool) {
	dir, base := filepath.Dir(f.Path()), filepath.Base(f.Path())
	if !strings.HasSuffix(base, ".py") {
		return kit.Task{}, false
	}
	if !isTestFile(base) {
		return script(p, f.Path()), true
	}
	root, py := Root(p, dir), Interpreter(p, dir)
	if usesUnittest(p, dir, py) {
		return kit.Task{Name: base, Dir: root, Args: []string{py, "-m", "unittest", module(root, f.Path())}}, true
	}
	return kit.Task{Name: base, Dir: root, Args: []string{py, "-m", "pytest", rel(root, f.Path())}}, true
}

// projectTasks: Django's runserver, and all tests.
func projectTasks(p kit.Project, dir string) []kit.Task {
	var out []kit.Task
	if d := kit.Nearest(p, dir, "manage.py"); d != "" {
		out = append(out, kit.Task{Name: "manage.py runserver", Dir: d, Args: []string{Interpreter(p, d), "manage.py", "runserver"}})
	}
	if d := kit.Nearest(p, dir, projectMarkers...); d != "" {
		py := Interpreter(p, d)
		if usesUnittest(p, d, py) {
			out = append(out, kit.Task{Name: "unittest", Dir: d, Args: []string{py, "-m", "unittest"}})
		} else {
			out = append(out, kit.Task{Name: "pytest", Dir: d, Args: []string{py, "-m", "pytest"}})
		}
	}
	return out
}

// module is the dotted module name of a file below root, as unittest wants
// it ("tests.test_user").
func module(root, path string) string {
	return strings.ReplaceAll(strings.TrimSuffix(rel(root, path), ".py"), "/", ".")
}

// rel is path relative to root with forward slashes, as pytest wants it.
func rel(root, path string) string {
	if r, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(r, "..") {
		return filepath.ToSlash(r)
	}
	return filepath.ToSlash(path)
}

// InstallTask adds a package to the project the way it is managed: uv,
// Poetry or Pipenv by their lock files, else pip of the project's Python.
func InstallTask(p kit.Project, dir, name string) kit.Task {
	for _, x := range []struct {
		file string
		args []string
	}{
		{"uv.lock", []string{"uv", "add"}},
		{"poetry.lock", []string{"poetry", "add"}},
		{"Pipfile", []string{"pipenv", "install"}},
	} {
		if d := kit.Nearest(p, dir, x.file); d != "" {
			if _, err := exec.LookPath(x.args[0]); err == nil {
				return kit.Task{Name: "install " + name, Dir: d, Args: append(x.args, name)}
			}
		}
	}
	return kit.Task{Name: "install " + name, Dir: Root(p, dir), Args: []string{Interpreter(p, dir), "-m", "pip", "install", name}}
}
