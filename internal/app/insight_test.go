package app

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/highlight"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/view"
)

func TestInsightFollowsEdits(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "add(1, 2)\nx := 1\n"}, "a.go")
	d := h.m.doc()
	d.insight.hints = [][]view.Inlay{{{Col: 4, Text: "a:"}, {Col: 7, Text: "b:"}}, {{Col: 1, Text: "int"}}, nil}
	d.insight.colors = [][]highlight.Span{{{Start: 0, End: 3}}, {{Start: 0, End: 1}}, nil}
	cols := func(l int) []int {
		var out []int
		for _, n := range d.insight.hints[l] {
			out = append(out, n.Col)
		}
		return out
	}
	d.Buf.Replace(buffer.Range{Start: posOf(0, 6), End: posOf(0, 6)}, "!")
	if got := cols(0); !reflect.DeepEqual(got, []int{4, 8}) {
		t.Fatalf("typing between hints: %v", got)
	}
	d.Buf.Replace(buffer.Range{Start: posOf(0, 0), End: posOf(0, 0)}, "\n")
	if got := cols(1); !reflect.DeepEqual(got, []int{4, 8}) || len(cols(2)) != 1 || d.insight.colors[1][0].End != 3 {
		t.Fatalf("a new line above: %v %v", got, d.insight.colors)
	}
	// Deleting lines drops what was on them.
	d.Buf.Replace(buffer.Range{Start: posOf(0, 0), End: posOf(2, 0)}, "")
	if len(d.insight.hints) != d.Buf.LineCount() || len(cols(0)) != 1 {
		t.Fatalf("%v", d.insight.hints)
	}
}

func TestInlaysMoveTheCursorAndTheMouse(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "add(1, 2)\n"}, "a.go")
	d := h.m.doc()
	d.insight.hints = [][]view.Inlay{{{Col: 4, Text: "first: "}}, nil}
	if scr := h.screen(); !strings.Contains(scr, "add(first: 1, 2)") {
		t.Fatalf("no hint:\n%s", scr)
	}
	if d.Buf.Text() != "add(1, 2)\n" {
		t.Fatal("a hint is not text")
	}
	cx := func(col int) int {
		d.Buf.SetCursor(posOf(0, col), false)
		_, x, _ := h.m.render()
		return x - gx
	}
	if cx(4) != 4 || cx(5) != 12 {
		t.Fatalf("cursor cells %d %d", cx(4), cx(5))
	}
	h.clickAt(gx+14, ty, 0)
	if c := d.Buf.Cursor.Col; c != 7 {
		t.Fatalf("click on 2 went to %d", c)
	}
	h.clickAt(gx+6, ty, 0) // on the hint
	if c := d.Buf.Cursor.Col; c != 4 {
		t.Fatalf("click on the hint went to %d", c)
	}
	h.run("toggle-inlay-hints")
	if h.m.cfg.InlayHints || strings.Contains(h.screen(), "first") {
		t.Fatal("still shown")
	}
}

func TestMergeSpans(t *testing.T) {
	base := []highlight.Span{{Start: 0, End: 10, Class: highlight.Function}, {Start: 12, End: 14, Class: highlight.String}}
	got := mergeSpans(base, []highlight.Span{{Start: 3, End: 5, Class: highlight.Parameter}, {Start: 10, End: 12, Class: highlight.Property}})
	want := []highlight.Span{{Start: 0, End: 3, Class: highlight.Function}, {Start: 3, End: 5, Class: highlight.Parameter}, {Start: 5, End: 10, Class: highlight.Function},
		{Start: 10, End: 12, Class: highlight.Property}, {Start: 12, End: 14, Class: highlight.String}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestLiteralAt(t *testing.T) {
	for text, want := range map[string]bool{"1)": true, `"a")`: true, "true)": true, "count)": false, "f(1))": false, "[]int{})": true, "nil": true, "-1": true} {
		if got := literalAt([]rune(text), 0); got != want {
			t.Errorf("%s = %v", text, got)
		}
	}
}

func TestUnusedAndDeprecatedLook(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "old(x)\n"}, "a.go")
	rng := func(a, b int) lsp.Range {
		return lsp.Range{Start: lsp.Position{Character: a}, End: lsp.Position{Character: b}}
	}
	h.m.setDiags(h.path("a.go"), "go", []lsp.Diagnostic{
		{Range: rng(0, 3), Severity: lsp.SevHint, Message: "old is deprecated", Tags: []int{lsp.TagDeprecated}},
		{Range: rng(4, 5), Severity: lsp.SevHint, Message: "x is never used", Tags: []int{lsp.TagUnnecessary}},
	})
	raw := strings.Join(h.m.Render(), "\n")
	st := view.Style{FG: h.m.theme.Unused, BG: h.m.theme.CaretRow}
	if !strings.Contains(raw, ";9;") && !strings.Contains(raw, "\x1b[0;9") {
		t.Fatalf("nothing struck out")
	}
	if !strings.Contains(raw, st.SGR()+"x") {
		t.Fatal("unused code is not paler")
	}
	if strings.Contains(h.screen(), "·  1") {
		t.Fatal("no gutter mark for these")
	}
}

