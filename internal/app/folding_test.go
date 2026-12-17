package app

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
)

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

func (h *harness) rowsText() []string { return strings.Split(h.screen(), "\n") }

const foldSrc = "func a() {\n\tif x {\n\t\ty()\n\n\t}\n}\n\nfunc b() {\n\tz()\n}\n"

func TestFoldStateMapping(t *testing.T) {
	var s foldState
	s.set([]fold{{1, 3}, {2, 3}, {6, 8}})
	var lines []int
	for r := 0; r < 6; r++ {
		lines = append(lines, s.line(r))
		if s.row(s.line(r)) != r {
			t.Errorf("row %d -> line %d -> row %d", r, s.line(r), s.row(s.line(r)))
		}
	}
	if want := []int{0, 1, 4, 5, 6, 9}; !reflect.DeepEqual(lines, want) {
		t.Fatalf("%v", lines)
	}
	if s.row(3) != 1 || s.row(7) != 4 {
		t.Fatal("a hidden line counts as its fold")
	}
}

func TestFolding(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": foldSrc}, "a.go")
	d := h.m.doc()
	if want := []fold{{0, 4}, {1, 3}, {7, 8}}; !reflect.DeepEqual(d.foldRanges(), want) {
		t.Fatalf("ranges %v", d.foldRanges())
	}
	h.cursor(2, 1)
	h.run("fold") // the block around the cursor
	if d.Buf.Cursor.Line != 1 || !d.folds.has(1) {
		t.Fatalf("cursor %v folds %v", d.Buf.Cursor, d.folds.list)
	}
	scr := h.screen()
	if strings.Contains(scr, "y()") || !strings.Contains(scr, "if x { ⋯") {
		t.Fatalf("drawn:\n%s", scr)
	}
	h.key(tea.KeyDown, 0) // steps over the hidden lines
	if l := d.Buf.Cursor.Line; l != 4 {
		t.Fatalf("down: %d", l)
	}
	// An edit above moves the fold, one inside opens it.
	h.cursor(0, 0)
	h.key(tea.KeyEnter, 0)
	if !d.folds.has(2) {
		t.Fatalf("shifted: %v", d.folds.list)
	}
	h.cursor(3, 2)
	h.update(nil)
	if len(d.folds.list) != 0 {
		t.Fatal("moving the cursor into it must open it")
	}
	for d.Buf.CanUndo() {
		h.ctrl('z')
	}
	// Clicks land on the line that is drawn there.
	h.run("fold-all")
	row := 0
	for i, l := range h.rowsText() {
		if strings.Contains(l, "func b() {") {
			row = i
		}
	}
	h.clickAt(gx+2, row, 0)
	if d.Buf.Cursor != (buffer.Pos{Line: 7, Col: 2}) {
		t.Fatalf("click: %v", d.Buf.Cursor)
	}
	h.clickAt(0, row, 0) // the arrow
	if d.folds.has(7) {
		t.Fatal("arrow did not open the fold")
	}
	h.run("unfold-all")
	h.want("text is untouched", foldSrc)
}

// Every visible row and the cursor agree, whatever is folded.
func TestFoldCursorIsDrawnOnItsLine(t *testing.T) {
	var sb strings.Builder
	for i := range 60 {
		fmt.Fprintf(&sb, "func f%d() {\n\tbody%d()\n\tmore()\n}\n", i, i)
	}
	h := newHarness(t, map[string]string{"a.go": sb.String()}, "a.go")
	d := h.m.doc()
	h.run("fold-all")
	for i := range 150 {
		h.key(tea.KeyDown, 0)
		if i%7 == 0 {
			h.key(tea.KeyPgDown, 0)
		}
		if i%11 == 0 {
			h.run("unfold")
		}
		lines, _, cy := h.m.render()
		if cy < 0 {
			t.Fatalf("step %d: cursor at %v is not on the screen (top %d)", i, d.Buf.Cursor, d.View.Top)
		}
		text := strings.TrimSpace(d.Buf.LineString(d.Buf.Cursor.Line))
		if got := sgr.ReplaceAllString(lines[cy], ""); !strings.Contains(got, fmt.Sprintf("%d ", d.Buf.Cursor.Line+1)) || !strings.Contains(got, text) {
			t.Fatalf("step %d: cursor at line %d, drawn on %q", i, d.Buf.Cursor.Line+1, got)
		}
	}
}

