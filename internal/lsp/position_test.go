package lsp

import "testing"

func TestPositionConversion(t *testing.T) {
	cases := []struct {
		line         string
		col          int
		u8, u16, u32 int
	}{
		{"abc", 2, 2, 2, 2},
		{"héllo", 2, 3, 2, 2},
		{"漢字x", 2, 6, 2, 2},
		{"a😀b", 2, 5, 3, 2},
		{"😀😀", 2, 8, 4, 2},
		{"👍🏽x", 2, 8, 4, 2}, // emoji + skin-tone modifier = 2 runes
		{"", 0, 0, 0, 0},
		{"ab", 5, 2, 2, 2}, // past the end clamps
	}
	for _, c := range cases {
		line := []rune(c.line)
		for _, e := range []struct {
			enc  Encoding
			want int
		}{{UTF8, c.u8}, {UTF16, c.u16}, {UTF32, c.u32}} {
			got := ToLSPChar(line, c.col, e.enc)
			if got != e.want {
				t.Errorf("ToLSPChar(%q, %d, %s) = %d, want %d", c.line, c.col, e.enc, got, e.want)
			}
			back := FromLSPChar(line, got, e.enc)
			wantBack := c.col
			if wantBack > len(line) {
				wantBack = len(line)
			}
			if back != wantBack {
				t.Errorf("FromLSPChar(%q, %d, %s) = %d, want %d", c.line, got, e.enc, back, wantBack)
			}
		}
	}
}

func TestFromLSPInsideSurrogate(t *testing.T) {
	line := []rune("a😀b")
	// UTF-16 offset 2 is between the two surrogates of 😀: round down to it.
	if got := FromLSPChar(line, 2, UTF16); got != 1 {
		t.Errorf("got %d", got)
	}
	if got := FromLSPChar(line, 99, UTF16); got != 3 {
		t.Errorf("clamp: %d", got)
	}
	if UnitLen("a😀漢", UTF16) != 4 || UnitLen("a😀漢", UTF8) != 8 {
		t.Error("UnitLen")
	}
}
