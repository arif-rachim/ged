package lsp

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/arif-rachim/ged/internal/config"
	"github.com/arif-rachim/ged/internal/walk"
)

// Spec describes one language server.
type Spec struct {
	Name        string
	Commands    [][]string // tried in order; first found on PATH wins
	RootMarkers []string   // in priority order; each is searched up the tree before the next
	// FileDirFallback: with no marker found use the file's folder instead of
	// the project root.
	FileDirFallback bool
	Secondary       bool // never primary (Tailwind)
	Install         string
	Packages        Packages // what ged installs itself
	Dir             string   // where ged installs it
	Settings        map[string]any
	InitOptions     any
	VersionArgs     []string
	// SharedDir is the server whose folder has the same npm package.
	SharedDir string
}

// Installed is called when ged has installed or updated the server.
func (s *Spec) Installed() {
	if s.Name == "bash" {
		s.useShellcheck()
	}
}

// useShellcheck points the bash server to the ShellCheck that ged installed
// with it, unless there is one on PATH.
func (s *Spec) useShellcheck() {
	if _, err := exec.LookPath("shellcheck"); err == nil {
		return
	}
	if p := s.shellcheck(); p != "" {
		s.Settings = map[string]any{"bashIde": map[string]any{"shellcheckPath": p}}
	}
}

// shellcheck is the ShellCheck installed with the bash server, or "".
func (s *Spec) shellcheck() string {
	for _, dir := range s.installDirs() {
		if p, err := exec.LookPath(filepath.Join(dir, "shellcheck")); err == nil {
			return p
		}
	}
	return ""
}

// tsHints turns on the inlay hints WebStorm shows: names of parameters
// before literals, and inferred types.
var tsHints = map[string]any{"inlayHints": map[string]any{
	"parameterNames":           map[string]any{"enabled": "literals"},
	"parameterTypes":           map[string]any{"enabled": true},
	"variableTypes":            map[string]any{"enabled": true},
	"propertyDeclarationTypes": map[string]any{"enabled": true},
	"functionLikeReturnTypes":  map[string]any{"enabled": true},
	"enumMemberValues":         map[string]any{"enabled": true},
}}

var goSettings = map[string]any{
	"semanticTokens": true,
	"hints": map[string]any{"parameterNames": true, "assignVariableTypes": true, "rangeVariableTypes": true,
		"constantValues": true, "functionTypeParameters": true, "compositeLiteralFields": true},
}

