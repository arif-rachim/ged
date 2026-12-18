package app

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/keymap"
	"github.com/arif-rachim/ged/internal/view"
)

// menuDef is one menu of the menu bar. Items are command names; "" is a
// separator line.
type menuDef struct {
	title string
	items []string
}

var menus = []menuDef{
	{"File", []string{"new-file", "open-folder", "recent-projects", "", "goto-file", "", "save", "save-all", "reload-from-disk", "local-history", "", "rename-file", "delete-file", "undo-file-operation", "", "close-tab", "close-other-tabs", "", "quit"}},
	{"Edit", []string{"undo", "redo", "", "cut", "copy", "paste", "paste-from-history", "select-all", "extend-selection", "", "select-next-occurrence", "select-all-occurrences", "", "duplicate-line", "join-lines", "move-lines-up", "move-lines-down", "toggle-comment", "toggle-case", "indent", "unindent"}},
	{"View", []string{"toggle-project-tree", "reveal-in-project-tree", "", "split-right", "switch-pane", "unsplit", "", "fold", "unfold", "fold-all", "unfold-all", "", "toggle-inlay-hints", "toggle-soft-wrap", "", "switch-tab", "toggle-bookmark", "show-bookmarks", "", "next-tab", "prev-tab", "move-tab-left", "move-tab-right"}},
	{"Search", []string{"find", "replace", "next-result", "prev-result", "", "find-in-files", "replace-in-files", "undo-replace-in-files"}},
	{"Go", []string{"search-everywhere", "goto-class", "goto-symbol", "file-structure", "goto-line", "goto-bracket", "",
		"goto-definition", "quick-definition", "goto-implementation", "goto-type", "find-usages", "show-callers", "", "nav-back", "nav-forward"}},
	{"Code", []string{"show-actions", "complete", "complete-statement", "surround-with", "parameter-info", "hover", "rename-symbol", "", "next-problem", "prev-problem", "show-error-description", "show-diagnostics", "show-project-problems", "show-todos", "", "reformat", "fix-eslint", "", "toggle-libraries", "install-servers", "restart-servers"}},
	{"Run", []string{"run", "run-at-cursor", "rerun", "stop-task", "", "show-run"}},
	{"Git", []string{"git-commit", "", "git-diff", "show-change", "revert-change", "prev-change", "next-change", "", "git-blame", "git-file-log", "git-log"}},
	{"Help", []string{"show-shortcuts", "command-palette"}},
}

// menuItem is one entry of an open menu. An empty label is a separator.
type menuItem struct {
	label, key string
	run        func()
}

// menuState is the open drop-down: a menu of the menu bar or the context
// menu of a right click.
type menuState struct {
	open  bool
	items []menuItem
	menu  int // index into menus (menu bar only)
	sel   int // index into items
	// context marks a right-click menu, shown next to cell (atX, atY).
	context  bool
	atX, atY int
	// Where the entries were last drawn (mouse hit testing), inside the
	// border. top is the first visible one when not all fit.
	x, y, w, h, top int
}

// menuHeight is the height of the menu bar. With menu_bar = false the bar
// only shows while a menu is open.
func (m *Model) menuHeight() int {
	if m.cfg.MenuBar || (m.menu.open && !m.menu.context) {
		return 1
	}
	return 0
}

// cmdItem is a menu entry that runs a command. An empty label means the
// command's own title.
func (m *Model) cmdItem(name, label string) menuItem {
	if c, ok := m.cmds.Get(name); ok && label == "" {
		label = c.Title
	}
	return menuItem{label: label, key: m.keyHint(name), run: func() { m.runCommand(name) }}
}

// openMenu opens a menu of the menu bar.
func (m *Model) openMenu(i int) {
	i = (i + len(menus)) % len(menus)
	var items []menuItem
	for _, name := range menus[i].items {
		if name == "" {
			items = append(items, menuItem{})
		} else {
			items = append(items, m.cmdItem(name, ""))
		}
	}
	m.showMenu(menuState{menu: i, items: items})
}

func (m *Model) showMenu(s menuState) {
	m.closeCompletion()
	m.lsp.compSeq++ // drop requests still in flight
	m.lsp.hover = nil
	s.open = true
	m.menu = s
}

func (m *Model) closeMenu() { m.menu.open = false }

func (m *Model) toggleMenu() {
	if m.menu.open {
		m.closeMenu()
		return
	}
	m.openMenu(0)
}

// moveMenu moves the selection by d (1 or -1), wrapping and skipping
// separators.
func (m *Model) moveMenu(d int) {
	items := m.menu.items
	for {
		m.menu.sel = (m.menu.sel + d + len(items)) % len(items)
		if items[m.menu.sel].label != "" {
			return
		}
	}
}

func (m *Model) runMenuItem(i int) {
	it := m.menu.items[i]
	if it.label == "" {
		return
	}
	m.closeMenu()
	it.run()
}

// menuKey handles every key while a menu is open.
func (m *Model) menuKey(k tea.Key) {
	key := keymap.FromTea(k)
	switch key {
	case "esc":
		m.closeMenu()
	case "left", "right":
		if m.menu.context {
			return
		}
		if key == "left" {
			m.openMenu(m.menu.menu - 1)
		} else {
			m.openMenu(m.menu.menu + 1)
		}
	case "up":
		m.moveMenu(-1)
	case "down":
		m.moveMenu(1)
	case "enter":
		m.runMenuItem(m.menu.sel)
	default:
		// Shortcuts still work; plain keys never reach the file.
		c, ok := m.keys.Lookup(key)
		if !ok || (k.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModSuper) == 0 && (k.Code < tea.KeyF1 || k.Code > tea.KeyF12)) {
			return
		}
		if c != "show-menu" { // show-menu closes it itself
			m.closeMenu()
		}
		m.runCommand(c)
	}
}

