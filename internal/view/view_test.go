package view

import (
	"regexp"
	"strings"
	"testing"

	"github.com/arif-rachim/ged/internal/buffer"
)

var sgrRe = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

func strip(s string) string { return sgrRe.ReplaceAllString(s, "") }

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

func TestRGBColours(t *testing.T) {
	defer Use(&DefaultTheme)
	Use(&ClassicTheme)
	if got := (Style{FG: RGB(0x102030), BG: 4}).SGR(); got != "\x1b[0;38;2;16;32;48;48;5;4m" {
		t.Errorf("rgb: %q", got)
	}
	if Plain.SGR() != "\x1b[0m" || Reset != "\x1b[0m" {
		t.Errorf("classic base: %q %q", Plain.SGR(), Reset)
	}
	Use(&DefaultTheme)
	if got := Plain.SGR(); got != "\x1b[0;38;2;188;190;196;48;2;30;31;34m" || Reset != got {
		t.Errorf("base colours: %q, reset %q", got, Reset)
	}
	if got := (Style{FG: -1, BG: -1, Curly: true, UL: RGB(0xFF0000)}).SGR(); !strings.Contains(got, ";4:3;") || !strings.HasSuffix(got, ";58;2;255;0;0m") {
		t.Errorf("wavy underline: %q", got)
	}
}

func TestFileIcons(t *testing.T) {
	for name, want := range map[string]string{"a.ts": "TS", "src/App.TSX": "TS", ".env.local": "$ ", "Makefile": "≡ ", "x.json": "{}"} {
		if got := FileIcon(name).Glyph; got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}