// DefaultSpecs are the built-in servers, keyed by the language's Server
// field (see internal/lang) plus "tailwind".
var DefaultSpecs = map[string]*Spec{
	"typescript": {
		Name: "typescript",
		Commands: [][]string{
			{"tsgo", "--lsp", "--stdio"},
			{"typescript-language-server", "--stdio"},
			{"vtsls", "--stdio"},
		},
		RootMarkers: []string{"tsconfig.json", "jsconfig.json", "package.json"},
		Install:     "npm i -g @typescript/native-preview  (or: npm i -g typescript typescript-language-server)",
		Packages:    Packages{Npm: []string{"@typescript/native-preview"}},
		VersionArgs: []string{"--version"},
		Settings:    map[string]any{"typescript": tsHints, "javascript": tsHints, "js/ts": tsHints},
		InitOptions: map[string]any{"preferences": map[string]any{
			"includeInlayParameterNameHints": "literals", "includeInlayFunctionParameterTypeHints": true,
			"includeInlayVariableTypeHints": true, "includeInlayFunctionLikeReturnTypeHints": true,
			"includeInlayPropertyDeclarationTypeHints": true, "includeInlayEnumMemberValueHints": true,
		}},
	},
	"python": {
		Name: "python",
		Commands: [][]string{
			{"basedpyright-langserver", "--stdio"},
			{"ty", "server"},
			{"pyright-langserver", "--stdio"},
		},
		RootMarkers: []string{"pyproject.toml", "setup.py", "setup.cfg", ".git"},
		Install:     "pip install basedpyright  (or: uv tool install ty, npm i -g pyright)",
		Packages:    Packages{Npm: []string{"basedpyright"}, Uv: "basedpyright"},
	},
	"json": {
		Name:            "json",
		Commands:        [][]string{{"vscode-json-language-server", "--stdio"}},
		RootMarkers:     []string{".git"},
		FileDirFallback: true,
		Install:         "npm i -g vscode-langservers-extracted",
		Packages:        Packages{Npm: []string{"vscode-langservers-extracted"}},
		InitOptions:     map[string]any{"provideFormatter": true},
		Settings:        map[string]any{"json": map[string]any{"validate": map[string]any{"enable": true}}},
	},
	"css": {
		Name:            "css",
		Commands:        [][]string{{"vscode-css-language-server", "--stdio"}},
		RootMarkers:     []string{".git"},
		FileDirFallback: true,
		Install:         "npm i -g vscode-langservers-extracted",
		Packages:        Packages{Npm: []string{"vscode-langservers-extracted"}},
		SharedDir:       "json",
		InitOptions:     map[string]any{"provideFormatter": true},
		Settings: map[string]any{
			"css":  map[string]any{"validate": true},
			"scss": map[string]any{"validate": true},
		},
	},
	"html": {
		Name:            "html",
		Commands:        [][]string{{"vscode-html-language-server", "--stdio"}},
		RootMarkers:     []string{".git"},
		FileDirFallback: true,
		Install:         "npm i -g vscode-langservers-extracted",
		Packages:        Packages{Npm: []string{"vscode-langservers-extracted"}},
		SharedDir:       "json",
		InitOptions:     map[string]any{"provideFormatter": true, "embeddedLanguages": map[string]any{"css": true, "javascript": true}},
	},
	"yaml": {
		Name:        "yaml",
		Commands:    [][]string{{"yaml-language-server", "--stdio"}},
		RootMarkers: []string{".git"},
		Install:     "npm i -g yaml-language-server",
		Packages:    Packages{Npm: []string{"yaml-language-server"}},
		Settings: map[string]any{"yaml": map[string]any{
			"schemaStore": map[string]any{"enable": true, "url": "https://www.schemastore.org/api/json/catalog.json"},
			"validate":    true, "hover": true, "completion": true,
		}},
	},
	"go": {
		Name:        "go",
		Commands:    [][]string{{"gopls"}},
		RootMarkers: []string{"go.work", "go.mod"},
		Install:     "go install golang.org/x/tools/gopls@latest",
		Packages:    Packages{Go: "golang.org/x/tools/gopls"},
		VersionArgs: []string{"version"},
		Settings:    map[string]any{"gopls": goSettings},
		InitOptions: goSettings,
	},
	"bash": {
		Name:        "bash",
		Commands:    [][]string{{"bash-language-server", "start"}},
		RootMarkers: []string{".git"},
		Install:     "npm i -g bash-language-server  (problems also need shellcheck)",
		Packages:    Packages{Npm: []string{"bash-language-server", "shellcheck"}},
	},
	"markdown": {
		Name:        "markdown",
		Commands:    [][]string{{"marksman", "server"}},
		RootMarkers: []string{".marksman.toml", ".git"},
		Install:     "download marksman from https://github.com/artempyanykh/marksman/releases",
		VersionArgs: []string{"--version"},
	},
	"tailwind": {
		Name:      "tailwind",
		Commands:  [][]string{{"tailwindcss-language-server", "--stdio"}},
		Secondary: true,
		Install:   "npm i -g @tailwindcss/language-server",
		Packages:  Packages{Npm: []string{"@tailwindcss/language-server"}},
		Settings: map[string]any{"tailwindCSS": map[string]any{
			"validate": true, "hovers": true, "suggestions": true, "codeActions": true,
			"emmetCompletions": false, "classAttributes": []string{"class", "className", "ngClass", "class:list"},
			"lint": map[string]any{"cssConflict": "warning", "invalidApply": "error", "invalidScreen": "error",
				"invalidVariant": "error", "invalidConfigPath": "error", "invalidTailwindDirective": "error",
				"recommendedVariantOrder": "warning"},
			"experimental": map[string]any{}, "includeLanguages": map[string]any{},
		}},
		VersionArgs: []string{"--version"},
	},
}

// TailwindLangs are the language IDs Tailwind serves.
var TailwindLangs = map[string]bool{"html": true, "javascriptreact": true, "typescriptreact": true, "javascript": true, "typescript": true, "css": true, "scss": true}

