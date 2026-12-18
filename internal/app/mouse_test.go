package app

import (
	"github.com/arif-rachim/ged/internal/view"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
)

// Text starts at x=5 (gutter of 5 cells) and line 0 is at y=2 (menu bar,
// tab bar).
const gx, ty = 5, 2

func click(x, y int, mod tea.KeyMod) tea.MouseClickMsg {
	return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: mod}
}

func (h *harness) clickAt(x, y int, mod tea.KeyMod) {
	h.update(click(x, y, mod))
	h.update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func TestMouseClickPlacesCursor(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "hello world\n\tindented\nlast"}, "a.txt")
	b := h.m.Active().Buf
	h.clickAt(gx+6, ty, 0)
	if b.Cursor != (buffer.Pos{Line: 0, Col: 6}) || b.HasSelection() {
		t.Fatalf("cursor %v sel %v", b.Cursor, b.HasSelection())
	}
	// A tab is 4 cells wide: cell 5 of line 1 is the 'n' of "indented".
	h.clickAt(gx+5, ty+1, 0)
	if b.Cursor != (buffer.Pos{Line: 1, Col: 2}) {
		t.Fatalf("after tab: %v", b.Cursor)
	}
	// Past the end of a line, and below the last line.
	h.clickAt(gx+50, ty+2, 0)
	if b.Cursor != (buffer.Pos{Line: 2, Col: 4}) {
		t.Fatalf("past end: %v", b.Cursor)
	}
	h.clickAt(gx+1, ty+10, 0)
	if b.Cursor != (buffer.Pos{Line: 2, Col: 4}) {
		t.Fatalf("below end: %v", b.Cursor)
	}
}

func TestMouseDragSelects(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "hello world\nsecond line\n"}, "a.txt")
	b := h.m.Active().Buf
	h.update(click(gx+2, ty, 0))
	h.update(tea.MouseMotionMsg{X: gx + 4, Y: ty + 1, Button: tea.MouseLeft})
	h.update(tea.MouseReleaseMsg{X: gx + 4, Y: ty + 1, Button: tea.MouseLeft})
	if got := b.TextRange(b.Selection()); got != "llo world\nseco" {
		t.Fatalf("selection %q", got)
	}
	// Motion without a pressed button does nothing.
	h.update(tea.MouseMotionMsg{X: gx, Y: ty, Button: tea.MouseLeft})
	if got := b.TextRange(b.Selection()); got != "llo world\nseco" {
		t.Fatalf("selection changed after release: %q", got)
	}
	// Shift+click extends.
	h.clickAt(gx, ty, 0)
	h.clickAt(gx+5, ty, tea.ModShift)
	if got := b.TextRange(b.Selection()); got != "hello" {
		t.Fatalf("shift+click %q", got)
	}
	// Copy works on a mouse selection.
	h.m.RunCommand("copy")
	if h.m.clipboard != "hello" {
		t.Fatalf("clipboard %q", h.m.clipboard)
	}
}

func TestMouseDoubleAndTripleClick(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "func getUser(id int) {}\nnext line\n"}, "a.go")
	b := h.m.Active().Buf
	h.clickAt(gx+7, ty, 0)
	h.clickAt(gx+7, ty, 0)
	if got := b.TextRange(b.Selection()); got != "getUser" {
		t.Fatalf("double click %q", got)
	}
	h.clickAt(gx+7, ty, 0)
	if got := b.TextRange(b.Selection()); got != "func getUser(id int) {}\n" {
		t.Fatalf("triple click %q", got)
	}
	// Too slow: a single click again.
	h.clock.t = h.clock.t.Add(time.Second)
	h.clickAt(gx+7, ty, 0)
	if b.HasSelection() {
		t.Fatal("slow click selected")
	}
	// Double click and drag extends by words.
	h.clock.t = h.clock.t.Add(time.Second)
	h.clickAt(gx+7, ty, 0)
	h.update(click(gx+7, ty, 0))
	h.update(tea.MouseMotionMsg{X: gx + 14, Y: ty, Button: tea.MouseLeft})
	h.update(tea.MouseReleaseMsg{X: gx + 14, Y: ty, Button: tea.MouseLeft})
	if got := b.TextRange(b.Selection()); got != "getUser(id" {
		t.Fatalf("word drag %q", got)
	}
}

