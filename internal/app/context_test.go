package app

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func (h *harness) rightClick(x, y int) []string {
	h.update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseRight})
	h.update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseRight})
	h.m.Render()
	var out []string
	if h.m.menu.open {
		for _, it := range h.m.menu.items {
			if it.label != "" {
				out = append(out, it.label)
			}
		}
	}
	return out
}

// choose clicks an entry of the open menu.
func (h *harness) choose(label string) {
	h.t.Helper()
	s := h.m.menu
	for i, it := range s.items {
		if it.label == label {
			h.clickAt(s.x+1, s.y+i-s.top, 0)
			return
		}
	}
	h.t.Fatalf("no %q in menu", label)
}

func has(items []string, want ...string) bool {
	for _, w := range want {
		if !slices.Contains(items, w) {
			return false
		}
	}
	return true
}

func TestContextMenuEditor(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "hello world\n\n", "b.txt": "x\n"}, "a.go")
	b := h.m.Active().Buf
	got := h.rightClick(gx+7, ty)
	if !has(got, "Cut line", "Copy line", "Go to definition", "Find usages", "Find \"world\" in files", "Comment/uncomment line") || has(got, "Paste") {
		t.Fatalf("on a word: %v", got)
	}
	if b.Cursor != posOf(0, 7) {
		t.Fatalf("cursor %v", b.Cursor)
	}
	// Another right click moves the menu; an empty line has no symbol.
	if got = h.rightClick(gx, ty+1); has(got, "Go to definition") || !has(got, "Copy line") {
		t.Fatalf("empty line: %v", got)
	}
	h.escape()
	// Inside a selection: it is kept.
	b.Anchor, b.Cursor = posOf(0, 0), posOf(0, 5)
	if got = h.rightClick(gx+2, ty); !has(got, "Cut", "Copy", "Find selection in files") {
		t.Fatalf("selection: %v", got)
	}
	h.choose("Copy")
	if h.m.clipboard != "hello" || h.m.menu.open {
		t.Fatalf("clipboard %q", h.m.clipboard)
	}
	if got = h.rightClick(gx+8, ty); !has(got, "Paste") || b.HasSelection() {
		t.Fatalf("outside the selection: %v", got)
	}
}

func TestContextMenuTab(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "a", "b.txt": "b"}, "a.txt", "b.txt")
	h.m.Render()
	got := h.rightClick(2, 1)
	if h.m.Active().Name() != "a.txt" || !has(got, "Close tab", "Close other tabs", "Move tab right", "Copy path") || has(got, "Move tab left") || has(got, "Save") {
		t.Fatalf("active %s: %v", h.m.Active().Name(), got)
	}
	h.choose("Close other tabs")
	if len(h.m.Docs()) != 1 || h.m.Active().Name() != "a.txt" {
		t.Fatal("other tab not closed")
	}
	if got = h.rightClick(2, 1); has(got, "Close other tabs") {
		t.Fatalf("single tab: %v", got)
	}
	h.escape()
	if got = h.rightClick(70, 1); got != nil {
		t.Fatalf("empty tab bar: %v", got)
	}
}

func TestContextMenuTree(t *testing.T) {
	h := newHarness(t, map[string]string{"main.go": "foo\n", "src/a.ts": "foo\n"}, "main.go")
	h.m.RunCommand("toggle-project-tree")
	h.m.Render()
	// Rows: src (y=2), main.go (y=3).
	got := h.rightClick(4, 3)
	if !has(got, "Open", "Close its tab", "New file in this folder", "Copy relative path") || has(got, "Expand") {
		t.Fatalf("file: %v", got)
	}
	h.choose("Copy relative path")
	if h.m.clipboard != "main.go" {
		t.Fatalf("clipboard %q", h.m.clipboard)
	}
	got = h.rightClick(4, 2)
	if !has(got, "Expand", "New file in this folder", "Find in this folder") || has(got, "Open") {
		t.Fatalf("folder: %v", got)
	}
	h.choose("Find in this folder")
	if h.m.picker == nil || h.m.picker.title != "Find in src/" {
		t.Fatal("no folder search prompt")
	}
	h.typeText("foo")
	var files []string
	for _, it := range h.m.picker.list.Items {
		if it.Header {
			files = append(files, it.Label)
		}
	}
	if strings.Join(files, ",") != "src/a.ts" {
		t.Fatalf("searched outside the folder: %v", files)
	}
	h.escape()
	// The normal command searches everywhere again.
	h.m.RunCommand("find-in-files")
	if h.m.picker.title != "Find in files" || h.m.project.dir != "" {
		t.Fatal("folder scope stuck")
	}
	h.escape()
	if got = h.rightClick(4, 10); !has(got, "New file", "Find in project", "Hide project tree") || has(got, "Copy path") {
		t.Fatalf("empty part: %v", got)
	}
}

func TestContextMenuPanel(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "foo\n", "b.txt": "foo\n"}, "a.txt")
	h.key('r', tea.ModAlt)
	h.typeText("foo")
	h.enter()
	h.typeText("bar")
	h.enter()
	y := 0
	for r, _ := h.m.regionAt(y); r != regPanelTitle; r, _ = h.m.regionAt(y) {
		y++
	}
	if got := h.rightClick(5, y+2); !has(got, "Open", "Apply all replacements", "Close panel") {
		t.Fatalf("preview row: %v", got)
	}
	h.escape()
	if got := h.rightClick(5, y); has(got, "Open") {
		t.Fatalf("title: %v", got)
	}
	h.choose("Apply all replacements")
	if h.read("b.txt") != "bar\n" || h.m.panel != nil {
		t.Fatalf("not applied: %q", h.read("b.txt"))
	}
}

func TestContextMenuStaysOnScreen(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": strings.Repeat("word word word\n", 60)}, "a.go")
	h.cfg.MenuBar = false
	for _, p := range [][2]int{{99, 28}, {50, 15}, {6, 1}} {
		h.rightClick(p[0], p[1])
		s := h.m.menu
		if !s.open || s.x < 0 || s.x+s.w > 100 || s.y < 0 || s.y+s.h > 29 {
			t.Fatalf("%v: %+v", p, s)
		}
		if strings.Contains(strings.Split(h.screen(), "\n")[0], "File") {
			t.Fatal("a context menu must not bring up the menu bar")
		}
		h.escape()
	}
}
