package app

import (
	"path/filepath"

	tea "charm.land/bubbletea/v2"
)

// Context menus (right click). Each target builds its own list and leaves
// out what cannot work there, instead of showing entries that only report
// an error.

// openContextMenu shows groups of entries next to cell (x, y), separated by
// lines. Empty groups disappear.
func (m *Model) openContextMenu(x, y int, groups ...[]menuItem) {
	var items []menuItem
	for _, g := range groups {
		if len(g) == 0 {
			continue
		}
		if len(items) > 0 {
			items = append(items, menuItem{})
		}
		items = append(items, g...)
	}
	if len(items) > 0 {
		m.showMenu(menuState{context: true, items: items, atX: x, atY: y})
	}
}

// contextClick opens the menu for whatever is under the mouse.
func (m *Model) contextClick(mo tea.Mouse) {
	if m.inTree(mo) {
		m.treeContext(mo)
		return
	}
	reg, row := m.regionAt(mo.Y)
	switch reg {
	case regTabs:
		x := mo.X - m.treeWidth() // the tabs start right of the tree
		for _, h := range m.tabHits {
			if x >= h.x0 && x < h.x1 && h.doc < len(m.docs) {
				m.goToTab(h.doc)
				m.tabContext(mo)
				return
			}
		}
	case regEditor:
		m.editorContext(mo, row)
	case regPanelTitle:
		m.panelContext(mo, -1)
	case regPanel:
		m.panelContext(mo, m.panel.list.Top+row)
	}
}

func (m *Model) editorContext(mo tea.Mouse, row int) {
	if m.inOtherPane(mo.X) {
		m.switchPane()
	}
	d := m.doc()
	b := d.Buf
	if m.panel != nil {
		m.panel.focused = false
	}
	m.tree.focused = false
	m.focus = focusEditor
	// A click inside the selection keeps it, so it can be cut or copied.
	p, _ := m.posAt(mo.X-m.editorX(), row)
	block := d.blockSel()
	if block != nil {
		first, last := block.lines()
		left, right := block.cols()
		if l, c := m.blockCell(mo.X-m.editorX(), row); l < first || l > last || c < left || c >= right {
			block = nil
		}
	}
	if sel := b.Selection(); block == nil && (!b.HasSelection() || p.Less(sel.Start) || !p.Less(sel.End)) {
		b.Checkpoint()
		b.SetCursor(p, false)
		d.WantCol = -1
	}

	var edit, code, more []menuItem
	if b.HasSelection() || block != nil {
		if !d.ReadOnly {
			edit = append(edit, m.cmdItem("cut", "Cut"))
		}
		edit = append(edit, m.cmdItem("copy", "Copy"))
	} else {
		if !d.ReadOnly {
			edit = append(edit, m.cmdItem("cut", "Cut line"))
		}
		edit = append(edit, m.cmdItem("copy", "Copy line"))
	}
	if (m.clipboard != "" || m.clip.sys != nil) && !d.ReadOnly {
		edit = append(edit, m.cmdItem("paste", "Paste"))
	}
	edit = append(edit, m.cmdItem("select-all", ""))

	if word := b.WordAt(p); block == nil && !word.Empty() {
		symbol := m.symbolAt(d, p)
		if symbol != "" { // these work without a language server too
			code = append(code, m.cmdItem("goto-definition", ""), m.cmdItem("find-usages", ""))
		}
		if c := m.primary(d); c != nil && symbol != "" {
			if c.Has("hoverProvider") {
				code = append(code, m.cmdItem("hover", ""))
			}
			if c.Has("implementationProvider") {
				code = append(code, m.cmdItem("goto-implementation", ""))
			}
			if c.Has("typeDefinitionProvider") {
				code = append(code, m.cmdItem("goto-type", ""))
			}
			if c.Has("renameProvider") && !d.ReadOnly {
				code = append(code, m.cmdItem("rename-symbol", ""))
			}
		}
		if !b.HasSelection() {
			text := b.TextRange(word)
			code = append(code, menuItem{label: "Find \"" + shorten(text, 24) + "\" in files", run: func() {
				m.project.dir = ""
				m.project.query = text
				m.projectSearchPrompt(false)
			}})
		}
	}
	if sel := b.Selection(); b.HasSelection() && sel.Start.Line == sel.End.Line {
		code = append(code, m.cmdItem("find-in-files", "Find selection in files"))
	}

	if !d.ReadOnly && block == nil {
		if c := m.primary(d); c != nil && c.Has("codeActionProvider") {
			more = append(more, m.cmdItem("show-actions", ""))
		}
		if m.formatTool(d) != nil || m.formatServer(d) != nil {
			more = append(more, m.cmdItem("reformat", ""))
		}
		if lineComment(d.Lang) != "" {
			more = append(more, m.cmdItem("toggle-comment", ""))
		}
		more = append(more, m.cmdItem("duplicate-line", ""))
	}
	m.openContextMenu(mo.X, mo.Y, edit, code, more, m.runItems(d, p.Line), m.gitItems(d, p.Line), m.revealItem(d))
}