func TestMouseGutterSelectsLines(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "one\ntwo\nthree\n"}, "a.txt")
	b := h.m.Active().Buf
	h.update(click(1, ty+1, 0))
	h.update(tea.MouseMotionMsg{X: 1, Y: ty + 2, Button: tea.MouseLeft})
	h.update(tea.MouseReleaseMsg{X: 1, Y: ty + 2, Button: tea.MouseLeft})
	if got := b.TextRange(b.Selection()); got != "two\nthree\n" {
		t.Fatalf("gutter selection %q", got)
	}
}

func TestMouseWheelScrollsWithoutMovingCursor(t *testing.T) {
	var lines []string
	for i := 0; i < 200; i++ {
		lines = append(lines, "line")
	}
	h := newHarness(t, map[string]string{"a.txt": strings.Join(lines, "\n")}, "a.txt")
	d := h.m.Active()
	for i := 0; i < 5; i++ {
		h.update(tea.MouseWheelMsg{X: 10, Y: 5, Button: tea.MouseWheelDown})
	}
	if d.View.Top != 15 || d.Buf.Cursor.Line != 0 {
		t.Fatalf("top %d cursor %v", d.View.Top, d.Buf.Cursor)
	}
	// A tick must not snap back to the cursor.
	h.update(tickMsg(h.clock.t))
	if d.View.Top != 15 {
		t.Fatalf("snapped back: top %d", d.View.Top)
	}
	// Clicking in the scrolled view uses the scrolled lines.
	h.clickAt(gx, ty+2, 0)
	if d.Buf.Cursor.Line != 17 {
		t.Fatalf("click after scroll: %v", d.Buf.Cursor)
	}
	h.update(tea.MouseWheelMsg{X: 10, Y: 5, Button: tea.MouseWheelUp})
	if d.View.Top != 12 {
		t.Fatalf("wheel up: %d", d.View.Top)
	}
	// Typing moves the view back to the cursor.
	h.update(tea.KeyPressMsg{Code: tea.KeyDown})
	if d.Buf.Cursor.Line < d.View.Top || d.Buf.Cursor.Line >= d.View.Top+h.m.editorHeight() {
		t.Fatalf("cursor %d not visible from %d", d.Buf.Cursor.Line, d.View.Top)
	}
	for i := 0; i < 100; i++ {
		h.update(tea.MouseWheelMsg{X: 10, Y: 5, Button: tea.MouseWheelUp})
	}
	if d.View.Top != 0 {
		t.Fatalf("top %d", d.View.Top)
	}
}

func TestMouseTabs(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "a", "b.txt": "b"}, "a.txt", "b.txt")
	h.m.Render()
	if h.m.Active().Name() != "b.txt" {
		t.Fatal("setup")
	}
	h.clickAt(2, 1, 0)
	if h.m.Active().Name() != "a.txt" {
		t.Fatalf("active %s", h.m.Active().Name())
	}
	h.m.Render()
	h.update(tea.MouseClickMsg{X: 15, Y: 1, Button: tea.MouseMiddle})
	if len(h.m.Docs()) != 1 || h.m.Active().Name() != "a.txt" {
		t.Fatalf("middle click: %d docs, active %s", len(h.m.Docs()), h.m.Active().Name())
	}
}

// The × of a tab closes it, as in WebStorm; an unsaved file shows a dot
// there instead.
func TestMouseTabCloseButton(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "a", "b.txt": "b"}, "a.txt", "b.txt")
	top := strings.Split(h.screen(), "\n")[1]
	if !strings.Contains(top, "≡  a.txt × ") {
		t.Fatalf("tab bar %q", top)
	}
	h.typeText("x")
	if top = strings.Split(h.screen(), "\n")[1]; !strings.Contains(top, "b.txt ● ") {
		t.Fatalf("unsaved tab %q", top)
	}
	h.clickAt(len([]rune(top[:strings.Index(top, "×")])), 1, 0)
	if len(h.m.Docs()) != 1 || h.m.Active().Name() != "b.txt" {
		t.Fatalf("after close: %d docs, active %s", len(h.m.Docs()), h.m.Active().Name())
	}
}

func TestThemeSetting(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "a"}, "a.txt")
	if h.m.theme != &view.DefaultTheme || !strings.Contains(h.m.Render()[2], "48;2;30;31;34") {
		t.Fatal("WebStorm's dark theme is the default")
	}
	h.cfg.Theme = "classic"
	h.m = h.newModel("a.txt")
	defer view.Use(&view.DefaultTheme)
	if h.m.theme != &view.ClassicTheme || strings.Contains(h.m.Render()[2], "48;2;") {
		t.Fatal("classic theme not used")
	}
	h.cfg.Theme = "solarized"
	h.m = h.newModel("a.txt")
	if h.m.theme != &view.DefaultTheme || !strings.Contains(h.m.Status(), "Unknown theme") {
		t.Fatalf("unknown theme: %q", h.m.Status())
	}
}

