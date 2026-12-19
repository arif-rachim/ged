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
	// Title names the server's languages in messages ("JavaScript /
	// TypeScript"); Short in --check-servers ("JS/JSX/TS/TSX").
	Title, Short string
	// OnInstalled runs when the spec is set up and after ged has installed
	// or updated the server.
	OnInstalled func(s *Spec)
	// Warm are helpers installed with the server that are run once with
	// --version after installing.
	Warm []string
	// SettingsFor adds settings that depend on the server's root folder
	// (the Python interpreter of the project). Settings win over them.
	SettingsFor func(root string) map[string]any
	// Also are the LSP language IDs a Secondary server serves next to
	// their own server; RootFor picks its root for a file, "" for none.
	Also    []string
	RootFor func(file, projectRoot string, ignoreDirs []string) string
	// InitOptionsFor replaces InitOptions when it returns something: options
	// that depend on the root and the program found (where TypeScript's
	// tsserver is).
	InitOptionsFor func(root string, cmd []string) any
	// CanRun reports whether the program found will work; a Secondary
	// server that will not is left out quietly.
	CanRun func(root string, cmd []string) bool
	// OnlyActions makes a Secondary server one that only offers code
	// actions of these kinds (prefixes such as "refactor"): ged ignores its
	// problems, completions and everything else.
	OnlyActions []string
}

// InitOptionsAt are the initialization options for a server started as cmd.
func (s *Spec) InitOptionsAt(root string, cmd []string) any {
	if s.InitOptionsFor != nil {
		if o := s.InitOptionsFor(root, cmd); o != nil {
			return o
		}
	}
	return s.InitOptions
}

// SettingsAt are the settings for a server started in root.
func (s *Spec) SettingsAt(root string) map[string]any {
	if s.SettingsFor == nil {
		return s.Settings
	}
	return MergeSettings(s.SettingsFor(root), s.Settings)
}

// Serves reports whether a Secondary server is for the LSP language ID.
func (s *Spec) Serves(lspID string) bool {
	for _, id := range s.Also {
		if id == lspID {
			return true
		}
	}
	return false
}

// MergeSettings returns base with over laid on top: nested maps are merged,
// anything else in over replaces base.
func MergeSettings(base, over map[string]any) map[string]any {
	if len(base) == 0 {
		return over
	}
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		bm, ok1 := out[k].(map[string]any)
		om, ok2 := v.(map[string]any)
		if ok1 && ok2 {
			out[k] = MergeSettings(bm, om)
		} else {
			out[k] = v
		}
	}
	return out
}

// Installed is called when ged has installed or updated the server.
func (s *Spec) Installed() {
	if s.OnInstalled != nil {
		s.OnInstalled(s)
	}
}

// InstalledBin is a program that ged installed with the server, or "".
func (s *Spec) InstalledBin(name string) string {
	for _, dir := range s.installDirs() {
		if p, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return p
		}
	}
	return ""
}

// Specs merges config overrides into the built-in servers (see
// internal/langs), keyed by name.
func Specs(defaults map[string]*Spec, cfg *config.Config) map[string]*Spec {
	out := map[string]*Spec{}
	for k, s := range defaults {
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
