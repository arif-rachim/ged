// Package config loads ~/.config/ged/config.toml.
package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Autosave settings. Modes combine; Off disables everything.
type Autosave struct {
	Off         bool     `toml:"off"`
	OnFocusLost bool     `toml:"on_focus_lost"`
	OnSwitch    bool     `toml:"on_switch"`
	AfterDelay  bool     `toml:"after_delay"`
	DelayMS     int      `toml:"delay_ms"`
	Exclude     []string `toml:"autosave_exclude"`
}

// Server overrides the command(s) and root markers for one language server
// key ("typescript", "python", "go", "tailwind", ...).
type Server struct {
	// Commands are tried in order; the first whose binary is on PATH wins.
	Commands    [][]string     `toml:"commands"`
	RootMarkers []string       `toml:"root_markers"`
	Settings    map[string]any `toml:"settings"`
	Disabled    bool           `toml:"disabled"`
}

// Config is the whole file.
type Config struct {
	Autosave Autosave `toml:"autosave"`
	HotExit  bool     `toml:"hot_exit"`
	// Keys maps key -> command name. An empty command unbinds the key.
	Keys map[string]string `toml:"keys"`
	// IgnoreDirs are skipped by project search and the symbol index.
	IgnoreDirs []string          `toml:"ignore_dirs"`
	Servers    map[string]Server `toml:"servers"`
	// Templates are live templates: language id -> abbreviation -> text
	// with $1, ${2:default} and $0. An empty text removes a built-in one.
	Templates map[string]map[string]string `toml:"templates"`
	// BackupDir overrides the crash-recovery directory.
	BackupDir string `toml:"backup_dir"`
	// PollInterval in ms for the mtime polling fallback (0 = default 2000).
	PollMS int `toml:"poll_ms"`
	// Mouse turns on mouse support (click, drag to select, wheel). With it
	// on, most terminals still do their own selection with Shift+drag.
	Mouse bool `toml:"mouse"`
	// MenuBar shows the menu bar on the top row.
	MenuBar bool `toml:"menu_bar"`
	// ProjectTree opens the project tree at start-up.
	ProjectTree bool `toml:"project_tree"`
	// FormatOnSave reformats on Ctrl+S (not on autosave); EslintOnSave runs
	// eslint --fix first.
	FormatOnSave bool `toml:"format_on_save"`
	EslintOnSave bool `toml:"eslint_on_save"`
	// FixHints shows the best repair of a problem behind its line.
	FixHints bool `toml:"fix_hints"`
	// StickyLines keeps the starts of the blocks around the first visible
	// line at the top of the editor.
	StickyLines bool `toml:"sticky_lines"`
	// InlayHints shows names of parameters and inferred types in the text,
	// SemanticColors colours names by what they stand for.
	InlayHints     bool `toml:"inlay_hints"`
	SemanticColors bool `toml:"semantic_colors"`
	// IndentGuides draws a thin line for every level of indentation.
	IndentGuides bool `toml:"indent_guides"`
	// UsageCounts shows how often functions and classes are used behind
	// their first line, Breadcrumbs the blocks around the cursor below the
	// editor.
	UsageCounts bool `toml:"usage_counts"`
	Breadcrumbs bool `toml:"breadcrumbs"`
	// ColorPreview shows a sample of colours such as #ff8800,
	// RainbowBrackets colours brackets by depth.
	ColorPreview    bool `toml:"color_preview"`
	RainbowBrackets bool `toml:"rainbow_brackets"`
	// HoverDocs shows documentation when the mouse rests on a name.
	HoverDocs bool `toml:"hover_docs"`
	// SoftWrap continues long lines in the next row. Ruler is the column
	// of the line at the right margin, 0 for none.
	SoftWrap bool `toml:"soft_wrap"`
	Ruler    int  `toml:"ruler"`
	// Theme is "webstorm-dark" (the default) or "classic".
	Theme string `toml:"theme"`
	// InstallPrompt offers to install a missing language server.
	InstallPrompt bool `toml:"install_prompt"`
}

// DefaultIgnoreDirs is the default skip list.
var DefaultIgnoreDirs = []string{"node_modules", ".git", "dist", "build", "__pycache__", ".venv", ".ged"}

// Default returns the built-in configuration.
func Default() *Config {
	return &Config{
		Autosave:       Autosave{OnFocusLost: true, OnSwitch: true, DelayMS: 1000},
		Mouse:          true,
		MenuBar:        true,
		ProjectTree:    true,
		InstallPrompt:  true,
		StickyLines:    true,
		FixHints:       true,
		InlayHints:     true,
		SemanticColors: true,
		IndentGuides:   true,
		UsageCounts:    true, Breadcrumbs: true, ColorPreview: true, RainbowBrackets: true, HoverDocs: true,
		Ruler:      120,
		IgnoreDirs: append([]string(nil), DefaultIgnoreDirs...),
		Keys:       map[string]string{},
		Servers:    map[string]Server{},
	}
}

// Path returns the config file location.
func Path() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "ged", "config.toml")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "ged", "config.toml")
}

// Load reads path over the defaults. A missing file is not an error.
func Load(path string) (*Config, error) {
	c := Default()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if _, err := toml.Decode(string(data), c); err != nil {
		return Default(), err
	}
	if c.Autosave.DelayMS <= 0 {
		c.Autosave.DelayMS = 1000
	}
	return c, nil
}

// StateDir returns ~/.local/state/ged (or the OS equivalent).
func StateDir() string {
	if x := os.Getenv("XDG_STATE_HOME"); x != "" {
		return filepath.Join(x, "ged")
	}
	if d, err := os.UserCacheDir(); err == nil && os.Getenv("HOME") == "" {
		return filepath.Join(d, "ged")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "ged")
}

// DataDir returns ~/.local/share/ged, where ged installs language servers.
func DataDir() string {
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		return filepath.Join(x, "ged")
	}
	if d, err := os.UserCacheDir(); err == nil && os.Getenv("HOME") == "" {
		return filepath.Join(d, "ged", "data")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "ged")
}
