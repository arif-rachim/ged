package app

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/arif-rachim/ged/internal/highlight"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/view"
)

func (h *harness) highlight() {
	d := h.m.doc()
	h.m.onHighlight(highlightMsg{doc: d, version: d.Buf.Version(), spans: d.hl.Highlight(d.Buf.Text())})
}

func TestSoftWrap(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("word ", 50)) // 249 cells
	h := newHarness(t, map[string]string{"a.txt": "first\n" + long + "\nlast\n"}, "a.txt")
	b := h.m.doc().Buf
	h.key('z', tea.ModAlt)
	if scr := h.screen(); strings.Count(scr, "word") != 50 {
		t.Fatalf("not all on the screen:\n%s", scr)
	}
	// Down goes row by row and keeps the column.
	b.SetCursor(posOf(0, 3), false)
	var got []string
	for range 4 {
		h.key(tea.KeyDown, 0)
		_, cx, cy := h.m.render()
		got = append(got, fmt.Sprint(b.Cursor.Line, " ", cx-gx, " ", cy))
	}
	if b.Cursor != posOf(2, 3) || !strings.HasPrefix(got[1], "1 3 ") {
		t.Fatalf("%v %v", got, b.Cursor)
	}
	h.key(tea.KeyUp, 0)
	if b.Cursor.Line != 1 || b.Cursor.Col < 180 {
		t.Fatalf("up goes to the last row of the line: %v", b.Cursor)
	}
	h.key('z', tea.ModAlt)
	if scr := h.screen(); strings.Count(scr, "word") > 20 {
		t.Fatal("still wrapped")
	}
}

// Whatever is done, the cursor is on the screen, and a click on its cell
// leads back to it.
func TestSoftWrapCursorAndMouseAgree(t *testing.T) {
	rnd := rand.New(rand.NewSource(4))
	var sb strings.Builder
	for i := range 60 {
		sb.WriteString(strings.Repeat(" ", i%3*2))
		for range rnd.Intn(60) {
			sb.WriteString([]string{"a ", "word ", "日本 ", "x\ty ", "longerword", "{ "}[rnd.Intn(6)])
		}
		sb.WriteString("\n")
	}
	h := newHarness(t, map[string]string{"a.js": sb.String()}, "a.js")
	h.cfg.SoftWrap = true
	h.run("split-right")
	d := h.m.doc()
	keys := []rune{tea.KeyUp, tea.KeyDown, tea.KeyLeft, tea.KeyRight, tea.KeyHome, tea.KeyEnd, tea.KeyPgUp, tea.KeyPgDown}
	for i := range 1500 {
		switch rnd.Intn(12) {
		case 0:
			h.typeText("ab cd")
		case 1:
			d.Buf.SetCursor(d.Buf.Clamp(posOf(rnd.Intn(60), rnd.Intn(200))), false)
			h.update(nil)
		case 2:
			h.update(tea.MouseWheelMsg{X: 70, Y: 10, Button: []tea.MouseButton{tea.MouseWheelUp, tea.MouseWheelDown}[rnd.Intn(2)]})
			continue // the cursor may be out of sight
		case 3:
			h.update(tea.WindowSizeMsg{Width: 80 + rnd.Intn(60), Height: 14 + rnd.Intn(20)})
		default:
			h.key(keys[rnd.Intn(len(keys))], 0)
		}
		lines, cx, cy := h.m.render()
		if cx < 0 {
			t.Fatalf("step %d: cursor %v not on the screen, view %+v", i, d.Buf.Cursor, d.View)
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w != h.m.width {
				t.Fatalf("step %d: a row is %d cells wide, not %d: %q", i, w, h.m.width, ansi.Strip(l))
			}
		}
		_, row := h.m.regionAt(cy)
		if p, _ := h.m.posAt(cx-h.m.editorX(), row); p != d.Buf.Cursor {
			t.Fatalf("step %d: cell %d,%d is %v, the cursor %v", i, cx, cy, p, d.Buf.Cursor)
		}
	}
}

