package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lsp"
)

func (h *harness) text() string { return h.m.doc().Buf.Text() }

func (h *harness) want(what, want string) {
	h.t.Helper()
	if got := h.text(); got != want {
		h.t.Fatalf("%s:\n got %q\nwant %q", what, got, want)
	}
}

func (h *harness) cursor(line, col int) {
	h.m.doc().Buf.SetCursor(buffer.Pos{Line: line, Col: col}, false)
}

func (h *harness) selected() string {
	return h.m.doc().Buf.TextRange(h.m.doc().Buf.Selection())
}

func TestCaretsAtOccurrences(t *testing.T) {
	const src = "let a = foo;\nfoo(food, foo);\n"
	h := newHarness(t, map[string]string{"a.ts": src}, "a.ts")
	h.cursor(0, 9)
	for i := 0; i < 5; i++ { // the word, two more, then nothing
		h.key('j', tea.ModAlt)
	}
	if n := len(h.m.doc().carets()); n != 2 {
		t.Fatalf("%d extra carets", n)
	}
	h.typeText("bar(") // typing merges into one step; brackets close
	h.want("type", "let a = bar();\nbar((food, bar());\n")
	h.typeText("1")
	h.key(tea.KeyBackspace, 0)
	h.want("backspace", "let a = bar();\nbar((food, bar());\n")
	h.key(tea.KeyLeft, tea.ModShift)
	h.key(tea.KeyEnter, 0)
	if got := strings.Count(h.text(), "\n"); got != 5 {
		t.Fatalf("newline at each caret: %q", h.text())
	}
	for h.m.doc().Buf.CanUndo() {
		h.ctrl('z')
	}
	h.want("undo", src)
	// All at once, then Esc leaves one cursor.
	h.cursor(0, 9)
	h.m.RunCommand("select-all-occurrences")
	h.typeText("x")
	h.want("all", "let a = x;\nx(food, x);\n")
	h.key(tea.KeyEscape, 0)
	h.typeText("y")
	if strings.Count(h.text(), "y") != 1 {
		t.Fatalf("after esc %q", h.text())
	}
}

func TestCaretsColumnsCopyAndClick(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "ab\ncd\nef\n"}, "a.txt")
	h.cursor(0, 0)
	h.m.RunCommand("add-caret-below")
	h.m.RunCommand("add-caret-below")
	h.key(tea.KeyRight, tea.ModShift)
	h.ctrl('x')
	h.want("cut", "b\nd\nf\n")
	h.key(tea.KeyEnd, 0)
	h.ctrl('v')
	h.want("paste one each", "ba\ndc\nfe\n")
	// A screen with every caret.
	if scr := strings.Join(h.m.Render(), "\n"); strings.Count(scr, "\x1b[0;7m") != 2 {
		t.Fatalf("carets not drawn: %q", scr)
	}
	// Alt+click adds, again removes; a plain click ends it.
	h.clickAt(gx, ty, 0)
	h.clickAt(gx, ty+1, tea.ModAlt)
	h.update(tea.MouseReleaseMsg{X: gx, Y: ty + 1})
	h.typeText("-")
	h.want("alt+click", "-ba\n-dc\nfe\n")
	h.clickAt(gx, ty+2, 0)
	h.typeText("+")
	h.want("click", "-ba\n-dc\n+fe\n")
}

func TestMoveLines(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "a\nb\nc"}, "a.txt")
	h.cursor(0, 1)
	h.m.RunCommand("move-lines-up")
	h.m.RunCommand("move-lines-down")
	h.m.RunCommand("move-lines-down")
	h.m.RunCommand("move-lines-down")
	h.want("down", "b\nc\na")
	if c := h.m.doc().Buf.Cursor; c != (buffer.Pos{Line: 2, Col: 1}) {
		t.Fatalf("cursor %v", c)
	}
	h.m.RunCommand("move-lines-up")
	h.want("up", "b\na\nc")
}

