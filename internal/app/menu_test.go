package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func (h *harness) screen() string { return ansi.Strip(strings.Join(h.m.Render(), "\n")) }

func TestMenusOnlyNameKnownCommands(t *testing.T) {
	h := newHarness(t, nil)
	for _, d := range menus {
		for _, name := range d.items {
			if _, ok := h.m.cmds.Get(name); name != "" && !ok {
				t.Errorf("menu %s: unknown command %q", d.title, name)
			}
		}
	}
}

func TestMenuKeyboard(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "one\n"}, "a.txt")
	h.key(tea.KeyF10, 0)
	if !h.m.menu.open || !strings.Contains(h.screen(), "Ctrl+S") {
		t.Fatalf("F10 did not open the File menu:\n%s", h.screen())
	}
	h.key(tea.KeyDown, 0)
	h.key(tea.KeyDown, 0)
	h.key(tea.KeyDown, 0) // skips the separator
	if got := h.m.menu.items[h.m.menu.sel].label; got != "Go to file" {
		t.Fatalf("down selected %q", got)
	}
	h.typeText("x")
	if h.m.doc().Buf.Text() != "one\n" {
		t.Fatal("typing in a menu must not edit the file")
	}
	h.key(tea.KeyLeft, 0) // wraps to Help
	h.enter()
	if h.m.menu.open || h.m.picker == nil || h.m.picker.title != "Keyboard shortcuts" {
		t.Fatal("Help > Keyboard shortcuts did not run")
	}
	h.escape()
	h.key('m', tea.ModAlt)
	h.escape()
	if h.m.menu.open {
		t.Fatal("Esc did not close the menu")
	}
	h.key(tea.KeyF10, 0)
	h.key('g', tea.ModCtrl)
	if h.m.menu.open || h.m.prompt == nil {
		t.Fatal("shortcuts should work while a menu is open")
	}
}

func TestMenuMouse(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "one\n"}, "a.txt")
	h.clickAt(8, 0, 0) // Edit
	h.m.Render()
	if !h.m.menu.open || menus[h.m.menu.menu].title != "Edit" {
		t.Fatalf("menu %+v", h.m.menu)
	}
	h.clickAt(h.m.menu.x+2, h.m.menu.y+7, 0) // undo, redo, -, cut, copy, paste, history, select-all
	b := h.m.doc().Buf
	if h.m.menu.open || b.TextRange(b.Selection()) != "one\n" {
		t.Fatalf("select all: %q", b.TextRange(b.Selection()))
	}
	// A click outside only closes the menu.
	h.clickAt(1, 0, 0)
	h.m.Render()
	h.clickAt(90, 20, 0)
	if h.m.menu.open || !b.HasSelection() {
		t.Fatal("click outside should close the menu and nothing else")
	}
	// The same title closes it again.
	h.clickAt(1, 0, 0)
	h.clickAt(1, 0, 0)
	if h.m.menu.open {
		t.Fatal("second click should close")
	}
}

func TestMenuFitsAnyScreen(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "one\n"}, "a.txt")
	for _, sz := range [][2]int{{100, 30}, {50, 10}, {20, 6}, {10, 4}} {
		h.update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		for i := range menus {
			h.m.openMenu(i)
			h.key(tea.KeyUp, 0) // last item
			ls := h.m.Render()
			if len(ls) != sz[1] {
				t.Fatalf("%v: %d lines", sz, len(ls))
			}
			for _, l := range ls {
				if w := ansi.StringWidth(l); w != sz[0] {
					t.Fatalf("%v menu %d: line width %d: %q", sz, i, w, ansi.Strip(l))
				}
			}
		}
	}
}

func TestMenuBarOff(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "one\n"}, "a.txt")
	h.cfg.MenuBar = false
	if !strings.Contains(strings.Split(h.screen(), "\n")[0], "a.txt") {
		t.Fatal("tabs should be on the top row")
	}
	h.clickAt(gx+2, 1, 0)
	if h.m.doc().Buf.Cursor != posOf(0, 2) {
		t.Fatalf("click: %v", h.m.doc().Buf.Cursor)
	}
	h.key(tea.KeyF10, 0)
	if !strings.Contains(h.screen(), "File") {
		t.Fatal("F10 should still show the menus")
	}
}

func TestProjectTreeOpenAtStart(t *testing.T) {
	h := newHarness(t, map[string]string{"src/a.txt": "one\n"}, "src/a.txt")
	h.cfg.ProjectTree = true
	h.m = h.newModel("src/a.txt")
	if tr := h.m.tree; !tr.open || tr.focused || tr.rows[tr.sel].name != "a.txt" {
		t.Fatalf("tree %+v", tr)
	}
	h.typeText("x")
	if h.m.doc().Buf.Text() != "xone\n" {
		t.Fatal("typing should go to the editor")
	}
}