// Specs merges config overrides into the defaults.
func Specs(cfg *config.Config) map[string]*Spec {
	out := map[string]*Spec{}
	for k, s := range DefaultSpecs {
		cp := *s
		dir := k
		if s.SharedDir != "" {
			dir = s.SharedDir
		}
		cp.Dir = filepath.Join(config.DataDir(), "servers", dir)
		cp.Installed()
		out[k] = &cp
	}
	if cfg == nil {
		return out
	}
	for k, o := range cfg.Servers {
		s, ok := out[k]
		if !ok {
			s = &Spec{Name: k, RootMarkers: []string{".git"}}
			out[k] = s
		}
		if o.Disabled {
			delete(out, k)
			continue
		}
		if len(o.Commands) > 0 {
			s.Commands = o.Commands
		}
		if len(o.RootMarkers) > 0 {
			s.RootMarkers = o.RootMarkers
		}
		if o.Settings != nil {
			s.Settings = o.Settings
		}
	}
	return out
}

// Resolve returns the first command whose binary exists, on PATH or else
// among the servers ged installed.
func (s *Spec) Resolve() ([]string, bool) {
	for _, c := range s.Commands {
		if len(c) == 0 {
			continue
		}
		if p, err := exec.LookPath(c[0]); err == nil {
			out := append([]string{p}, c[1:]...)
			return out, true
		}
	}
	return s.resolveInstalled()
}

// FindRoot looks for the spec's markers from the file's folder upwards. Each
// marker is tried over the whole chain before the next (go.work beats
// go.mod). Falls back to projectRoot, or the file's folder.
func (s *Spec) FindRoot(file, projectRoot string) string {
	dir := filepath.Dir(file)
	for _, mk := range s.RootMarkers {
		for d := dir; ; d = filepath.Dir(d) {
			if _, err := os.Stat(filepath.Join(d, mk)); err == nil {
				return d
			}
			if d == filepath.Dir(d) {
				break
			}
		}
	}
	if s.FileDirFallback || projectRoot == "" {
		return dir
	}
	if rel, err := filepath.Rel(projectRoot, file); err == nil && !strings.HasPrefix(rel, "..") {
		return projectRoot
	}
	return dir
}

var tailwindConfigs = []string{"tailwind.config.js", "tailwind.config.ts", "tailwind.config.cjs", "tailwind.config.mjs"}

// TailwindRoot returns the Tailwind root for file: the folder holding a
// tailwind.config.*, or (Tailwind v4) the nearest package.json folder when
// a CSS file in the project imports "tailwindcss". Empty means no Tailwind.
func TailwindRoot(file, projectRoot string, ignoreDirs []string) string {
	for d := filepath.Dir(file); ; d = filepath.Dir(d) {
		for _, c := range tailwindConfigs {
			if _, err := os.Stat(filepath.Join(d, c)); err == nil {
				return d
			}
		}
		if d == projectRoot || d == filepath.Dir(d) {
			break
		}
	}
	if projectRoot == "" || !cssImportsTailwind(projectRoot, ignoreDirs) {
		return ""
	}
	for d := filepath.Dir(file); ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "package.json")); err == nil {
			return d
		}
		if d == projectRoot || d == filepath.Dir(d) {
			break
		}
	}
	return projectRoot
}

func cssImportsTailwind(root string, ignoreDirs []string) bool {
	found := false
	n := 0
	stop := errStop{}
	_ = walk.Walk(root, ignoreDirs, func(p string) error {
		n++
		if n > 5000 {
			return stop
		}
		switch filepath.Ext(p) {
		case ".css", ".scss", ".pcss":
		default:
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for i := 0; sc.Scan() && i < 200; i++ {
			l := sc.Text()
			if strings.Contains(l, `@import "tailwindcss`) || strings.Contains(l, `@import 'tailwindcss`) {
				found = true
				return stop
			}
		}
		return nil
	})
	return found
}

type errStop struct{}

func (errStop) Error() string { return "stop" }

// Version runs the binary with its version flag (best effort).
func (s *Spec) Version(bin string) string {
	args := s.VersionArgs
	if len(args) == 0 {
		args = []string{"--version"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	if err != nil {
		return "?"
	}
	line := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	if len(line) > 60 {
		line = line[:60]
	}
	return line
}
