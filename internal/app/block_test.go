package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// dragBlock drags from (col, line) to (col, line) in text cells.
func (h *harness) dragBlock(x0, l0, x1, l1 int, mod tea.KeyMod) {
	h.update(click(gx+x0, ty+l0, mod))
	h.update(tea.MouseMotionMsg{X: gx + x1, Y: ty + l1, Button: tea.MouseLeft, Mod: mod})
	h.update(tea.MouseReleaseMsg{X: gx + x1, Y: ty + l1, Button: tea.MouseLeft, Mod: mod})
}

func (h *harness) wantText(want string) {
	h.t.Helper()
	if got := h.m.doc().Buf.Text(); got != want {
		h.t.Fatalf("text\n%s\nwant\n%s", got, want)
	}
}

const table = "aa 11 x\nbb 22 y\n\ncc 33 z\n"

func TestBlockCopyCutPaste(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": table}, "a.txt")
	for _, mod := range []tea.KeyMod{tea.ModCtrl, tea.ModAlt} {
		h.dragBlock(3, 0, 5, 3, mod)
		h.ctrl('c')
		if h.m.clipboard != "11\n22\n\n33" {
			t.Fatalf("copied %q", h.m.clipboard)
		}
		h.m.clipboard = ""
	}
	h.dragBlock(5, 3, 3, 0, tea.ModCtrl) // from the bottom right corner
	h.ctrl('x')
	h.wantText("aa  x\nbb  y\n\ncc  z\n")
	h.clickAt(gx, ty, 0)
	h.ctrl('v') // goes back in as a block
	h.wantText("11aa  x\n22bb  y\n\n33cc  z\n")
	h.ctrl('z')
	h.wantText("aa  x\nbb  y\n\ncc  z\n")
	h.ctrl('z')
	h.wantText(table)
}

func TestBlockTypeAndDelete(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": table}, "a.txt")
	h.dragBlock(3, 0, 5, 3, tea.ModCtrl)
	h.typeText("new")
	h.wantText("aa new x\nbb new y\n\ncc new z\n")
	h.key(tea.KeyBackspace, 0)
	h.wantText("aa ne x\nbb ne y\n\ncc ne z\n")
	h.key(tea.KeyDelete, 0)
	h.wantText("aa nex\nbb ney\n\ncc nez\n")
	h.escape()
	h.typeText("!") // only the cursor line
	if strings.Count(h.m.doc().Buf.Text(), "!") != 1 {
		t.Fatalf("Esc did not end the block: %q", h.m.doc().Buf.Text())
	}
}

func TestBlockPasteOverBlock(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": table}, "a.txt")
	h.m.clipboard = "Z"
	h.dragBlock(0, 0, 2, 1, tea.ModCtrl)
	h.ctrl('v')
	h.wantText("Z 11 x\nZ 22 y\n\ncc 33 z\n")
	h.ctrl('z')
	h.m.clipboard = "one\ntwo\n" // ordinary lines replace the block
	h.dragBlock(0, 0, 2, 1, tea.ModCtrl)
	h.ctrl('v')
	h.wantText("one\ntwo\n 11 x\n 22 y\n\ncc 33 z\n")
}

func TestBlockPastePadsAndGrows(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "ab\ncd\nlong line"}, "a.txt")
	h.dragBlock(0, 0, 1, 1, tea.ModAlt)
	h.ctrl('c')
	h.clickAt(gx+9, ty+2, 0)
	h.ctrl('v')
	h.wantText("ab\ncd\nlong linea\n         c")
}

func TestBlockMovingCursorEndsIt(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": table}, "a.txt")
	h.dragBlock(0, 0, 2, 1, tea.ModCtrl)
	h.key(tea.KeyRight, 0)
	if h.m.doc().blockSel() != nil {
		t.Fatal("arrow key should end the block")
	}
	h.dragBlock(0, 0, 2, 1, tea.ModCtrl)
	if got := h.rightClick(gx+1, ty+1); !has(got, "Cut", "Copy") || has(got, "Copy line") || h.m.doc().blockSel() == nil {
		t.Fatalf("right click in the block: %v", got)
	}
	h.choose("Copy")
	if h.m.clipboard != "aa\nbb" {
		t.Fatalf("clipboard %q", h.m.clipboard)
	}
}

func TestCtrlClickStillGoesToDefinition(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "package a\n\nfunc run() {}\n\nfunc b() { run() }\n"}, "a.go")
	h.m.indexFile(h.path("a.go"))
	h.clickAt(gx+12, ty+4, tea.ModCtrl)
	if l := h.m.doc().Buf.Cursor.Line; l != 2 {
		t.Fatalf("line %d, status %q", l, h.m.Status())
	}
}