func TestMouseResultsPanel(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "x\nfoo\n", "b.txt": "foo foo\n"}, "a.txt")
	h.key('f', tea.ModAlt)
	h.typeText("foo")
	h.key(tea.KeyEnter, tea.ModAlt)
	if h.m.panel == nil {
		t.Fatal("no results panel")
	}
	// Panel title row, then the list: header a.txt, its match, header b.txt...
	y := -1
	for yy := 0; yy < h.m.height; yy++ {
		if r, _ := h.m.regionAt(yy); r == regPanelTitle {
			y = yy
			break
		}
	}
	if y < 0 {
		t.Fatal("panel not found")
	}
	h.clickAt(5, y+2, 0)
	h.clickAt(5, y+2, 0) // double click opens
	d := h.m.Active()
	if d.Name() != "a.txt" || d.Buf.Cursor.Line != 1 {
		t.Fatalf("opened %s %v", d.Name(), d.Buf.Cursor)
	}
}

func TestMouseWithProjectTree(t *testing.T) {
	h := newHarness(t, map[string]string{"main.go": "package main\n", "src/app.ts": "hello\n"}, "main.go")
	h.key('1', tea.ModAlt)
	h.m.Render()
	tw := h.m.treeWidth()
	if tw == 0 || strings.Join(h.treeNames(), ",") != "src,main.go" {
		t.Fatalf("setup: width %d rows %v", tw, h.treeNames())
	}
	// Row 0 of the tree list is at y=2 (y=1 is its title): click src.
	h.clickAt(3, 2, 0)
	if strings.Join(h.treeNames(), ",") != "src,  app.ts,main.go" {
		t.Fatalf("folder click: %v", h.treeNames())
	}
	// Double click app.ts opens it.
	h.clickAt(3, 3, 0)
	h.clickAt(3, 3, 0)
	if h.m.Active().Name() != "app.ts" || h.m.tree.focused {
		t.Fatalf("active %s, tree focused %v", h.m.Active().Name(), h.m.tree.focused)
	}
	// Editor clicks are shifted right by the tree width.
	h.m.tree.focused = true
	h.clock.t = h.clock.t.Add(time.Second)
	h.clickAt(tw+gx+2, ty, 0)
	b := h.m.Active().Buf
	if b.Cursor != (buffer.Pos{Line: 0, Col: 2}) || h.m.tree.focused {
		t.Fatalf("editor click: %v, tree focused %v", b.Cursor, h.m.tree.focused)
	}
	h.update(click(tw+gx+1, ty, 0))
	h.update(tea.MouseMotionMsg{X: tw + gx + 4, Y: ty, Button: tea.MouseLeft})
	h.update(tea.MouseReleaseMsg{X: tw + gx + 4, Y: ty, Button: tea.MouseLeft})
	if got := b.TextRange(b.Selection()); got != "ell" {
		t.Fatalf("drag next to tree: %q", got)
	}
}

func TestMouseTabOverflowArrows(t *testing.T) {
	files := map[string]string{}
	var names []string
	for i := 0; i < 12; i++ {
		n := "some_long_file_name_" + string(rune('a'+i)) + ".txt"
		files[n] = "x"
		names = append(names, n)
	}
	h := newHarness(t, files, names...)
	h.m.Render()
	if h.m.active != 11 || len(h.m.tabHits) == 0 || h.m.tabHits[0].doc == 0 {
		t.Fatalf("setup: active %d hits %+v", h.m.active, h.m.tabHits)
	}
	// "‹N" at the left edge shows the tab just before the visible ones.
	want := h.m.tabHits[0].doc
	h.clickAt(0, 1, 0)
	if h.m.active != want {
		t.Fatalf("left arrow: active %d want %d", h.m.active, want)
	}
	// Every visible tab is clickable at its own cells.
	h.m.Render()
	for _, hit := range h.m.tabHits[1:] {
		h.clock.t = h.clock.t.Add(time.Second)
		h.clickAt(hit.x0+1, 1, 0)
		if h.m.active != hit.doc {
			t.Fatalf("click at %d: active %d want %d", hit.x0+1, h.m.active, hit.doc)
		}
		break
	}
}
