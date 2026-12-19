// Package bash is ged's shell script support: bash-language-server with
// ShellCheck, shfmt and the live templates.
package bash

import (
	"os/exec"

	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/langs/kit"
	"github.com/arif-rachim/ged/internal/lsp"
)

// Support is Bash's entry in internal/langs.
var Support = &kit.Support{
	Name:  "Bash",
	Langs: []*lang.Language{lang.Bash},
	Servers: []*lsp.Spec{{
		Name:        "bash",
		Title:       "Bash",
		Short:       "Bash",
		Commands:    [][]string{{"bash-language-server", "start"}},
		RootMarkers: []string{".git"},
		Install:     "npm i -g bash-language-server  (problems also need shellcheck)",
		Packages:    lsp.Packages{Npm: []string{"bash-language-server", "shellcheck"}},
		OnInstalled: useShellcheck,
		Warm:        []string{"shellcheck"},
	}},
	Templates: []kit.TemplateSet{{Key: "bash", Langs: []*lang.Language{lang.Bash}, Items: map[string]string{
		"if":  "if [[ $1 ]]; then\n\t$0\nfi",
		"for": "for ${1:x} in ${2:list}; do\n\t$0\ndone",
		"fn":  "${1:name}() {\n\t$0\n}",
	}}},
	Formatter: func(c kit.FormatContext) *kit.Tool {
		return kit.OnPath(c.File, "shfmt", "--filename", c.File)
	},
	FormatHint: ": install shfmt",
}

// useShellcheck points the server to the ShellCheck that ged installed
// with it, unless there is one on PATH.
func useShellcheck(s *lsp.Spec) {
	if _, err := exec.LookPath("shellcheck"); err == nil {
		return
	}
	if p := s.InstalledBin("shellcheck"); p != "" {
		s.Settings = map[string]any{"bashIde": map[string]any{"shellcheckPath": p}}
	}
}