func TestBreadcrumbs(t *testing.T) {
	src := "class UserService {\n  login(a) {\n    if (a) {\n      items.map((x) => {\n        go();\n      });\n    }\n  }\n}\n"
	h := newHarness(t, map[string]string{"a.ts": src, "a.css": "@media print {\n  .a > b {\n    color: red;\n  }\n}\n",
		"a.json": "{\n  \"scripts\": {\n    \"dev\": \"x\"\n  }\n}\n", "a.html": "<main>\n  <p class=\"a\">\n    x\n  </p>\n</main>\n",
		"a.go": "func (s *Svc) Run(a int) {\n\tfor {\n\t\tx()\n\t}\n}\n"}, "a.ts", "a.css", "a.json", "a.html", "a.go")
	crumbs := func(line int) string {
		h.m.doc().Buf.SetCursor(posOf(line, 99), false)
		h.update(nil)
		lines := h.m.Render()
		return strings.TrimSpace(ansi.Strip(lines[len(lines)-2]))
	}
	for _, c := range []struct {
		tab, line int
		want      string
	}{
		{0, 4, "UserService › login() › if › items.map()"},
		{0, 7, "UserService › login()"}, // its closing bracket
		{0, 1, "UserService › login()"},
		{1, 2, "@media print › .a > b"},
		{2, 2, "scripts"},
		{3, 2, "main › p"},
		{4, 2, "Run() › for"},
	} {
		h.m.switchTo(c.tab)
		if got := crumbs(c.line); got != c.want {
			t.Errorf("tab %d line %d: %q, want %q", c.tab, c.line, got, c.want)
		}
	}
	h.m.switchTo(0)
	crumbs(4)
	h.clickAt(17, h.m.height-2, 0) // login()
	if cur := h.m.doc().Buf.Cursor; cur != posOf(1, 2) {
		t.Fatalf("click went to %v", cur)
	}
}

func TestOpenAtLineShowsTheWholeFile(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "/**\n * x\n */\n" + strings.Repeat("x\n", 18)})
	m := New(Options{Root: h.dir, Config: h.cfg, Files: []OpenRequest{{Path: h.path("a.go"), Line: 17, Col: 1}}, NoServices: true, Now: h.clock.now})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if d := m.doc(); d.View.Top != 0 || d.Buf.Cursor.Line != 16 {
		t.Fatalf("%+v %v", d.View, d.Buf.Cursor)
	}
	if got := m.doc().ancestors(1); len(got) != 0 {
		t.Fatalf("a comment is no block: %v", got)
	}
}

func TestColorSamples(t *testing.T) {
	css := "a:hover { }\n#fff {\n  color: #f80;\n  background: rgb(0, 128 255) hsl(120deg 100% 50%);\n  border: 1px solid tomato;\n  --red-x: #12345678;\n  tab-size: 4\n}\n"
	h := newHarness(t, map[string]string{"a.css": css, "a.ts": "const a = '#ff0000'; // #00ff00\nx.#fff = red;\n"}, "a.css", "a.ts")
	samples := func(line int) string {
		var out []string
		for _, n := range h.m.doc().inlays(line) {
			out = append(out, fmt.Sprintf("%d:%06x", n.Col, n.Style.FG&0xffffff))
		}
		return strings.Join(out, " ")
	}
	h.m.switchTo(0)
	h.update(nil)
	h.highlight()
	for l, want := range []string{"", "", "9:ff8800", "14:0080ff 30:00ff00", "20:ff6347", "11:123456", "", ""} {
		if got := samples(l); got != want {
			t.Errorf("css line %d: %q, want %q", l, got, want)
		}
	}
	if !strings.Contains(h.screen(), "color: ■ #f80;") {
		t.Error(h.screen())
	}
	h.m.switchTo(1)
	h.update(nil)
	h.highlight()
	if got := samples(0) + "|" + samples(1); !strings.HasPrefix(got, "11:ff0000") || !strings.HasSuffix(got, "|") {
		t.Errorf("only in strings: %s", got)
	}
	h.cfg.ColorPreview = false
	h.update(nil)
	if samples(0) != "" {
		t.Error("switched off")
	}
}

func TestRainbowBrackets(t *testing.T) {
	h := newHarness(t, map[string]string{"a.js": "f([\n  g(\"(\"), // )\n]);\n"}, "a.js")
	h.highlight()
	m := h.m
	out := map[int][]view.Mark{}
	m.rainbowMarks(m.doc(), []int{0, 1, 2, 3}, out)
	var got []string
	for l := range 3 {
		for _, k := range out[l] {
			for i, c := range m.theme.Rainbow {
				if c == k.FG {
					got = append(got, fmt.Sprintf("%d:%d=%d", l, k.Start, i))
				}
			}
		}
	}
	if s := strings.Join(got, " "); s != "0:1=0 0:2=1 1:3=2 1:7=2 2:0=1 2:1=0" {
		t.Fatal(s)
	}
}