func TestStickyLines(t *testing.T) {
	src := "package a\n\nfunc long() {\n\tfor {\n" + strings.Repeat("\t\tx()\n", 80) + "\t}\n}\n"
	h := newHarness(t, map[string]string{"a.go": src}, "a.go")
	d := h.m.doc()
	h.cursor(50, 0)
	h.update(nil)
	scr := h.rowsText()
	if !strings.Contains(scr[ty], "func long() {") || !strings.Contains(scr[ty+1], "for {") {
		t.Fatalf("top rows: %q %q", scr[ty], scr[ty+1])
	}
	// Going up never hides the cursor behind them.
	for range 48 {
		h.key(tea.KeyUp, 0)
		if _, _, cy := h.m.render(); cy < 0 {
			t.Fatalf("cursor hidden at line %d, top %d", d.Buf.Cursor.Line, d.View.Top)
		}
	}
	h.cursor(50, 0)
	h.update(nil)
	h.clickAt(gx+1, ty, 0)
	if d.Buf.Cursor.Line != 2 {
		t.Fatalf("click on a sticky line: %v", d.Buf.Cursor)
	}
	h.cfg.StickyLines = false
	h.cursor(50, 0)
	h.update(nil)
	if n := len(h.m.sticky(d, d.View.Top, 25)); n != 0 && h.m.cfg == h.cfg {
		t.Fatalf("%d lines although turned off", n)
	}
}

func TestSplitEditor(t *testing.T) {
	var sb strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&sb, "line%d\n", i)
	}
	h := newHarness(t, map[string]string{"a.txt": sb.String(), "b.txt": "bee\n"}, "a.txt")
	h.run("split-right")
	if n := strings.Count(h.screen(), "line1 "); n != 2 {
		t.Fatalf("drawn %d times", n)
	}
	// The same file at two places; edits keep the other side in place.
	h.cursor(80, 0)
	h.update(nil)
	h.run("switch-pane")
	if c := h.m.doc().Buf.Cursor; c.Line != 0 {
		t.Fatalf("left cursor %v", c)
	}
	h.key(tea.KeyEnter, 0)
	h.run("switch-pane")
	if c := h.m.doc().Buf.Cursor; c.Line != 81 {
		t.Fatalf("right cursor %v", c)
	}
	if !strings.Contains(h.screen(), "line80 ") {
		t.Fatal("right side scrolled away")
	}
	// Another file on this side, then a click on the other one.
	h.m.openAt(h.path("b.txt"), 0, 0, true)
	h.update(nil)
	scr := h.screen()
	if !strings.Contains(scr, "bee") || !strings.Contains(scr, "line3 ") {
		t.Fatalf("two files:\n%s", scr)
	}
	h.clickAt(gx+2, ty+1, 0)
	if d := h.m.doc(); d.Name() != "a.txt" || d.Buf.Cursor != (buffer.Pos{Line: 1, Col: 2}) {
		t.Fatalf("click left: %s %v", d.Name(), d.Buf.Cursor)
	}
	h.clickAt(h.m.paneWidth()+1+gx+1, ty, 0)
	if d := h.m.doc(); d.Name() != "b.txt" || d.Buf.Cursor.Col != 1 {
		t.Fatalf("click right: %s %v", d.Name(), d.Buf.Cursor)
	}
	lines, cx, cy := h.m.render()
	if want := h.m.editorX() + h.m.gutterWidth(h.m.doc()) + 1; cx != want || cy != ty {
		t.Fatalf("cursor drawn at %d,%d; want %d,%d", cx, cy, want, ty)
	}
	for i, l := range lines {
		if w := len([]rune(sgr.ReplaceAllString(l, ""))); w != 100 {
			t.Fatalf("row %d is %d wide", i, w)
		}
	}
	// Closing a file shown on the other side ends the split.
	h.run("switch-pane")
	h.ctrl('s')
	h.run("switch-pane")
	h.run("switch-pane")
	h.m.closeDoc(h.m.findDoc(h.path("b.txt")))
	if h.m.split.on {
		t.Fatal("still split")
	}
	h.m.Render()
}
