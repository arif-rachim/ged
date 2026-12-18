package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
)

// xmlProblems has two errors: line 2 ("</bb>" at 8-10) and line 3 ("<c>").
const xmlProblems = "<a>\n  <b>x</bb>\n  <c>\n</a>\n"

func problemHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, map[string]string{"a.xml": xmlProblems}, "a.xml")
	h.update(nil)
	if n := len(h.m.docDiags(h.m.doc())); n != 2 {
		t.Fatalf("%d problems", n)
	}
	return h
}

func TestErrorDescriptionAtCursor(t *testing.T) {
	h := problemHarness(t)
	h.update(tea.KeyPressMsg(tea.Key{Code: tea.KeyF1, Mod: tea.ModCtrl}))
	if h.m.pop != nil || h.m.Status() != "No problem at the cursor" {
		t.Fatalf("no problem on line 1: %q", h.m.Status())
	}
	h.m.doc().Buf.SetCursor(buffer.Pos{Line: 1, Col: 9}, false)
	h.update(tea.KeyPressMsg(tea.Key{Code: tea.KeyF1, Mod: tea.ModCtrl}))
	scr := h.screen()
	for _, want := range []string{"● </bb> should close <b>", "ged", "Alt+Enter show fixes · Esc close"} {
		if !strings.Contains(scr, want) {
			t.Fatalf("popup lacks %q:\n%s", want, scr)
		}
	}
	h.escape()
	if h.m.pop != nil || strings.Contains(h.screen(), "show fixes") {
		t.Fatal("Esc did not close the popup")
	}
	if h.m.doc().Buf.Cursor != (buffer.Pos{Line: 1, Col: 9}) {
		t.Fatal("Esc on the popup must do nothing else")
	}
	// Any other key closes it and does its own work.
	h.update(tea.KeyPressMsg(tea.Key{Code: tea.KeyF1, Mod: tea.ModCtrl}))
	h.key(tea.KeyRight, 0)
	if h.m.pop != nil || h.m.doc().Buf.Cursor.Col != 10 {
		t.Fatal("a key should close the popup and move")
	}
}

func TestF2GoesToProblemsAndDescribesThem(t *testing.T) {
	h := problemHarness(t)
	h.key(tea.KeyF2, 0)
	if c := h.m.doc().Buf.Cursor; c != (buffer.Pos{Line: 1, Col: 8}) || h.m.pop == nil {
		t.Fatalf("F2: cursor %v, popup %v", c, h.m.pop != nil)
	}
	if !strings.Contains(h.screen(), "</bb> should close <b>") {
		t.Fatal("F2 did not describe the problem")
	}
	h.key(tea.KeyF2, 0)
	if h.m.doc().Buf.Cursor.Line != 2 || !strings.Contains(h.screen(), "<c> is never closed") {
		t.Fatalf("second F2:\n%s", h.screen())
	}
	h.key(tea.KeyF2, tea.ModShift)
	if h.m.doc().Buf.Cursor.Line != 1 {
		t.Fatal("Shift+F2 goes back")
	}
	// F2 renamed before; Shift+F6 still does.
	if c, _ := h.m.keys.Lookup("shift+f6"); c != "rename-symbol" {
		t.Fatal(c)
	}
}