func TestUsageCounts(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "func add() {\n}\n\nfunc sub() {}\n"}, "a.go")
	d := h.m.doc()
	d.uses.asked = map[int]bool{}
	list := []lsp.DocumentSymbol{
		{Name: "add", Kind: symFunction}, {Name: "main", Kind: symFunction}, {Name: "x", Kind: 13},
		{Name: "T", Kind: symClass, Children: []lsp.DocumentSymbol{{Name: "run", Kind: symMethod, Children: []lsp.DocumentSymbol{{Name: "inner", Kind: symFunction}}}}},
		{Name: "(*T).Go", Kind: symMethod}, {Name: "it('works') callback", Kind: symFunction},
	}
	var names []string
	for _, s := range countedSymbols(list, nil) {
		names = append(names, s.name)
	}
	if got := strings.Join(names, " "); got != "add T run Go" {
		t.Fatal(got)
	}
	syms := []useSymbol{{"add", lsp.Position{Line: 0, Character: 5}}, {"sub", lsp.Position{Line: 3, Character: 5}}}
	h.m.onUseCount(useCountMsg{d: d, seq: d.uses.seq, version: d.Buf.Version(), syms: syms, asked: syms, counts: []int{3, 0}})
	scr := h.screen()
	if !strings.Contains(scr, "func add() {   3 usages") || !strings.Contains(scr, "func sub() {}   no usages") {
		t.Fatal(scr)
	}
	// They stay with their lines.
	d.Buf.Insert(posOf(1, 0), "\n")
	if d.useText(4) != "no usages" || d.useText(3) != "" || d.useText(0) != "3 usages" {
		t.Fatalf("%v", d.uses.counts)
	}
	h.clickAt(gx+16, ty, 0)
	if d.Buf.Cursor != posOf(0, 5) || h.m.panel == nil {
		t.Fatalf("a click lists them: %v", d.Buf.Cursor)
	}
}

func TestMarkdown(t *testing.T) {
	th := &view.DefaultTheme
	src := "# Title\n```go\nfunc Add(a int) int\n```\nAdds *two* **big** `numbers` &lt;b&gt; a\\_b snake_case_x.\n\n\n---\n- see [docs](https://x.y/z) and some more words here\n\n"
	out := renderMarkdown(src, 30, th)
	var plain []string
	for _, l := range out {
		plain = append(plain, strings.TrimRight(ansi.Strip(l), " "))
		if ansi.StringWidth(l) > 30 {
			t.Errorf("too wide: %q", ansi.Strip(l))
		}
	}
	want := "Title\nfunc Add(a int) int\nAdds two big numbers <b> a_b\nsnake_case_x.\n\n" + strings.Repeat("─", 30) + "\n• see docs and some more words\n  here"
	if got := strings.Join(plain, "\n"); got != want {
		t.Fatalf("%s\nwant\n%s", got, want)
	}
	all := strings.Join(out, "\n")
	kw := th.Syntax[highlight.Keyword]
	kw.BG = th.Panel.BG
	if !strings.Contains(all, kw.SGR()+"func") {
		t.Error("code has no colours")
	}
}

func TestQuickDocumentation(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "func add() {\n\tother()\n}\n"}, "a.go")
	h.highlight()
	m := h.m
	long := strings.Repeat("line\n", 40)
	m.onHover(lspHoverMsg{pop: &docPop{doc: m.doc()}, parts: []string{"top\n" + long}})
	if scr := h.screen(); !strings.Contains(scr, "top") || !strings.Contains(scr, "more lines") {
		t.Fatal(scr)
	}
	h.key(tea.KeyPgDown, 0)
	if scr := h.screen(); m.lsp.hover == nil || strings.Contains(scr, "top") {
		t.Fatal("PgDn scrolls it")
	}
	h.key(tea.KeyEscape, 0)
	if m.lsp.hover != nil {
		t.Fatal("Esc closes it")
	}
	// With the mouse it lives as long as the mouse is on the name or on it.
	mo := tea.Mouse{X: gx + 6, Y: ty}
	_, word, ok := m.nameUnder(mo)
	if !ok || m.doc().Buf.TextRange(word) != "add" {
		t.Fatalf("%v %v", word, ok)
	}
	pop := &docPop{doc: m.doc(), mouse: true, x: mo.X, y: mo.Y, word: word}
	m.onHover(lspHoverMsg{pop: pop, parts: []string{"adds"}, seq: m.mouse.restSeq - 1})
	if m.lsp.hover != nil {
		t.Fatal("the mouse has moved on")
	}
	m.onHover(lspHoverMsg{pop: pop, parts: []string{"adds"}, seq: m.mouse.restSeq})
	h.screen()
	for _, at := range [][2]int{{gx + 7, ty}, {pop.box.x + 1, pop.box.y + 1}} {
		h.update(tea.MouseMotionMsg{X: at[0], Y: at[1], Button: tea.MouseNone})
		if m.lsp.hover == nil {
			t.Fatalf("closed at %v", at)
		}
	}
	h.update(tea.MouseMotionMsg{X: 70, Y: 20, Button: tea.MouseNone})
	if m.lsp.hover != nil {
		t.Fatal("still there")
	}
	if _, _, ok := m.nameUnder(tea.Mouse{X: gx + 1, Y: ty}); ok {
		t.Fatal("func is a keyword")
	}
}
