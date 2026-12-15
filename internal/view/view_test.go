package view

import (
	"regexp"
	"testing"

	"github.com/arif-rachim/ged/internal/buffer"
)

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func strip(s string) string { return ansi.ReplaceAllString(s, "") }

func TestWidths(t *testing.T) {
	line := []rune("a\t漢😀b")
	if got := VisualCol(line, 2, 4); got != 4 {
		t.Errorf("after tab = %d", got)
	}
	if got := VisualCol(line, 3, 4); got != 6 {
		t.Errorf("after CJK = %d", got)
	}
	if got := VisualCol(line, 4, 4); got != 8 {
		t.Errorf("after emoji = %d", got)
	}
	// Clicking in the middle of a wide char lands on it.
	if got := RuneColAt(line, 5, 4); got != 2 {
		t.Errorf("RuneColAt(5) = %d", got)
	}
	if got := RuneColAt(line, 100, 4); got != 5 {
		t.Errorf("RuneColAt past end = %d", got)
	}
}

func TestRenderWidthAndScroll(t *testing.T) {
	b := buffer.New("hello 漢字 world\nsecond")
	lines := Render(Frame{Buf: b, Width: 20, Height: 3, TabWidth: 4})
	if len(lines) != 3 {
		t.Fatalf("rows = %d", len(lines))
	}
	for i, l := range lines {
		if w := StringWidth(strip(l)); w != 20 {
			t.Errorf("row %d width %d: %q", i, w, strip(l))
		}
	}
	// Scrolled so that the CJK char is cut by the left edge.
	lines = Render(Frame{Buf: b, Width: 20, Height: 1, TabWidth: 4, Left: 7})
	if w := StringWidth(strip(lines[0])); w != 20 {
		t.Errorf("scrolled width %d: %q", w, strip(lines[0]))
	}
}

func TestFollow(t *testing.T) {
	v := Viewport{}
	v.Follow(50, 0, 20, 80)
	if v.Top != 50-20+3 {
		t.Errorf("top = %d", v.Top)
	}
	v.Follow(0, 100, 20, 80)
	if v.Top != 0 || v.Left != 21 {
		t.Errorf("top=%d left=%d", v.Top, v.Left)
	}
}
