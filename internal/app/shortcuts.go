package app

import (
	"sort"
	"strings"

	"github.com/arif-rachim/ged/internal/keymap"
	"github.com/arif-rachim/ged/internal/symbols"
	"github.com/arif-rachim/ged/internal/ui"
)

// shortcutSection groups commands in the shortcut help (F1). Bound commands
// that no section names land in "Other", so new commands and [keys] from the
// config still show up.
type shortcutSection struct {
	title string
	cmds  []string
}

var shortcutSections = []shortcutSection{
	{"File and tabs", []string{"new-file", "open-folder", "recent-projects", "save", "save-all", "close-tab", "close-other-tabs", "next-tab", "prev-tab", "switch-tab",
		"move-tab-left", "move-tab-right", "reload-from-disk", "local-history", "rename-file", "delete-file", "undo-file-operation", "quit"}},
	{"Editing", []string{"undo", "redo", "copy", "cut", "paste", "select-all", "duplicate-line", "move-lines-up", "move-lines-down", "toggle-comment", "complete-statement", "surround-with", "join-lines", "toggle-case", "paste-from-history",
		"newline", "backspace", "delete", "delete-word-left", "delete-word-right", "indent", "unindent", "escape"}},
	{"Cursor and selection", []string{
		"move-left", "move-right", "move-up", "move-down", "move-word-left", "move-word-right",
		"move-home", "move-end", "move-page-up", "move-page-down", "page-up", "page-down", "move-doc-start", "move-doc-end",
		"select-left", "select-right", "select-up", "select-down", "select-word-left", "select-word-right",
		"select-home", "select-end", "select-page-up", "select-page-down", "select-doc-start", "select-doc-end",
		"extend-selection", "shrink-selection", "select-next-occurrence", "unselect-occurrence", "select-all-occurrences",
		"add-caret-above", "add-caret-below", "goto-bracket", "fold", "unfold", "fold-all", "unfold-all", "toggle-soft-wrap"}},
	{"Search", []string{"find", "replace", "next-result", "prev-result", "find-in-files", "replace-in-files",
		"undo-replace-in-files", "goto-line"}},
	{"Navigation", []string{"search-everywhere", "goto-file", "goto-class", "goto-symbol", "file-structure",
		"command-palette", "nav-back", "nav-forward", "toggle-bookmark", "show-bookmarks", "toggle-libraries"}},
	{"Code intelligence", []string{"show-actions", "goto-definition", "goto-implementation", "goto-type", "find-usages", "show-callers", "rename-symbol", "hover", "complete",
		"parameter-info", "reformat", "fix-eslint",
		"next-problem", "prev-problem", "show-error-description", "quick-definition", "show-diagnostics", "show-project-problems", "show-todos", "install-servers", "restart-servers"}},
	{"Run", []string{"run", "run-at-cursor", "rerun", "stop-task", "show-run"}},
	{"Git", []string{"git-commit", "git-log", "git-file-log", "git-blame", "git-diff", "show-change", "revert-change", "next-change", "prev-change"}},
	{"Tool windows", []string{"toggle-project-tree", "reveal-in-project-tree", "switch-pane", "split-right", "unsplit"}},
	{"Help", []string{"show-shortcuts", "show-menu"}},
}

