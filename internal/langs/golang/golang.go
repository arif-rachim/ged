// Package golang is ged's Go support: gopls, gofmt, go test / go run and
// the live templates.
package golang

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/langs/kit"
	"github.com/arif-rachim/ged/internal/lsp"
)

// Support is Go's entry in internal/langs.
var Support = &kit.Support{
	Name:  "Go",
	Langs: []*lang.Language{lang.Go, lang.GoMod, lang.GoSum},
	Servers: []*lsp.Spec{{
		Name:        "go",
		Title:       "Go",
		Short:       "Go",
		Commands:    [][]string{{"gopls"}},
		RootMarkers: []string{"go.work", "go.mod"},
		Install:     "go install golang.org/x/tools/gopls@latest",
		Packages:    lsp.Packages{Go: "golang.org/x/tools/gopls"},
		VersionArgs: []string{"version"},
	}},
	Templates: []kit.TemplateSet{{Key: "go", Langs: []*lang.Language{lang.Go}, Items: map[string]string{
		"err":  "if err != nil {\n\treturn ${1:err}\n}$0",
		"fn":   "func ${1:name}($2) $3 {\n\t$0\n}",
		"if":   "if $1 {\n\t$0\n}",
		"fori": "for ${1:i} := 0; i < ${2:n}; i++ {\n\t$0\n}",
		"forr": "for ${1:_}, ${2:v} := range ${3:list} {\n\t$0\n}",
		"main": "func main() {\n\t$0\n}",
		"pl":   "fmt.Println($1)$0",
		"pf":   "fmt.Printf(\"$1\\n\", $2)$0",
		"st":   "type ${1:Name} struct {\n\t$0\n}",
		"test": "func Test${1:Name}(t *testing.T) {\n\t$0\n}",
	}}},
	Formatter: func(c kit.FormatContext) *kit.Tool {
		if c.Lang == lang.Go && !c.Server {
			return kit.OnPath(c.File, "gofmt")
		}
		return nil
	},
	TaskAt:       taskAt,
	FileTask:     fileTask,
	ProjectTasks: projectTasks,
	RunMarks:     func(path string) bool { return strings.HasSuffix(path, ".go") },
}

var (
	testRe = regexp.MustCompile(`^func ((Test|Benchmark|Fuzz|Example)\w*)\(`)
	mainRe = regexp.MustCompile(`^func main\(\)`)
)

// taskAt is the test, benchmark or main function that starts on line.
func taskAt(_ kit.Project, f kit.File, line int) (kit.Task, bool) {
	text := f.Line(line)
	dir, base := filepath.Dir(f.Path()), filepath.Base(f.Path())
	switch {
	case strings.HasSuffix(base, "_test.go"):
		if m := testRe.FindStringSubmatch(text); m != nil && m[1] != "TestMain" {
			args := []string{"go", "test", "-v", "-run", "^" + m[1] + "$", "."}
			if m[2] == "Benchmark" {
				args = []string{"go", "test", "-run", "^$", "-bench", "^" + m[1] + "$", "."}
			}
			return kit.Task{Name: m[1], Dir: dir, Args: args}, true
		}
	case strings.HasSuffix(base, ".go"):
		if mainRe.MatchString(text) && strings.Contains(f.Text(), "package main") {
			return kit.Task{Name: "go run .", Dir: dir, Args: []string{"go", "run", "."}}, true
		}
	}
	return kit.Task{}, false
}

func fileTask(_ kit.Project, f kit.File) (kit.Task, bool) {
	if strings.HasSuffix(f.Path(), "_test.go") {
		return kit.Task{Name: "go test (this folder)", Dir: filepath.Dir(f.Path()), Args: []string{"go", "test", "."}}, true
	}
	return kit.Task{}, false
}

func projectTasks(p kit.Project, here string) []kit.Task {
	var out []kit.Task
	for _, dir := range []string{kit.Nearest(p, here, "go.mod"), p.Root()} {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); dir != "" && err == nil {
			out = append(out,
				kit.Task{Name: "go test ./...", Dir: dir, Args: []string{"go", "test", "./..."}},
				kit.Task{Name: "go build ./...", Dir: dir, Args: []string{"go", "build", "./..."}})
		}
	}
	return out
}
