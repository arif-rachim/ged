package keymap

// DefaultBindings are the WebStorm-like defaults. Keys are in any accepted
// spelling; several keys may map to one command.
var DefaultBindings = [][2]string{
	// File / app
	{"alt+insert", "new-file"},
	{"ctrl+alt+n", "new-file"},
	{"ctrl+shift+o", "open-folder"},
	{"ctrl+s", "save"},
	{"ctrl+q", "quit"},
	{"ctrl+w", "close-tab"},
	{"ctrl+pgdown", "next-tab"},
	{"ctrl+pgup", "prev-tab"},
	{"ctrl+tab", "next-tab"},
	{"ctrl+shift+tab", "prev-tab"},
	{"alt+shift+right", "move-tab-right"},
	{"alt+shift+left", "move-tab-left"},
	{"ctrl+shift+pgdown", "move-tab-right"},
	{"ctrl+shift+pgup", "move-tab-left"},
	{"ctrl+e", "switch-tab"},

	// Editing
	{"ctrl+z", "undo"},
	{"ctrl+shift+z", "redo"},
	{"ctrl+y", "redo"},
	{"ctrl+c", "copy"},
	{"ctrl+x", "cut"},
	{"ctrl+v", "paste"},
	// Where the terminal passes these on instead of using them itself.
	{"ctrl+shift+c", "copy"}, {"ctrl+insert", "copy"}, {"super+c", "copy"},
	{"shift+delete", "cut"}, {"super+x", "cut"},
	{"ctrl+shift+v", "paste"}, {"shift+insert", "paste"}, {"super+v", "paste"},
	{"ctrl+a", "select-all"},
	{"ctrl+d", "duplicate-line"},
	{"alt+shift+up", "move-lines-up"},
	{"alt+shift+down", "move-lines-down"},
	{"alt+up", "extend-selection"},
	{"alt+down", "shrink-selection"},
	{"alt+j", "select-next-occurrence"},
	{"alt+shift+j", "unselect-occurrence"},
	{"ctrl+alt+shift+j", "select-all-occurrences"},
	{"ctrl+alt+up", "add-caret-above"},
	{"ctrl+alt+down", "add-caret-below"},
	{"ctrl+shift+m", "goto-bracket"},
	{"alt+b", "goto-bracket"},
	{"ctrl+/", "toggle-comment"},
	{"ctrl+_", "toggle-comment"}, // what Ctrl+/ sends in terminals without the kitty protocol
	{"enter", "newline"},
	{"backspace", "backspace"},
	{"delete", "delete"},
	{"ctrl+backspace", "delete-word-left"},
	{"ctrl+delete", "delete-word-right"},
	{"tab", "indent"},
	{"shift+tab", "unindent"},
	{"esc", "escape"},

	// Movement
	{"left", "move-left"}, {"right", "move-right"}, {"up", "move-up"}, {"down", "move-down"},
	{"shift+left", "select-left"}, {"shift+right", "select-right"}, {"shift+up", "select-up"}, {"shift+down", "select-down"},
	{"ctrl+left", "move-word-left"}, {"ctrl+right", "move-word-right"},
	{"ctrl+shift+left", "select-word-left"}, {"ctrl+shift+right", "select-word-right"},
	{"home", "move-home"}, {"end", "move-end"},
	{"shift+home", "select-home"}, {"shift+end", "select-end"},
	{"pgup", "page-up"}, {"pgdown", "page-down"},
	{"shift+pgup", "select-page-up"}, {"shift+pgdown", "select-page-down"},
	{"ctrl+home", "move-doc-start"}, {"ctrl+end", "move-doc-end"},
	{"ctrl+shift+home", "select-doc-start"}, {"ctrl+shift+end", "select-doc-end"},

	// Search
	{"ctrl+f", "find"},
	{"ctrl+r", "replace"},
	{"ctrl+shift+f", "find-in-files"},
	{"alt+f", "find-in-files"},
	{"ctrl+shift+r", "replace-in-files"},
	{"alt+r", "replace-in-files"},
	{"f3", "next-result"},
	{"shift+f3", "prev-result"},
	{"ctrl+g", "goto-line"},

	// Navigation
	{DoubleShift, "search-everywhere"},
	{"ctrl+t", "search-everywhere"},
	{"alt+space", "search-everywhere"},
	{"ctrl+space", "complete"},
	{"ctrl+shift+n", "goto-file"},
	{"alt+n", "goto-file"},
	{"ctrl+p", "goto-file"},
	{"ctrl+n", "goto-class"},
	{"alt+c", "goto-class"},
	{"ctrl+alt+shift+n", "goto-symbol"},
	{"alt+s", "goto-symbol"},
	{"ctrl+f12", "file-structure"},
	{"alt+o", "file-structure"},
	{"ctrl+shift+a", "command-palette"},
	{"alt+a", "command-palette"},
	{"ctrl+b", "goto-definition"},
	{"f12", "goto-definition"},
	{"ctrl+alt+b", "goto-implementation"},
	{"alt+i", "goto-implementation"},
	{"ctrl+shift+b", "goto-type"},
	{"alt+t", "goto-type"},
	{"alt+enter", "show-actions"},
	{"alt+p", "parameter-info"},
	{"ctrl+alt+l", "reformat"},
	{"alt+l", "reformat"},
	{"ctrl+alt+o", "optimize-imports"},
	{"alt+f7", "find-usages"},
	{"ctrl+alt+u", "find-usages"},
	{"ctrl+alt+h", "show-callers"},
	{"alt+h", "show-callers"},
	{"shift+f6", "rename-symbol"},
	{"f2", "rename-symbol"},
	{"alt+left", "nav-back"},
	{"alt+right", "nav-forward"},
	{"ctrl+alt+left", "nav-back"},
	{"ctrl+alt+right", "nav-forward"},
	{"alt+[", "nav-back"},
	{"alt+]", "nav-forward"},
	{"ctrl+k", "hover"},
	{"ctrl+shift+u", "undo-replace-in-files"},
	{"alt+e", "show-diagnostics"},
	{"alt+shift+e", "show-project-problems"},
	{"alt+.", "next-problem"},
	{"alt+,", "prev-problem"},
	{"shift+f10", "rerun"},
	{"alt+shift+r", "rerun"},
	{"alt+shift+f10", "run"},
	{"alt+x", "run"},
	{"ctrl+shift+f10", "run-at-cursor"},
	{"alt+shift+x", "run-at-cursor"},
	{"ctrl+f2", "stop-task"},
	{"alt+4", "show-run"},
	{"alt+-", "fold"},
	{"alt+=", "unfold"},
	{"ctrl+-", "fold"},
	{"ctrl+=", "unfold"},
	{"ctrl+shift+-", "fold-all"},
	{"ctrl+shift+=", "unfold-all"},
	{"alt+\\", "switch-pane"},
	{"alt+shift+\\", "unsplit"},
	{"alt+|", "unsplit"}, // Alt+Shift+\ without the kitty protocol
	{"alt+0", "git-commit"},
	{"alt+9", "git-log"},
	{"ctrl+alt+shift+down", "next-change"},
	{"ctrl+alt+shift+up", "prev-change"},
	{"f11", "toggle-bookmark"},
	{"alt+shift+b", "toggle-bookmark"},
	{"shift+f11", "show-bookmarks"},
	{"alt+shift+k", "show-bookmarks"},

	// Tool windows
	{"alt+1", "toggle-project-tree"},
	{"alt+f1", "reveal-in-project-tree"},

	// Help
	{"f1", "show-shortcuts"},
	{"alt+k", "show-shortcuts"},
	{"f10", "show-menu"},
	{"alt+m", "show-menu"}, // some terminals keep F10 for their own menu
}

// Default returns a keymap with DefaultBindings.
func Default() *Keymap {
	k := New()
	for _, b := range DefaultBindings {
		if err := k.Bind(b[0], b[1]); err != nil {
			panic(err)
		}
	}
	return k
}
