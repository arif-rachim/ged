// Package kit holds what every language package fills in: the Support
// record and the small views of the project and the open file that its
// functions get. Language packages (internal/langs/python, ...) import kit;
// internal/langs lists them; internal/app only talks to internal/langs.
package kit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/lsp"
)

// Project is what a language needs to know about the open project.
type Project interface {
	// Root is the project folder.
	Root() string
}

// File is an open, saved file.
type File interface {
	Path() string
	LineCount() int
	Line(i int) string
	Text() string
	// Ancestors are the lines that open the blocks around line (by
	// indentation), outermost first.
	Ancestors(line int) []int
}

// Task is something that can be run: Args in Dir. Name is shown.
type Task struct {
	Name string
	Dir  string
	Args []string
}

// Tool is a program that reads a file on stdin and writes the result.
type Tool struct {
	Name string
	Args []string
	Dir  string
}

// FormatContext is what a formatter is chosen by.
type FormatContext struct {
	Project Project
	File    string
	Lang    *lang.Language
	// Server is true when the language server can format the file.
	Server bool
}

// TemplateSet is a group of live templates. Key is also the name of the
// config section ([templates.<key>]) that can add to or override it.
type TemplateSet struct {
	Key   string
	Langs []*lang.Language
	Items map[string]string
}

// Support is everything ged knows about one language family. Every field is
// optional.
type Support struct {
	Name  string
	Langs []*lang.Language
	// Servers are the language servers, keyed by their Name. A language
	// uses the one named by its Server field.
	Servers []*lsp.Spec
	// Templates are the live templates, most specific first.
	Templates []TemplateSet
	// Formatter is the program that reformats a file; nil when there is
	// none (the language server is used then).
	Formatter func(c FormatContext) *Tool
	// FormatHint is added to "No formatter for X".
	FormatHint string
	// TaskAt is the test, main function or script that starts on a line.
	TaskAt func(p Project, f File, line int) (Task, bool)
	// FileTask runs all tests of a file.
	FileTask func(p Project, f File) (Task, bool)
	// ProjectTasks are what the project offers, seen from the folder dir.
	ProjectTasks func(p Project, dir string) []Task
	// RunMarks reports files whose lines may have a run button.
	RunMarks func(path string) bool
}

// Has reports whether s serves l.
func (s *Support) Has(l *lang.Language) bool {
	for _, x := range s.Langs {
		if x == l {
			return true
		}
	}
	return false
}

// Within reports whether path is dir or inside it.
func Within(dir, path string) bool {
	return path == dir || strings.HasPrefix(path, strings.TrimSuffix(dir, string(filepath.Separator))+string(filepath.Separator))
}

// Nearest is the closest folder from dir up to the project root that has
// one of the files, or "".
func Nearest(p Project, dir string, names ...string) string {
	for Within(p.Root(), dir) {
		for _, n := range names {
			if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
				return dir
			}
		}
		dir = filepath.Dir(dir)
	}
	return ""
}

// LocalBin finds a program installed in the project, from the file's folder
// up to the project root: rel is its path inside a folder
// ("node_modules", ".bin", "prettier").
func LocalBin(p Project, file string, rel ...string) (bin, dir string) {
	root := p.Root()
	for dir := filepath.Dir(file); ; dir = filepath.Dir(dir) {
		if dir != root && !strings.HasPrefix(dir, root+string(filepath.Separator)) {
			return "", ""
		}
		if b, err := exec.LookPath(filepath.Join(append([]string{dir}, rel...)...)); err == nil {
			return b, dir
		}
		if dir == root || dir == filepath.Dir(dir) {
			return "", ""
		}
	}
}

// OnPath is a tool found on PATH, run in the file's folder; nil when absent.
func OnPath(file, name string, args ...string) *Tool {
	if b, err := exec.LookPath(name); err == nil {
		return &Tool{name, append([]string{b}, args...), filepath.Dir(file)}
	}
	return nil
}

// Lookable reports whether p is a program that can be started.
func Lookable(p string) bool { _, err := exec.LookPath(p); return err == nil }

// Prettier is the project's own Prettier, or nil.
func Prettier(c FormatContext) *Tool {
	if b, dir := LocalBin(c.Project, c.File, "node_modules", ".bin", "prettier"); b != "" {
		return &Tool{"Prettier", []string{b, "--stdin-filepath", c.File}, dir}
	}
	return nil
}