// contextShortcuts are keys handled inside a prompt or popup rather than by
// the keymap, so they cannot be rebound and are listed as fixed text.
var contextShortcuts = [][2]string{
	{"Match case (find prompts)", "Alt+C"},
	{"Whole word (find prompts)", "Alt+W"},
	{"Regex (find prompts)", "Alt+X"},
	{"File mask (find in files)", "Alt+M"},
	{"Apply replace in files (preview)", "Ctrl+Enter, Alt+Enter"},
	{"Show all results in a panel (find in files)", "Alt+Enter, Ctrl+Enter"},
	{"Switch scope (Search Everywhere)", "Tab, Shift+Tab"},
	{"Open in new tab (popups)", "Ctrl+Enter"},
	{"Move in lists (popups)", "Up/Down, Ctrl+P/Ctrl+N, PgUp/PgDn"},
	{"Accept completion", "Tab, Enter"},
	{"Project tree: rename or move, delete, undo", "F2, Delete, Ctrl+Z"},
	{"Project tree: move, open, expand", "Up/Down, Enter, Space, Left/Right"},
	{"Menus: move, run", "Arrows, Enter"},
	{"Close popup, menu or panel", "Esc"},
	{"Mouse: place cursor / select", "Click, drag"},
	{"Mouse: select word / line", "Double click, triple click"},
	{"Mouse: extend selection", "Shift+click"},
	{"Mouse: go to definition", "Ctrl+click"},
	{"Mouse: select a rectangle (columns)", "Ctrl+drag, Alt+drag"},
	{"Mouse: add or remove a cursor", "Alt+click"},
	{"Expand a live template, next place in it", "Tab"},
	{"Mouse: select lines", "Click/drag line numbers"},
	{"Mouse: scroll / scroll sideways", "Wheel, Shift+wheel"},
	{"Mouse: close tab", "Middle-click tab"},
	{"Mouse: open result or tree file", "Double click"},
	{"Mouse: menu for what is under it", "Right click"},
	{"Mouse: new file in selected folder", "Click + in the tree title"},
	{"Mouse: select opened file in tree", "Click ◉ in the tree title"},
}

// showShortcuts opens the keyboard shortcut help: every bound command with
// all of its keys, grouped by section, filtered by what is typed. Enter runs
// the selected command.
func (m *Model) showShortcuts() {
	m.openPicker(&picker{
		title: "Keyboard shortcuts",
		query: func(q string, _ int) { m.queryShortcuts(q) },
		accept: func(it *ui.Item, _ bool) {
			if name, ok := it.Data.(string); ok && name != "" {
				m.runCommand(name)
			}
		},
	})
}

func (m *Model) queryShortcuts(q string) {
	p := m.picker
	if p == nil {
		return
	}
	q = strings.TrimSpace(q)
	lq := strings.ToLower(q)

	// Every command that has at least one key.
	keysFor := map[string][]string{}
	for key, cmd := range m.keys.Bindings() {
		keysFor[cmd] = append(keysFor[cmd], key)
	}

	match := func(title, name, keys string) (ui.Item, bool) {
		it := ui.Item{Label: title, Right: keys, Indent: 1}
		if q == "" {
			return it, true
		}
		if mt := symbols.Match(q, title); mt.Tier != symbols.TierNone {
			it.Hits = mt.Positions
			return it, true
		}
		if strings.Contains(strings.ToLower(keys), lq) || (name != "" && strings.Contains(name, lq)) {
			return it, true
		}
		return it, false
	}

	var items []ui.Item
	addSection := func(title string, rows []ui.Item) {
		if len(rows) == 0 {
			return
		}
		items = append(items, ui.Item{Label: title, Header: true})
		items = append(items, rows...)
	}
	row := func(name string) (ui.Item, bool) {
		keys := keysFor[name]
		if len(keys) == 0 {
			return ui.Item{}, false
		}
		title := name
		if c, ok := m.cmds.Get(name); ok {
			title = c.Title
		}
		it, ok := match(title, name, shortcutKeys(keys))
		it.Data = name
		return it, ok
	}

	listed := map[string]bool{}
	for _, s := range shortcutSections {
		var rows []ui.Item
		for _, name := range s.cmds {
			listed[name] = true
			if it, ok := row(name); ok {
				rows = append(rows, it)
			}
		}
		addSection(s.title, rows)
	}
	var other []string
	for name := range keysFor {
		if !listed[name] {
			other = append(other, name)
		}
	}
	sort.Strings(other)
	var rows []ui.Item
	for _, name := range other {
		if it, ok := row(name); ok {
			rows = append(rows, it)
		}
	}
	addSection("Other", rows)

	rows = nil
	for _, c := range contextShortcuts {
		if it, ok := match(c[0], "", c[1]); ok {
			rows = append(rows, it)
		}
	}
	addSection("Inside prompts and popups", rows)

	p.list.SetItems(items)
	p.status = ""
	if q != "" && len(items) == 0 {
		p.status = "No matches"
	}
}

// shortcutKeys formats a command's keys for display, shortest first.
func shortcutKeys(keys []string) string {
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) < len(keys[j])
		}
		return keys[i] < keys[j]
	})
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = keymap.Display(k)
	}
	return strings.Join(out, ", ")
}
