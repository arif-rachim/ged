package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func (h *harness) enter()  { h.key(tea.KeyEnter, 0) }
func (h *harness) escape() { h.key(tea.KeyEscape, 0) }

func TestGotoLineColumn(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": strings.Repeat("line\n", 200)}, "a.txt")
	h.ctrl('g')
	h.typeText("120:3")
	h.enter()
	if c := h.m.Active().Buf.Cursor; c.Line != 119 || c.Col != 2 {
		t.Fatalf("cursor %v", c)
	}
	// Navigation history: back returns to the start.
	h.key(tea.KeyLeft, tea.ModCtrl|tea.ModAlt)
	if c := h.m.Active().Buf.Cursor; c.Line != 0 {
		t.Fatalf("back: %v", c)
	}
	h.key(tea.KeyRight, tea.ModCtrl|tea.ModAlt)
	if c := h.m.Active().Buf.Cursor; c.Line != 119 {
		t.Fatalf("forward: %v", c)
	}
}

func TestFindIncrementalAndF3(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "foo\nbar foo\nFOO\n"}, "a.txt")
	h.ctrl('f')
	h.typeText("foo")
	b := h.m.Active().Buf
	if b.Selection().Start != posOf(0, 0) || b.Selection().End != posOf(0, 3) {
		t.Fatalf("first match: %v", b.Selection())
	}
	if !strings.HasPrefix(h.m.findInfo(), "1/3") {
		t.Fatalf("info %q", h.m.findInfo())
	}
	h.key('c', tea.ModAlt) // case sensitive
	if !strings.HasPrefix(h.m.findInfo(), "1/2") {
		t.Fatalf("case toggle: %q", h.m.findInfo())
	}
	h.escape()
	h.key(tea.KeyF3, 0)
	if b.Selection().Start != posOf(1, 4) {
		t.Fatalf("F3: %v", b.Selection())
	}
	h.key(tea.KeyF3, 0) // wraps
	if b.Selection().Start != posOf(0, 0) {
		t.Fatalf("wrap: %v", b.Selection())
	}
	h.key(tea.KeyF3, tea.ModShift)
	if b.Selection().Start != posOf(1, 4) {
		t.Fatalf("shift+F3: %v", b.Selection())
	}
}

func TestReplaceInFile(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "a1 a2 a3\n"}, "a.txt")
	h.ctrl('r')
	h.typeText(`a(\d)`)
	h.key('x', tea.ModAlt) // regex
	h.enter()
	h.typeText("b$1")
	h.enter() // replace current, move to next
	if got := h.m.Active().Buf.Text(); got != "b1 a2 a3\n" {
		t.Fatalf("replace one: %q", got)
	}
	h.key('a', tea.ModAlt) // replace all
	if got := h.m.Active().Buf.Text(); got != "b1 b2 b3\n" {
		t.Fatalf("replace all: %q", got)
	}
	h.ctrl('z')
	if got := h.m.Active().Buf.Text(); got != "b1 a2 a3\n" {
		t.Fatalf("undo replace all: %q", got)
	}
}

func TestFindInFilesAndOpen(t *testing.T) {
	h := newHarness(t, map[string]string{
		"src/a.ts":            "export const getUser = 1\n",
		"src/b.ts":            "import { getUser } from './a'\ngetUser()\n",
		"node_modules/x/x.ts": "getUser",
	}, "src/b.ts")
	h.key('f', tea.ModAlt)
	h.typeText("getUser")
	if h.m.picker == nil || h.m.picker.status != "3 matches in 2 files" {
		t.Fatal("no live results")
	}
	h.key(tea.KeyEnter, tea.ModAlt)
	if h.m.panel == nil {
		t.Fatal("no results panel")
	}
	if !strings.Contains(h.m.panel.info, "3 matches in 2 files") {
		t.Fatalf("info %q", h.m.panel.info)
	}
	h.enter() // open first match (a.ts)
	d := h.m.Active()
	if d.Name() != "a.ts" || d.Buf.Cursor.Line != 0 || d.Buf.Selection().Start.Col != 13 {
		t.Fatalf("opened %s at %v", d.Name(), d.Buf.Selection())
	}
	h.key(tea.KeyF3, 0) // next result
	if h.m.Active().Name() != "b.ts" {
		t.Fatalf("F3 went to %s", h.m.Active().Name())
	}
}

func TestReplaceInFilesPreviewApplyUndo(t *testing.T) {
	h := newHarness(t, map[string]string{
		"a.ts": "foo()\nfoo()\n",
		"b.ts": "let foo = 1\n",
		"c.ts": "nothing\n",
	}, "b.ts")
	h.typeText("// ") // b.ts is open and dirty: the replace goes into the buffer
	h.key('r', tea.ModAlt)
	h.typeText("foo")
	h.enter()
	h.typeText("bar")
	h.enter()
	if h.m.panel == nil || !strings.HasPrefix(h.m.panel.title, "Replace preview") {
		t.Fatal("no preview")
	}
	if h.read("a.ts") != "foo()\nfoo()\n" {
		t.Fatal("applied before confirmation")
	}
	h.key(tea.KeyEnter, tea.ModCtrl)
	if h.read("a.ts") != "bar()\nbar()\n" {
		t.Fatalf("disk not replaced: %q", h.read("a.ts"))
	}
	b := h.m.Docs()[0]
	if b.Buf.Text() != "// let bar = 1\n" || h.read("b.ts") != "let foo = 1\n" {
		t.Fatalf("dirty buffer handling: buf=%q disk=%q", b.Buf.Text(), h.read("b.ts"))
	}
	h.key('u', tea.ModCtrl|tea.ModShift)
	if h.read("a.ts") != "foo()\nfoo()\n" || b.Buf.Text() != "// let foo = 1\n" {
		t.Fatalf("undo: disk=%q buf=%q", h.read("a.ts"), b.Buf.Text())
	}
}

func TestHistoryRemembersTabsAndFarClicks(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": strings.Repeat("line\n", 50), "b.txt": "b\n"}, "b.txt", "a.txt")
	at := func(name string, line int) {
		t.Helper()
		if d := h.m.Active(); d.Name() != name || d.Buf.Cursor.Line != line {
			t.Fatalf("at %s:%d, want %s:%d", d.Name(), d.Buf.Cursor.Line, name, line)
		}
	}
	h.clickAt(gx, ty+3, 0)  // near: not a jump
	h.clickAt(gx, ty+20, 0) // far
	h.key(tea.KeyPgUp, tea.ModCtrl)
	at("b.txt", 0)
	h.key(tea.KeyLeft, tea.ModAlt)
	at("a.txt", 20)
	h.key(tea.KeyLeft, tea.ModAlt)
	at("a.txt", 3)
	h.key(tea.KeyRight, tea.ModAlt)
	at("a.txt", 20)
	h.key(tea.KeyRight, tea.ModAlt)
	at("b.txt", 0)
}