func TestProblemCountAndStripe(t *testing.T) {
	h := problemHarness(t)
	lines := strings.Split(h.screen(), "\n")
	first := lines[2] // menu bar, tabs, then the editor
	if !strings.HasSuffix(strings.TrimRight(first, " "), "● 2") {
		t.Fatalf("no count on the first row: %q", first)
	}
	eh := h.m.editorHeight()
	var marked []int
	for i := 0; i < eh; i++ {
		if r := []rune(lines[2+i]); r[len(r)-1] == '━' {
			marked = append(marked, i)
		}
	}
	// Lines 1 and 2 of 5 on eh rows.
	if len(marked) != 2 || marked[0] != stripeRow(1, 5, eh) || marked[1] != stripeRow(2, 5, eh) {
		t.Fatalf("stripe marks on rows %v", marked)
	}
	if w := h.m.textWidth(); w != h.m.paneWidth()-h.m.gutterWidth(h.m.doc())-1 {
		t.Fatal("the stripe takes a column from the text")
	}

	// A click on a mark goes to its problem and describes it.
	h.clickAt(h.m.width-1, 2+marked[1], 0)
	if c := h.m.doc().Buf.Cursor; c.Line != 2 || h.m.pop == nil {
		t.Fatalf("stripe click: %v", c)
	}
	// A click on the count lists the problems.
	h.clickAt(h.m.width-3, 2, 0)
	if h.m.panel == nil || !strings.HasPrefix(h.m.panel.title, "Problems") {
		t.Fatal("the count should open the problems")
	}

	// Without problems there is neither.
	h.m.doc().Buf.SetCursor(buffer.Pos{Line: 1, Col: 0}, false)
	h.m.doc().Buf.Replace(lineRange(h.m.doc().Buf, 1), "  <b>x</b>\n")
	h.m.doc().Buf.Replace(lineRange(h.m.doc().Buf, 2), "  <c/>\n")
	h.update(nil)
	if n := len(h.m.docDiags(h.m.doc())); n != 0 {
		t.Fatalf("%d problems left", n)
	}
	if scr := h.screen(); strings.Contains(scr, "━") || strings.Contains(strings.Split(scr, "\n")[2], "●") {
		t.Fatalf("marks without problems:\n%s", scr)
	}
}

func TestMouseRestingOnAProblem(t *testing.T) {
	old := hoverDelay
	hoverDelay = 0
	defer func() { hoverDelay = old }()
	h := problemHarness(t)
	gw := h.m.gutterWidth(h.m.doc())
	over := tea.MouseMotionMsg{X: gw + 9, Y: ty + 1} // on "bb" of line 2
	h.update(over)
	p := h.m.pop
	if p == nil || !p.mouse || !strings.Contains(h.screen(), "</bb> should close <b>") {
		t.Fatalf("no popup:\n%s", h.screen())
	}
	if strings.Contains(h.screen(), "Esc close") {
		t.Fatal("a mouse popup closes by moving away, not Esc")
	}
	// Moving within the problem or onto the popup keeps it.
	h.update(tea.MouseMotionMsg{X: gw + 8, Y: ty + 1})
	h.update(tea.MouseMotionMsg{X: p.box.x + 2, Y: p.box.y + 1})
	if h.m.pop == nil {
		t.Fatal("closed too early")
	}
	// Elsewhere it closes, and resting on plain text shows nothing.
	h.update(tea.MouseMotionMsg{X: gw + 1, Y: ty})
	if h.m.pop != nil {
		t.Fatal("moving away should close it")
	}
	// The stripe describes its marks too.
	h.update(tea.MouseMotionMsg{X: h.m.width - 1, Y: ty + stripeRow(2, 5, h.m.editorHeight())})
	if h.m.pop == nil || !strings.Contains(h.screen(), "<c> is never closed") {
		t.Fatal("no popup on the stripe")
	}
	h.clickAt(gw+1, ty, 0)
	if h.m.pop != nil {
		t.Fatal("a click closes it")
	}
	// A move with a button held is a drag, never a rest.
	h.update(tea.MouseMotionMsg{X: gw + 9, Y: ty + 1, Button: tea.MouseLeft})
	if h.m.pop != nil {
		t.Fatal("drag showed the popup")
	}
}

func TestWrapWords(t *testing.T) {
	got := wrapWords("Type 'string' is not assignable to type 'number'.\nSecond line", 20)
	want := []string{"Type 'string' is not", "assignable to type", "'number'.", "Second line"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", got)
	}
	if got := wrapWords(strings.Repeat("x", 25), 10); len(got) != 3 || got[2] != "xxxxx" {
		t.Fatalf("long words are cut: %q", got)
	}
}
