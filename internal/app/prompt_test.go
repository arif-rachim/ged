package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestFindPopupNeverCoversTheMatch(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "one\ntwo\nthree\nfour\n" + strings.Repeat("x\n", 60) + "two\n"}, "a.txt")
	h.ctrl('f')
	h.typeText("two")
	for range 3 {
		h.m.Render()
		b, d := h.m.prompt.box, h.m.doc()
		y := ty + d.Buf.Cursor.Line - d.View.Top
		if y >= b.y && y < b.y+b.h {
			t.Fatalf("match on row %d is behind the popup %+v", y, b)
		}
		h.enter()
	}
}

func TestPromptMouse(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "one\n"}, "a.txt")
	h.ctrl('g')
	h.m.Render()
	h.clickAt(h.m.prompt.box.x+3, h.m.prompt.box.y+1, 0)
	if h.m.prompt == nil {
		t.Fatal("a click inside must not close")
	}
	h.clickAt(50, 28, 0)
	if h.m.prompt != nil {
		t.Fatal("a click outside should close")
	}

	// A question can only be answered, also by clicking an answer.
	h.typeText("x")
	h.ctrl('w')
	lines := strings.Split(h.screen(), "\n")
	h.clickAt(50, 28, 0)
	if h.m.prompt == nil {
		t.Fatal("click outside answered the question")
	}
	for y, l := range lines {
		if i := strings.Index(l, "[N]o"); i >= 0 {
			h.clickAt(len([]rune(l[:i]))+3, y, 0)
		}
	}
	if h.m.prompt != nil || !h.m.Active().Untitled() || h.read("a.txt") != "one\n" {
		t.Fatal("clicking [N]o should close without saving")
	}
}

func TestLiveSearchEnterWaitsForItsOwnResults(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "foo\n", "b.txt": "food\n"}, "a.txt")
	h.key('f', tea.ModAlt)
	h.typeText("foo")
	// "d" and Enter arrive before the new results.
	h.m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	h.update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if h.m.picker != nil || h.m.Active().Name() != "b.txt" {
		t.Fatalf("opened %s", h.m.Active().Name())
	}
}

func TestPopupsHaveABorder(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "one\n"}, "a.txt")
	open := map[string]func(){
		"menu":    func() { h.key(tea.KeyF10, 0) },
		"context": func() { h.rightClick(gx, ty) },
		"prompt":  func() { h.ctrl('g') },
		"picker":  func() { h.ctrl('n') },
	}
	for name, f := range open {
		f()
		scr := h.screen()
		if !strings.Contains(scr, "╭") || !strings.Contains(scr, "╰") {
			t.Errorf("%s has no border:\n%s", name, scr)
		}
		h.escape()
	}
}
