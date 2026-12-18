package view

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

// RuneWidth returns the number of cells r takes at visual column col.
func RuneWidth(r rune, col, tabWidth int) int {
	if r == '\t' {
		if tabWidth <= 0 {
			tabWidth = 4
		}
		return tabWidth - col%tabWidth
	}
	if r < 0x20 || r == 0x7f {
		return 1 // shown as a replacement glyph
	}
	w := runewidth.RuneWidth(r)
	if w == 0 {
		return 0
	}
	return w
}

// VisualCol returns the screen column of rune column runeCol.
func VisualCol(line []rune, runeCol, tabWidth int) int {
	c := 0
	for i := 0; i < runeCol && i < len(line); i++ {
		c += RuneWidth(line[i], c, tabWidth)
	}
	return c
}

// RuneColAt returns the rune column whose cell covers visual column vc
// (clamped to the line length).
func RuneColAt(line []rune, vc, tabWidth int) int {
	c := 0
	for i, r := range line {
		w := RuneWidth(r, c, tabWidth)
		if c+w > vc {
			return i
		}
		c += w
	}
	return len(line)
}

// StringWidth is the display width of s.
func StringWidth(s string) int {
	w := 0
	for _, r := range s {
		w += RuneWidth(r, w, 4)
	}
	return w
}

// Fit truncates or pads s to exactly w cells.
func Fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	var sb strings.Builder
	c := 0
	for _, r := range s {
		rw := RuneWidth(r, c, 4)
		if r == '\t' {
			r = ' '
			rw = 1
		}
		if c+rw > w {
			break
		}
		sb.WriteRune(r)
		c += rw
	}
	if c < w {
		sb.WriteString(strings.Repeat(" ", w-c))
	}
	return sb.String()
}

// FitLeft keeps the right end of s, so long paths show their file name.
func FitLeft(s string, w int) string {
	if StringWidth(s) <= w {
		return Fit(s, w)
	}
	r := []rune(s)
	for len(r) > 0 && StringWidth("…"+string(r)) > w {
		r = r[1:]
	}
	return Fit("…"+string(r), w)
}

// FitANSI cuts a string with escape sequences to w cells, or fills it up
// to w cells in style pad.
func FitANSI(s string, w int, pad Style) string {
	if ansi.StringWidthWc(s) > w {
		return ansi.TruncateWc(s, w, "")
	}
	return s + pad.SGR() + strings.Repeat(" ", w-ansi.StringWidthWc(s))
}
