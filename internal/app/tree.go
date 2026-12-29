package app

import (
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/keymap"
	"github.com/arif-rachim/ged/internal/view"
	"github.com/arif-rachim/ged/internal/walk"
)

// treeRow is one visible row of the project tree.
type treeRow struct {
	path  string
	name  string
	dir   bool
	depth int
}

// Buttons at the right of the tree's title, like in WebStorm: create a file
// in the selected folder, and select the opened file (the target icon).
const (
	treeNew    = " + "
	treeTarget = " ◉ "
)

// treeState is the project tree side panel (WebStorm's Alt+1). Folders
// are read lazily, with the same ignore rules as project search.
type treeState struct {
	open     bool
	focused  bool
	expanded map[string]bool
	cache    map[string][]walk.Entry
	rows     []treeRow
	sel, top int
	// lastPanel lets the tree give up focus when a bottom panel opens.
	lastPanel *panel
}

func (m *Model) initTree() {
	m.tree = &treeState{expanded: map[string]bool{m.root: true}, cache: map[string][]walk.Entry{}}
}

// treeWidth is the width of the side panel including its separator.
func (m *Model) treeWidth() int {
	if m.tree == nil || !m.tree.open {
		return 0
	}
	w := m.width / 4
	w = max(w, 24)
	w = min(w, 40, m.width/2)
	return max(w, 0)
}

// mainWidth is the width left for the editor, banner and bottom panel.
func (m *Model) mainWidth() int { return max(1, m.width-m.treeWidth()) }

func (m *Model) treeEntries(dir string) []walk.Entry {
	t := m.tree
	if e, ok := t.cache[dir]; ok {
		return e
	}
	e, _ := walk.ReadDir(m.root, dir, m.cfg.IgnoreDirs)
	t.cache[dir] = e
	return e
}

// rebuildTree recomputes the visible rows, keeping the selected path.
func (m *Model) rebuildTree() {
	t := m.tree
	keep := ""
	if t.sel >= 0 && t.sel < len(t.rows) {
		keep = t.rows[t.sel].path
	}
	t.rows = t.rows[:0]
	var add func(dir string, depth int)
	add = func(dir string, depth int) {
		for _, e := range m.treeEntries(dir) {
			t.rows = append(t.rows, treeRow{path: e.Path, name: e.Name, dir: e.IsDir, depth: depth})
			if e.IsDir && t.expanded[e.Path] {
				add(e.Path, depth+1)
			}
		}
	}
	add(m.root, 0)
	t.sel = 0
	for i, r := range t.rows {
		if r.path == keep {
			t.sel = i
			break
		}
	}
}

// refreshTree re-reads the folders from disk (files created or deleted).
func (m *Model) refreshTree() {
	if m.tree == nil || !m.tree.open {
		if m.tree != nil {
			m.tree.cache = map[string][]walk.Entry{}
		}
		return
	}
	m.tree.cache = map[string][]walk.Entry{}
	m.rebuildTree()
}

func (m *Model) toggleProjectTree() {
	t := m.tree
	switch {
	case !t.open:
		t.open = true
		m.focusTree()
		m.revealInTree(false)
	case t.focused:
		t.open, t.focused = false, false
	default:
		m.focusTree()
	}
}

// toggleFolder opens or closes a folder of the tree.
func (m *Model) toggleFolder(path string) {
	t := m.tree
	if t.expanded[path] {
		delete(t.expanded, path)
	} else {
		t.expanded[path] = true
	}
	m.rebuildTree()
}

func (m *Model) focusTree() {
	t := m.tree
	t.focused = true
	if m.panel != nil {
		m.panel.focused = false
	}
	m.setStatus("Project: ↑↓ move  → expand  ← collapse  Enter open  Esc editor  " + m.keyHint("toggle-project-tree") + " hide")
}

// revealInTree expands the folders above the active file and selects it.
// When the active file is outside the project only the tree is shown.
func (m *Model) revealInTree(focus bool) {
	t := m.tree
	if !t.open {
		t.open = true
		focus = true
	}
	if focus {
		m.focusTree()
	}
	d := m.doc()
	notFound := func() {
		if focus {
			m.setStatus(d.Name() + " is not in the project tree")
		}
	}
	if d.Untitled() {
		m.rebuildTree()
		notFound()
		return
	}
	rel, err := filepath.Rel(m.root, d.Abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		m.rebuildTree()
		notFound()
		return
	}
	for dir := filepath.Dir(d.Abs); len(dir) >= len(m.root); dir = filepath.Dir(dir) {
		t.expanded[dir] = true
		if dir == m.root || dir == filepath.Dir(dir) {
			break
		}
	}
	m.rebuildTree()
	for i, r := range t.rows {
		if r.path == d.Abs {
			t.sel = i
			return
		}
	}
	notFound() // an ignored file
}

