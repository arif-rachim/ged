package app

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func (h *harness) treeNames() []string {
	var out []string
	for _, r := range h.m.tree.rows {
		out = append(out, strings.Repeat("  ", r.depth)+r.name)
	}
	return out
}

func (h *harness) selectTree(name string) {
	h.t.Helper()
	for i, r := range h.m.tree.rows {
		if r.name == name {
			h.m.tree.sel = i
			return
		}
	}
	h.t.Fatalf("%q not in tree %v", name, h.treeNames())
}

func TestProjectTreeToggleExpandOpen(t *testing.T) {
	h := newHarness(t, map[string]string{
		"main.go":                 "package main\n",
		"src/app.ts":              "x\n",
		"src/util/str.ts":         "y\n",
		"node_modules/x/index.js": "z\n",
		"debug.log":               "log\n",
		".gitignore":              "*.log\n",
	}, "main.go")
	os.Mkdir(h.path(".git"), 0o755)

	h.key('1', tea.ModAlt)
	tr := h.m.tree
	if !tr.open || !tr.focused {
		t.Fatalf("tree should be open and focused: %+v", tr)
	}
	got := strings.Join(h.treeNames(), ",")
	if got != "src,.gitignore,main.go" {
		t.Fatalf("root rows = %s", got)
	}
	if tr.rows[tr.sel].name != "main.go" {
		t.Fatalf("active file not selected: %v", tr.rows[tr.sel])
	}
	screen := ansi.Strip(strings.Join(h.m.Render(), "\n"))
	if !strings.Contains(screen, "▸ src") || !strings.Contains(screen, "Project: ") {
		t.Fatalf("tree not rendered:\n%s", screen)
	}

	// Expand src, step into it, expand util, open str.ts.
	h.selectTree("src")
	h.key(tea.KeyRight, 0)
	h.key(tea.KeyRight, 0)
	if tr.rows[tr.sel].name != "util" {
		t.Fatalf("right on open folder should go to first child, at %v", tr.rows[tr.sel])
	}
	h.enter()
	if got := strings.Join(h.treeNames(), ","); got != "src,  util,    str.ts,  app.ts,.gitignore,main.go" {
		t.Fatalf("expanded rows = %s", got)
	}
	h.selectTree("str.ts")
	h.enter()
	if h.m.doc().Abs != h.path("src/util/str.ts") {
		t.Fatalf("enter did not open file: %s", h.m.doc().Abs)
	}
	if tr.focused || !tr.open {
		t.Fatal("enter on a file should focus the editor and keep the tree")
	}
	// Typing goes to the editor again.
	h.typeText("a")
	if !strings.HasPrefix(h.m.doc().Buf.Text(), "ay") {
		t.Fatalf("typing after open: %q", h.m.doc().Buf.Text())
	}

	// Left collapses / goes to parent.
	h.key('1', tea.ModAlt) // focus
	if !tr.focused {
		t.Fatal("alt+1 should focus the open tree")
	}
	h.key(tea.KeyLeft, 0)
	if tr.rows[tr.sel].name != "util" {
		t.Fatalf("left on a file should go to its folder, at %v", tr.rows[tr.sel])
	}
	h.key(tea.KeyLeft, 0)
	if got := strings.Join(h.treeNames(), ","); got != "src,  util,  app.ts,.gitignore,main.go" {
		t.Fatalf("collapsed rows = %s", got)
	}

	// Esc returns to the editor; alt+1 twice hides the tree.
	h.escape()
	if tr.focused || !tr.open {
		t.Fatal("esc should only move focus")
	}
	h.key('1', tea.ModAlt)
	h.key('1', tea.ModAlt)
	if tr.open {
		t.Fatal("alt+1 on a focused tree should hide it")
	}
}

func TestProjectTreeShrinksEditorAndRefreshes(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "hello\n"}, "a.txt")
	full := h.m.textWidth()
	h.m.RunCommand("toggle-project-tree")
	if h.m.textWidth() != full-h.m.treeWidth() {
		t.Fatalf("editor width %d, want %d", h.m.textWidth(), full-h.m.treeWidth())
	}
	for _, l := range h.m.Render() {
		if w := ansi.StringWidth(l); w != 100 {
			t.Fatalf("line width %d: %q", w, ansi.Strip(l))
		}
	}
	h.write("b.txt", "new\n")
	h.changed("b.txt")
	if got := strings.Join(h.treeNames(), ","); got != "a.txt,b.txt" {
		t.Fatalf("after create: %s", got)
	}
	// Speed search.
	h.typeText("b")
	if h.m.tree.rows[h.m.tree.sel].name != "b.txt" {
		t.Fatal("letter should jump to b.txt")
	}
	if h.m.doc().Buf.Text() != "hello\n" {
		t.Fatal("typing in the tree must not edit the file")
	}
}

func TestProjectTreeRemappable(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "x\n"}, "a.txt")
	h.cfg.Keys = map[string]string{"alt+p": "toggle-project-tree"}
	h.m = h.newModel("a.txt")
	h.key('p', tea.ModAlt)
	if !h.m.tree.open {
		t.Fatal("remapped key should open the tree")
	}
}

func TestProjectTreeTargetButton(t *testing.T) {
	h := newHarness(t, map[string]string{"src/util/str.ts": "y\n", "main.go": "x\n"}, "src/util/str.ts")
	h.m.RunCommand("toggle-project-tree")
	h.m.tree.expanded = map[string]bool{h.m.root: true}
	h.m.rebuildTree()
	h.selectTree("main.go")

	row := []rune(strings.Split(h.screen(), "\n")[2])
	x := strings.IndexRune(string(row), '◉')
	if x < 0 {
		t.Fatalf("no target button: %q", string(row))
	}
	h.clickAt(x, 2, 0)
	tr := h.m.tree
	if tr.rows[tr.sel].path != h.path("src/util/str.ts") || !tr.focused {
		t.Fatalf("selected %v", tr.rows[tr.sel])
	}
	// The rest of the title does not move the selection.
	h.selectTree("main.go")
	h.clickAt(2, 2, 0)
	if tr.rows[tr.sel].name != "main.go" {
		t.Fatal("title click moved the selection")
	}
}

func TestProjectTreeTargetOutsideProject(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "x\n"})
	h.m.RunCommand("reveal-in-project-tree")
	if !strings.Contains(h.m.Status(), "not in the project tree") {
		t.Fatalf("status %q", h.m.Status())
	}
}