func (m *Model) tabContext(mo tea.Mouse) {
	d := m.doc()
	var file, closing, move []menuItem
	if d.Buf.Dirty() {
		file = append(file, m.cmdItem("save", ""))
	}
	closing = append(closing, m.cmdItem("close-tab", ""))
	if len(m.docs) > 1 {
		closing = append(closing, m.cmdItem("close-other-tabs", ""))
	}
	if m.split.on {
		closing = append(closing, m.cmdItem("split-right", "Show on the other side"), m.cmdItem("unsplit", ""))
	} else {
		closing = append(closing, m.cmdItem("split-right", ""))
	}
	if m.active > 0 {
		move = append(move, m.cmdItem("move-tab-left", ""))
	}
	if m.active < len(m.docs)-1 {
		move = append(move, m.cmdItem("move-tab-right", ""))
	}
	var paths []menuItem
	if !d.Untitled() {
		paths = append(m.revealItem(d), m.cmdItem("rename-file", ""), m.cmdItem("local-history", ""))
		paths = append(paths, m.pathItems(d.Abs)...)
	}
	m.openContextMenu(mo.X, mo.Y, file, closing, move, m.gitItems(d, -1), paths)
}

func (m *Model) treeContext(mo tea.Mouse) {
	t := m.tree
	m.focusTree()
	row := mo.Y - m.menuHeight() - 1
	i := t.top + row
	if row < 0 || i >= len(t.rows) {
		// The title or the empty part: the project itself.
		m.openContextMenu(mo.X, mo.Y,
			append([]menuItem{{label: "New file", run: func() { m.newFileIn(m.root) }}, {label: "New folder", run: func() { m.newFolderIn(m.root) }}}, m.folderSearchItems(m.root)...),
			m.revealItem(m.doc()),
			[]menuItem{{label: "Hide project tree", run: func() { t.open, t.focused = false, false }}})
		return
	}
	t.sel = i
	r := t.rows[i]
	if !r.dir {
		first := []menuItem{{label: "Open", key: "Enter", run: func() {
			t.focused = false
			m.status = ""
			m.openAt(r.path, 0, 0, true)
		}}}
		if j := m.findDoc(r.path); j >= 0 {
			d := m.docs[j]
			first = append(first, menuItem{label: "Close its tab", run: func() {
				m.switchTo(m.findDocPtr(d))
				m.closeActive()
			}})
		}
		m.openContextMenu(mo.X, mo.Y, first,
			[]menuItem{{label: "New file in this folder", run: func() { m.newFileIn(filepath.Dir(r.path)) }}},
			m.fileItems(r.path), m.pathItems(r.path))
		return
	}
	label := "Expand"
	if t.expanded[r.path] {
		label = "Collapse"
	}
	m.openContextMenu(mo.X, mo.Y,
		[]menuItem{{label: label, key: "Enter", run: func() { m.toggleFolder(r.path) }}},
		append([]menuItem{{label: "New file in this folder", run: func() { m.newFileIn(r.path) }}, {label: "New folder", run: func() { m.newFolderIn(r.path) }}}, m.folderSearchItems(r.path)...),
		m.fileItems(r.path), m.pathItems(r.path))
}

// panelContext is the menu of row i of the results panel (-1: its title).
func (m *Model) panelContext(mo tea.Mouse, i int) {
	p := m.panel
	p.focused = true
	m.focus = focusPanel
	m.tree.focused = false
	var row, apply []menuItem
	if i >= 0 && i < len(p.list.Items) && !p.list.Items[i].Header && p.list.Items[i].Data != nil {
		p.list.Sel = i
		it := p.list.Items[i]
		if p.accept != nil {
			row = append(row, menuItem{label: "Open", key: "Enter", run: func() { p.accept(&it) }})
		}
		if p.expand != nil {
			row = append(row,
				menuItem{label: "Expand", key: "Right", run: func() { p.expand(&it, true) }},
				menuItem{label: "Collapse", key: "Left", run: func() { p.expand(&it, false) }})
		}
		if t, ok := it.Data.(resultTarget); ok {
			row = append(row, m.pathItems(t.abs)...)
		}
	}
	if p.apply != nil {
		label := p.applyLabel
		if label == "" {
			label = "Apply all replacements"
		}
		apply = append(apply, menuItem{label: label, key: "Alt+Enter", run: p.apply})
	}
	m.openContextMenu(mo.X, mo.Y, row, apply, []menuItem{{label: "Close panel", run: func() {
		m.panel = nil
		m.focus = focusEditor
	}}})
}

// revealItem is "select in project tree" for files inside the project.
func (m *Model) revealItem(d *Document) []menuItem {
	if d.Untitled() || filepath.IsAbs(d.Path) {
		return nil
	}
	return []menuItem{m.cmdItem("reveal-in-project-tree", "")}
}

// fileItems change a file or folder of the tree.
func (m *Model) fileItems(path string) []menuItem {
	return []menuItem{
		{label: "Rename or move", key: "F2", run: func() { m.renameFilePrompt(path) }},
		{label: "Delete", key: "Delete", run: func() { m.deleteFileAsk(path) }},
	}
}

func (m *Model) pathItems(abs string) []menuItem {
	items := []menuItem{{label: "Copy path", run: func() { m.copyText(abs) }}}
	if rel := relPath(m.root, abs); rel != abs {
		items = append(items, menuItem{label: "Copy relative path", run: func() { m.copyText(rel) }})
	}
	return items
}

func (m *Model) folderSearchItems(dir string) []menuItem {
	where := "this folder"
	if dir == m.root {
		where = "project"
	}
	return []menuItem{
		{label: "Find in " + where, run: func() { m.openFolderSearch(dir, false) }},
		{label: "Replace in " + where, run: func() { m.openFolderSearch(dir, true) }},
	}
}

func (m *Model) copyText(s string) {
	m.setClipboard(s, false)
	m.setStatus("Copied " + s)
}

// shorten cuts s to n characters.
func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
