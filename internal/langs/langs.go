// Package langs is the list of ged's language support. Each language family
// has its own package with everything special about it:
//
//	internal/langs/python      Python (basedpyright, ruff/black, pytest)
//	internal/langs/javascript  JS, JSX, TS, TSX (TypeScript server, Prettier, ESLint, npm scripts, Jest/Vitest)
//	internal/langs/golang      Go (gopls, gofmt, go test / go run)
//	internal/langs/bash        shell scripts (bash-language-server, shfmt)
//	internal/langs/web         JSON, CSS, HTML, YAML, Markdown, Tailwind
//
// internal/langs/kit holds the Support record they fill in. Detecting a
// file's language and its indent rules stays in internal/lang.
package langs

import (
	"github.com/arif-rachim/ged/internal/config"
	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/langs/bash"
	"github.com/arif-rachim/ged/internal/langs/golang"
	"github.com/arif-rachim/ged/internal/langs/javascript"
	"github.com/arif-rachim/ged/internal/langs/kit"
	"github.com/arif-rachim/ged/internal/langs/python"
	"github.com/arif-rachim/ged/internal/langs/web"
	"github.com/arif-rachim/ged/internal/lsp"
)

// All is every language family, in the order of the Run list's project
// tasks and of --check-servers. A new family is added here.
var All = []*kit.Support{javascript.Support, golang.Support, python.Support, bash.Support, web.Support}

var none = &kit.Support{}

// For is the support of l; an empty one for languages without any.
func For(l *lang.Language) *kit.Support {
	for _, s := range All {
		if s.Has(l) {
			return s
		}
	}
	return none
}

// Servers are the built-in language servers, in --check-servers order.
func Servers() []*lsp.Spec {
	var out []*lsp.Spec
	for _, s := range All {
		out = append(out, s.Servers...)
	}
	return out
}

// Specs are the language servers by name, with the config's changes.
func Specs(cfg *config.Config) map[string]*lsp.Spec {
	defaults := map[string]*lsp.Spec{}
	for _, s := range Servers() {
		defaults[s.Name] = s
	}
	return lsp.Specs(defaults, cfg)
}

// Title is the name shown for a language server ("Python",
// "JavaScript / TypeScript").
func Title(server string) string {
	for _, s := range Servers() {
		if s.Name == server && s.Title != "" {
			return s.Title
		}
	}
	return server
}

// Templates are the template sets for l, most specific first: the
// language's own ID, then the sets that include it.
func Templates(l *lang.Language) (keys []string, sets []map[string]string) {
	seen := map[string]bool{}
	add := func(k string, items map[string]string) {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
			sets = append(sets, items)
		}
	}
	s := For(l)
	for _, t := range s.Templates {
		if t.Key == l.ID {
			add(t.Key, t.Items)
		}
	}
	if !seen[l.ID] {
		add(l.ID, nil)
	}
	for _, t := range s.Templates {
		for _, x := range t.Langs {
			if x == l {
				add(t.Key, t.Items)
			}
		}
	}
	return keys, sets
}

// FormatHint is added to "No formatter for X".
func FormatHint(l *lang.Language) string {
	if h := For(l).FormatHint; h != "" {
		return h
	}
	switch l {
	case lang.Text, lang.Env, lang.XML:
		return ""
	}
	return ": install Prettier in the project or a language server"
}

// RunMarks reports files whose lines may have a run button.
func RunMarks(path string) bool {
	for _, s := range All {
		if s.RunMarks != nil && s.RunMarks(path) {
			return true
		}
	}
	return false
}

// TaskAt is the test, main function or script that starts on a line.
func TaskAt(p kit.Project, f kit.File, line int) (kit.Task, bool) {
	for _, s := range All {
		if s.TaskAt != nil {
			if t, ok := s.TaskAt(p, f, line); ok {
				return t, true
			}
		}
	}
	return kit.Task{}, false
}

// FileTask runs all tests of a file.
func FileTask(p kit.Project, f kit.File) (kit.Task, bool) {
	for _, s := range All {
		if s.FileTask != nil {
			if t, ok := s.FileTask(p, f); ok {
				return t, true
			}
		}
	}
	return kit.Task{}, false
}

// ProjectTasks are what the project offers, seen from the folder dir.
func ProjectTasks(p kit.Project, dir string) []kit.Task {
	var out []kit.Task
	for _, s := range All {
		if s.ProjectTasks != nil {
			out = append(out, s.ProjectTasks(p, dir)...)
		}
	}
	return out
}

// Formatter is the program that reformats file, or nil.
func Formatter(c kit.FormatContext) *kit.Tool {
	if f := For(c.Lang).Formatter; f != nil {
		return f(c)
	}
	return nil
}
