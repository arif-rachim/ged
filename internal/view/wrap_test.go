package view

import (
	"reflect"
	"strings"
	"testing"

	"github.com/arif-rachim/ged/internal/buffer"
)

func TestWrap(t *testing.T) {
	for _, c := range []struct {
		line string
		w    int
		ins  []Inlay
		want []int
	}{
		{"", 10, nil, []int{0}},
		{"short", 10, nil, []int{0}},
		{"one two three", 8, nil, []int{0, 8}},
		{"one two", 3, nil, []int{0, 4}}, // the space sticks out
		{"abcdefghij", 4, nil, []int{0, 4, 8}},
		{"    abcdef", 6, nil, []int{0, 6}}, // not an empty first row
		{"日本語日", 5, nil, []int{0, 4}},
		{"f(a) b", 6, []Inlay{{Col: 2, Text: "xx:"}}, []int{0, 6}},
	} {
		if got := Wrap([]rune(c.line), 4, c.w, c.ins); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q at %d: %v, want %v", c.line, c.w, got, c.want)
		}
	}
}

func TestRenderPartsRulerAndQuietText(t *testing.T) {
	b := buffer.New("one two three\nx\n")
	f := Frame{Buf: b, Rows: []int{0, 0, 1}, Parts: []Part{{0, 8}, {8, -1}, {0, -1}}, Width: 30, Height: 3, TabWidth: 4, Ruler: 20,
		Quiet: func(l int) string { return map[int]string{0: "2 usages"}[l] }}
	out := Render(f)
	want := []string{
		"   1 one two             │    ",
		"     three   2 usages    │    ",
		"   2 x                   │    ",
	}
	for i := range out {
		if got := strip(out[i]); got != want[i] {
			t.Errorf("row %d %q, want %q", i, got, want[i])
		}
	}
	if strings.Count(strip(strings.Join(out, "")), "usages") != 1 {
		t.Error("the note is behind the last part only")
	}
}