func TestBracketsAndExtendSelection(t *testing.T) {
	src := "function f(a) {\n  // ( not this\n  go(x, call(\"a )b\", y));\n}\n"
	h := newHarness(t, map[string]string{"a.ts": src}, "a.ts")
	h.m.Render()
	h.cursor(2, 5)
	if a, b, ok := h.m.doc().cursorBrackets(); !ok || a != (buffer.Pos{Line: 2, Col: 4}) || b != (buffer.Pos{Line: 2, Col: 23}) {
		t.Fatalf("pair %v %v %v", a, b, ok)
	}
	h.m.RunCommand("goto-bracket")
	if c := h.m.doc().Buf.Cursor; c != (buffer.Pos{Line: 2, Col: 24}) {
		t.Fatalf("goto %v", c)
	}
	h.cursor(1, 6) // in a comment
	if _, _, ok := h.m.doc().cursorBrackets(); ok {
		t.Fatal("bracket in a comment")
	}
	h.cursor(2, 14)
	var got []string
	for i := 0; i < 20; i++ {
		before := h.selected()
		h.m.RunCommand("extend-selection")
		if h.selected() == before {
			break
		}
		got = append(got, h.selected())
	}
	for _, want := range []string{"a", "a )b", `"a )b"`, `"a )b", y`, `("a )b", y)`, `call("a )b", y)`, `x, call("a )b", y)`,
		`go(x, call("a )b", y))`, `go(x, call("a )b", y));`, strings.TrimSuffix(src, "\n"), src} {
		found := false
		for _, g := range got {
			found = found || g == want
		}
		if !found {
			t.Errorf("no step %q in %q", want, got)
		}
	}
	for range got {
		h.m.RunCommand("shrink-selection")
	}
	if h.m.doc().Buf.HasSelection() {
		t.Fatalf("shrink left %q", h.selected())
	}
}

func TestLiveTemplates(t *testing.T) {
	h := newHarness(t, map[string]string{"a.ts": "  \n"}, "a.ts")
	h.cursor(0, 2)
	h.typeText("fori")
	h.key(tea.KeyTab, 0)
	if h.selected() != "i" {
		t.Fatalf("first place %q in %q", h.selected(), h.text())
	}
	h.typeText("k")
	h.key(tea.KeyTab, 0)
	h.typeText("items.length")
	h.key(tea.KeyTab, tea.ModShift)
	if h.selected() != "k" {
		t.Fatalf("back to %q", h.selected())
	}
	h.key(tea.KeyTab, 0)
	h.key(tea.KeyTab, 0)
	h.typeText("log")
	h.key(tea.KeyTab, 0)
	h.typeText("k")
	h.want("template", "  for (let k = 0; i < items.length; i++) {\n    console.log(k);\n  }\n")
	h.key(tea.KeyTab, 0)
	h.key(tea.KeyTab, 0) // done: an ordinary tab again
	if !strings.Contains(h.text(), "console.log(k);  ") && !strings.Contains(h.text(), "console.log(k); ") {
		t.Fatalf("tab: %q", h.text())
	}
	// Not after a dot, in strings, or in other languages.
	for _, s := range []string{"x.log", "\"log"} {
		h.m.doc().Buf.SetCursor(h.m.doc().Buf.End(), false)
		h.typeText(s)
		h.key(tea.KeyTab, 0)
		if strings.Count(h.text(), "console") != 1 {
			t.Fatalf("%s expanded: %q", s, h.text())
		}
	}
	h.cfg.Templates = map[string]map[string]string{"javascript": {"hi": "hello $1!", "log": ""}}
	h.m.doc().Buf.SetCursor(h.m.doc().Buf.End(), false)
	h.key(tea.KeyEnter, 0)
	h.typeText("hi")
	h.key(tea.KeyTab, 0)
	h.typeText("you")
	if !strings.Contains(h.text(), "hello you!") {
		t.Fatalf("own template: %q", h.text())
	}
}

func TestCompletionSnippetStops(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": ""}, "a.txt")
	h.typeText("ad")
	it := lsp.CompletionItem{Label: "add", InsertText: "add(${1:first}, ${2:second})", InsertTextFormat: 2}
	openComp(h, it)
	h.key(tea.KeyEnter, 0)
	h.typeText("1")
	h.key(tea.KeyTab, 0)
	h.typeText("22")
	h.key(tea.KeyTab, 0)
	h.typeText(";")
	h.want("snippet", "add(1, 22);")
	// The call has its brackets already.
	h.m.doc().Buf.SetCursor(buffer.Pos{Col: 3}, false)
	openComp(h, it)
	if h.m.lsp.comp != nil {
		h.key(tea.KeyTab, 0)
	}
	if strings.Count(h.text(), "(") != 1 {
		t.Fatalf("doubled: %q", h.text())
	}
}