func TestIndentGuides(t *testing.T) {
	h := newHarness(t, map[string]string{"a.py": "def f():\n    if x:\n        a\n\n        b\n", "a.txt": "a\n        b\n"}, "a.py", "a.txt")
	if strings.Contains(strings.Split(h.screen(), "\n")[ty+1], "│") {
		t.Fatal("guides are for code")
	}
	h.m.switchTo(0)
	rows := strings.Split(h.screen(), "\n")
	for i, want := range []string{"def f():", "    if x:", "    │   a", "    │", "    │   b"} {
		if got := strings.TrimRight(string([]rune(rows[ty+i])[gx:]), " "); got != want {
			t.Errorf("row %d = %q, want %q", i, got, want)
		}
	}
}

func TestDefinitionLines(t *testing.T) {
	src := strings.Split("x\n\n// Adds.\n// Well.\nfunc add(\n\ta int,\n) int {\n\treturn a\n\n\t// end\n}\n\nvar y = 1\nvar z", "\n")
	if a, b := definitionLines(src, 4, 4); a != 2 || b != 10 {
		t.Fatalf("%d-%d", a, b)
	}
	if a, b := definitionLines(src, 12, 4); a != 12 || b != 12 {
		t.Fatalf("%d-%d", a, b)
	}
	py := strings.Split("@dec\ndef f():\n    a\n\n    b\n\ndef g():\n    c", "\n")
	if a, b := definitionLines(py, 1, 4); a != 0 || b != 4 {
		t.Fatalf("%d-%d", a, b)
	}
}

func TestQuickDefinitionWithoutServer(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "package a\n\nfunc main() { helper() }\n\n// helper helps.\nfunc helper() {\n\tprintln(42)\n}\n"}, "a.go")
	h.m.doc().Buf.SetCursor(posOf(2, 16), false)
	h.run("quick-definition")
	if h.m.peek == nil {
		t.Fatalf("no popup: %q", h.m.Status())
	}
	if scr := h.screen(); !strings.Contains(scr, "a.go:6") || !strings.Contains(scr, "│   5 // helper helps.") || !strings.Contains(scr, "println(42)") {
		t.Fatalf("popup:\n%s", scr)
	}
	h.escape()
	if h.m.peek != nil || h.m.doc().Buf.Cursor.Line != 2 {
		t.Fatal("Esc only closes it")
	}
	h.run("quick-definition")
	h.enter()
	if h.m.peek != nil || h.m.doc().Buf.Cursor.Line != 5 {
		t.Fatalf("Enter goes there: %v", h.m.doc().Buf.Cursor)
	}
}

func TestRenameInTheText(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "foo := 1\nbar(foo, 2)\n"}, "a.go")
	d := h.m.doc()
	d.Buf.SetCursor(posOf(0, 3), false)
	u := func(l, c int) lsp.Range {
		return lsp.Range{Start: lsp.Position{Line: l, Character: c}, End: lsp.Position{Line: l, Character: c + 3}}
	}
	h.m.renamePrompt(d, &lsp.Client{Encoding: lsp.UTF16}, lsp.Position{}, "foo", []lsp.Range{u(0, 0), u(1, 4), u(1, 0)})
	h.key(tea.KeyRight, 0) // keeps the name
	h.typeText("ter")
	scr := h.screen()
	if !strings.Contains(scr, "footer  := 1") || !strings.Contains(scr, "bar(footer, 2)") || !strings.Contains(scr, "Rename foo to: footer") {
		t.Fatalf("screen:\n%s", scr)
	}
	if d.Buf.Text() != "foo := 1\nbar(foo, 2)\n" {
		t.Fatal("the file changes only after Enter")
	}
	if _, cx, cy := h.m.render(); cx != gx+6 || cy != ty {
		t.Fatalf("cursor at %d,%d", cx, cy)
	}
	h.key(tea.KeyLeft, 0)
	if _, cx, _ := h.m.render(); cx != gx+5 {
		t.Fatalf("cursor at %d after Left", cx)
	}
	h.escape()
	if h.m.prompt != nil || d.renaming != nil || strings.Contains(h.screen(), "footer") {
		t.Fatal("Esc takes it back")
	}
	h.m.renamePrompt(d, &lsp.Client{Encoding: lsp.UTF16}, lsp.Position{}, "foo", nil)
	h.typeText("bar")
	if got := h.m.prompt.input.String(); got != "bar" {
		t.Fatalf("typing replaces the selected name: %q", got)
	}
}