// menuTitleAt returns the menu whose title covers column x, or -1.
func menuTitleAt(x int) int {
	x0 := 0
	for i, d := range menus {
		x1 := x0 + len(d.title) + 2
		if x >= x0 && x < x1 {
			return i
		}
		x0 = x1
	}
	return -1
}

// menuClick handles a click on the menu bar or while a menu is open. It
// returns false when the click is not for the menu.
func (m *Model) menuClick(mo tea.Mouse) bool {
	onBar := m.menuHeight() > 0 && mo.Y == 0
	if !onBar && !m.menu.open {
		return false
	}
	m.mouse.clickCount = 0 // never the first half of a double click
	if onBar {
		i := menuTitleAt(mo.X)
		if i < 0 || (m.menu.open && !m.menu.context && m.menu.menu == i) {
			m.closeMenu()
		} else if mo.Button == tea.MouseLeft {
			m.openMenu(i)
		}
		return true
	}
	s := m.menu
	inX := mo.X >= s.x-1 && mo.X <= s.x+s.w
	if inX && (mo.Y == s.y-2 || mo.Y == s.y-1 || mo.Y == s.y+s.h || mo.Y == s.y+s.h+1) || (mo.X == s.x-1 || mo.X == s.x+s.w) && mo.Y >= s.y && mo.Y < s.y+s.h {
		return true // border or padding
	}
	if mo.X < s.x || mo.X >= s.x+s.w || mo.Y < s.y || mo.Y >= s.y+s.h {
		m.closeMenu()
		return mo.Button != tea.MouseRight // a right click opens the next one
	} else if mo.Button == tea.MouseLeft {
		m.runMenuItem(s.top + mo.Y - s.y)
	}
	return true
}

// renderMenuBar draws the menu titles, with the keys a newcomer needs most
// on the right when there is room.
func (m *Model) renderMenuBar() string {
	th := m.theme
	var sb strings.Builder
	w := 0
	for i, d := range menus {
		st := th.MenuBar
		if m.menu.open && !m.menu.context && m.menu.menu == i {
			st = th.MenuOpen
		}
		t := view.Fit(" "+d.title+" ", min(len(d.title)+2, m.width-w))
		sb.WriteString(st.SGR() + t)
		w += view.StringWidth(t)
	}
	hint := ""
	for _, h := range [][2]string{{"show-menu", "menu"}, {"quit", "quit"}} {
		if k := m.keyHint(h[0]); k != "" {
			hint += "  " + k + " " + h[1]
		}
	}
	hint += " "
	rest := m.width - w
	if hw := view.StringWidth(hint); hw <= rest {
		hint = strings.Repeat(" ", rest-hw) + hint
	} else {
		hint = strings.Repeat(" ", max(0, rest))
	}
	return sb.String() + th.StatusDim.SGR() + hint + view.Reset
}

// renderMenu draws the open menu below its title or next to the click, in
// WebStorm's way: a rounded box, the chosen entry on a blue bar inset from
// the edges, keys grey on the right, thin lines between groups.
func (m *Model) renderMenu(lines []string) {
	s := &m.menu
	if !s.open {
		return
	}
	items := s.items
	lw, kw := 0, 0
	for _, it := range items {
		lw = max(lw, view.StringWidth(it.label))
		kw = max(kw, view.StringWidth(it.key))
	}
	s.w = max(1, min(lw+kw+9, m.width-2))
	// Rows between the top row and the status bar, minus border and padding.
	s.h = max(1, min(len(items), len(lines)-6))
	outer := s.h + 4
	x, y := 0, 1
	if s.context {
		x, y = s.atX, s.atY+1
		if y+outer > len(lines)-1 { // no room below: above, or as low as fits
			y = s.atY - outer
			if y < 1 {
				y = len(lines) - 1 - outer
			}
		}
	} else {
		for _, d := range menus[:s.menu] {
			x += len(d.title) + 2
		}
	}
	x = max(0, min(x, m.width-s.w-2))
	s.x, s.y = x+1, y+2
	s.top = max(0, s.sel-s.h+1)
	th := m.theme
	edge := th.Panel.SGR() + " "
	rows := []string{th.Panel.SGR() + strings.Repeat(" ", s.w) + view.Reset}
	for i := s.top; i < s.top+s.h; i++ {
		it := items[i]
		if it.label == "" {
			rows = append(rows, edge+th.Separator.SGR()+strings.Repeat("─", max(0, s.w-2))+edge+view.Reset)
			continue
		}
		st, ks := th.Panel, th.PanelDim
		if i == s.sel {
			st = th.PanelSel
			ks.BG = st.BG
		}
		inner := max(0, s.w-2)
		label := view.Fit(" "+it.label, max(0, inner-kw-2))
		key := view.Fit(it.key, min(kw, inner)) + " "
		rows = append(rows, edge+st.SGR()+label+ks.SGR()+view.Fit(key, inner-view.StringWidth(label))+edge+view.Reset)
	}
	m.drawPopup(lines, m.frame(rows, s.w), x, y, s.w+2)
}