func (m *Model) treeKey(msg tea.KeyPressMsg) bool {
	t := m.tree
	k := msg.Key()
	key := keymap.FromTea(k)
	move := func(d int) {
		if len(t.rows) > 0 {
			t.sel = max(0, min(len(t.rows)-1, t.sel+d))
		}
	}
	var row *treeRow
	if t.sel >= 0 && t.sel < len(t.rows) {
		row = &t.rows[t.sel]
	}
	switch key {
	case "esc":
		t.focused = false
		m.status = ""
		return true
	case "up":
		move(-1)
		return true
	case "down":
		move(1)
		return true
	case "pgup":
		move(-(m.editorHeight() - 1))
		return true
	case "pgdown":
		move(m.editorHeight() - 1)
		return true
	case "home":
		t.sel = 0
		return true
	case "end":
		move(len(t.rows))
		return true
	case "right":
		if row != nil && row.dir {
			if !t.expanded[row.path] {
				t.expanded[row.path] = true
				m.rebuildTree()
			} else if t.sel+1 < len(t.rows) && t.rows[t.sel+1].depth > row.depth {
				t.sel++
			}
		}
		return true
	case "left":
		if row == nil {
			return true
		}
		if row.dir && t.expanded[row.path] {
			delete(t.expanded, row.path)
			m.rebuildTree()
			return true
		}
		for i := t.sel - 1; i >= 0; i-- {
			if t.rows[i].depth < row.depth {
				t.sel = i
				break
			}
		}
		return true
	case "f2", "shift+f6", "delete":
		if row != nil && key == "delete" {
			m.deleteFileAsk(row.path)
		} else if row != nil {
			m.renameFilePrompt(row.path)
		}
		return true
	case "ctrl+z":
		m.undoFileOperation()
		return true
	case "enter", "space":
		if row == nil {
			return true
		}
		if row.dir {
			m.toggleFolder(row.path)
			return true
		}
		path := row.path
		if key == "enter" {
			t.focused = false
			m.status = ""
		}
		m.openAt(path, 0, 0, true)
		return true
	}
	if c, _ := m.keys.Lookup(key); c == "copy" && row != nil {
		m.copyText(relPath(m.root, row.path))
		return true
	}
	// Global shortcuts (save, quit, search...) still work.
	if c, ok := m.keys.Lookup(key); ok && k.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModSuper) != 0 {
		m.runCommand(c)
		return true
	}
	// Speed search: a letter jumps to the next row starting with it.
	if k.Text != "" && k.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModSuper) == 0 {
		q := strings.ToLower(k.Text)
		for i := 1; i <= len(t.rows); i++ {
			j := (t.sel + i) % len(t.rows)
			if strings.HasPrefix(strings.ToLower(t.rows[j].name), q) {
				t.sel = j
				break
			}
		}
	}
	return true
}

// afterTreeUpdate hands focus to a bottom panel that just opened focused.
func (m *Model) afterTreeUpdate() {
	t := m.tree
	if m.panel != t.lastPanel {
		if m.panel != nil && m.panel.focused {
			t.focused = false
		}
		t.lastPanel = m.panel
	}
}

// renderTree draws height rows of the side panel, separator included.
func (m *Model) renderTree(height int) []string {
	t := m.tree
	th := m.theme
	w := m.treeWidth()
	cw := w - 1 // content width; the last cell is the separator
	sep := th.Divider.SGR() + "│" + view.Reset
	out := make([]string, 0, height)
	// The title, as WebStorm's tool windows have it: the name, then the
	// project, then the buttons on the right.
	buttons := treeNew + treeTarget
	bw := min(view.StringWidth(buttons), cw)
	name := " Project "
	hs, ds := th.PanelHead, th.PanelDim
	if t.focused {
		hs.Underline, hs.UL = true, th.TabUnder
	}
	title := hs.SGR() + view.Fit(name, min(cw-bw, view.StringWidth(name))) + ds.SGR() +
		view.Fit(" "+filepath.Base(m.root), max(0, cw-bw-view.StringWidth(name))) + th.Chevron.SGR() + view.Fit(buttons, bw)
	out = append(out, title+view.Reset+sep)
	lh := height - 1
	if t.sel < t.top {
		t.top = t.sel
	}
	if t.sel >= t.top+lh {
		t.top = t.sel - lh + 1
	}
	t.top = max(0, min(t.top, len(t.rows)-lh))
	active := m.doc().Abs
	for row := 0; row < lh; row++ {
		i := t.top + row
		if i >= len(t.rows) {
			out = append(out, th.Panel.SGR()+strings.Repeat(" ", max(0, cw))+view.Reset+sep)
			continue
		}
		r := t.rows[i]
		st := th.Panel
		if r.path == active {
			st.Bold = true
		}
		if fg, ok := m.gitStyle(r.path); ok && !r.dir {
			st.FG = fg
		}
		if i == t.sel {
			st.BG = th.TreeSelIdle
			if t.focused {
				st.BG = th.PanelSel.BG
			}
		}
		cs := th.Chevron
		cs.BG = st.BG
		var sb strings.Builder
		sb.WriteString(st.SGR() + " " + strings.Repeat("  ", r.depth))
		if r.dir {
			arrow := "▸ "
			if t.expanded[r.path] {
				arrow = "▾ "
			}
			sb.WriteString(cs.SGR() + arrow)
		} else {
			sb.WriteString("  " + view.FileIcon(r.name).Render(st.BG) + " ")
		}
		sb.WriteString(st.SGR() + r.name)
		out = append(out, view.FitANSI(sb.String(), cw, st)+view.Reset+sep)
	}
	return out
}
