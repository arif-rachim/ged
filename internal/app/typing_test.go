package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lsp"
)

// at opens a file whose text has the cursor at "|" (and the other end of a
// selection at "^").
func at(t *testing.T, name, text string) *harness {
	t.Helper()
	find := func(mark string) (buffer.Pos, bool) {
		i := strings.Index(text, mark)
		if i < 0 {
			return buffer.Pos{}, false
		}
		before := text[:i]
		text = before + text[i+1:]
		return buffer.Pos{Line: strings.Count(before, "\n"), Col: len([]rune(before[strings.LastIndex(before, "\n")+1:]))}, true
	}
	a, sel := find("^")
	c, _ := find("|")
	h := newHarness(t, map[string]string{name: text}, name)
	b := h.m.doc().Buf
	b.SetCursor(c, false)
	if sel {
		b.Anchor = a
	}
	if h.m.doc().hl == nil {
		return h
	}
	h.m.onHighlight(highlightMsg{doc: h.m.doc(), version: b.Version(), spans: h.m.doc().hl.Highlight(text)})
	return h
}

// now is the text with the cursor as "|".
func (h *harness) now() string {
	b := h.m.doc().Buf
	s := b.Text()
	off := len(b.TextRange(buffer.Range{End: b.Cursor}))
	return s[:off] + "|" + s[off:]
}

func TestPostfix(t *testing.T) {
	for _, c := range [][3]string{
		{"a.ts", "  user.name.notnull|\n", "  if (user.name !== null) {\n    |\n  }\n"},
		{"a.ts", "items.map(x => x.id).log|\n", "console.log(items.map(x => x.id));|\n"},
		{"a.ts", "f(a, \"b)\").const|\n", "const name| = f(a, \"b)\");\n"},
		{"a.ts", "'x'.return|\n", "return 'x';|\n"},
		{"a.ts", "x = load().await|\n", "x = await load()|\n"},
		{"a.ts", "a[`$x`].log|\n", "console.log(a[`$x`]);|\n"},
		{"a.py", "rows[0].for|\n", "for item| in rows[0]:\n    \n"},
		{"a.go", "\topen(x).err|\n", "\tif err := open(x); err != nil {\n\t\treturn err|\n\t}\n"},
		// Not a template: members, the middle of a statement, unknown names.
		{"a.ts", "console.log|\n", "console.log | \n"},
		{"a.ts", "x = y.if|\n", "x = y.if  |\n"},
		{"a.ts", "user.nothing|\n", "user.nothing  |\n"},
	} {
		h := at(t, c[0], c[1])
		h.key(tea.KeyTab, 0)
		got := h.now()
		if strings.Contains(c[2], " |") && strings.TrimSpace(strings.ReplaceAll(got, "|", "")) == strings.TrimSpace(strings.ReplaceAll(c[1], "|", "")) {
			continue // Tab only indented
		}
		if got != c[2] {
			t.Errorf("%q gives %q, want %q", c[1], got, c[2])
		}
	}
}

func TestPostfixInTheSuggestions(t *testing.T) {
	h := at(t, "a.ts", "user.|\n")
	list := func(have ...string) string {
		var items []lsp.CompletionItem
		for _, x := range have {
			items = append(items, lsp.CompletionItem{Label: x})
		}
		h.m.onCompletion(lspCompletionMsg{seq: h.m.lsp.compSeq, doc: h.m.doc(), start: 5, items: items})
		var out []string
		for _, i := range h.m.lsp.comp.shown {
			out = append(out, h.m.lsp.comp.items[i].Label)
		}
		return strings.Join(out, " ")
	}
	if got := list("zip", "log"); !strings.HasPrefix(got, "log zip await const") || strings.Count(got, "log") != 1 {
		t.Fatalf("members first, no template for a member's name: %s", got)
	}
	list("zip")
	h.typeText("notn")
	h.key(tea.KeyDown, 0)
	h.enter()
	if got := h.now(); got != "if (user !== null) {\n  |\n}\n" {
		t.Fatalf("%q", got)
	}
}

func TestSurroundWith(t *testing.T) {
	surroundBy := func(h *harness, name string) {
		h.run("surround-with")
		h.typeText(name)
		h.enter()
	}
	h := at(t, "a.ts", "function f() {\n  ^a();\n  if (b) {\n    c(\"$x\");\n  }|\n}\n")
	surroundBy(h, "try / c")
	want := "function f() {\n  try {\n    a();\n    if (b) {\n      c(\"$x\");\n    }\n  } catch (err) {\n    \n  }\n}\n"
	if h.text() != want {
		t.Fatalf("%q", h.text())
	}
	h.ctrl('z')
	if strings.Contains(h.text(), "try") {
		t.Fatal("one undo step")
	}
	h = at(t, "a.py", "x = 1|\n")
	surroundBy(h, "if")
	if h.now() != "if |:\n    x = 1\n" {
		t.Fatalf("%q", h.now())
	}
	// The tag's name is typed once for both ends.
	h = at(t, "a.html", "<p>x</p>|\n")
	surroundBy(h, "tag")
	h.typeText("main")
	if h.text() != "<main>\n  <p>x</p>\n</main>\n" {
		t.Fatalf("%q", h.text())
	}
}

func TestCompleteStatement(t *testing.T) {
	for _, c := range [][3]string{
		{"a.ts", "  foo(bar(1|\n", "  foo(bar(1));\n  |\n"},
		{"a.ts", "foo(\"a|\n", "foo(\"a\");\n|\n"},
		{"a.ts", "if (a|)\n", "if (a) {\n  |\n}\n"},
		{"a.ts", "if|\n", "if (|) {\n  \n}\n"},
		{"a.ts", "if (a) {|\n  b();\n}\n", "if (a) {\n  |\n  b();\n}\n"},
		{"a.ts", "const x = {|\n", "const x = {\n  |\n}\n"},
		{"a.ts", "a();|\n", "a();\n|\n"},
		{"a.ts", "a()\nb()\nc(|\n", "a()\nb()\nc()\n|\n"}, // a file without semicolons
		{"a.ts", "// note|\n", "// note\n|\n"},
		{"a.go", "\tif x|\n", "\tif x {\n\t\t|\n\t}\n"},
		{"a.go", "\tf(x|\n", "\tf(x)\n\t|\n"},
		{"a.py", "def f(a|\n", "def f(a):\n    |\n"},
		{"a.py", "print(a|\n", "print(a)\n|\n"},
		{"a.css", ".a|\n", ".a {\n  |\n}\n"},
		{"a.css", ".a {\n  color: red|\n}\n", ".a {\n  color: red;\n  |\n}\n"},
	} {
		h := at(t, c[0], c[1])
		h.run("complete-statement")
		if got := h.now(); got != c[2] {
			t.Errorf("%q gives %q, want %q", c[1], got, c[2])
		}
		h.ctrl('z')
		if got := h.text(); got != strings.ReplaceAll(c[1], "|", "") {
			t.Errorf("undo gives %q", got)
		}
	}
}

func TestJoinLinesAndCase(t *testing.T) {
	for _, c := range [][4]string{
		{"a.ts", "join-lines", "f(|\n    a,\n    b)\n", "f(|a,\n    b)\n"},
		{"a.ts", "join-lines", "^f(\n  a,\n  b\n)|\n", "f(a, b|)\n"},
		{"a.ts", "join-lines", "// one|\n  // two\n", "// one| two\n"},
		{"a.ts", "join-lines", "x|", "x|"},
		{"a.ts", "toggle-case", "foo ba|r\n", "foo BA|R\n"},
		{"a.ts", "toggle-case", "^FOO B|AR\n", "foo b|AR\n"},
	} {
		h := at(t, c[0], c[2])
		h.run(c[1])
		if got := h.now(); got != c[3] {
			t.Errorf("%s of %q gives %q, want %q", c[1], c[2], got, c[3])
		}
	}
}

func TestTagPairs(t *testing.T) {
	for _, c := range []struct{ name, text, keys, want string }{
		{"a.html", "<div| class=\"a>b\"><div></div></div>\n", "x", "<divx class=\"a>b\"><div></div></divx>\n"},
		{"a.html", "<b>a</b|>\n", "\b" + "strong", "<strong>a</strong>\n"},
		{"a.html", "<b|>a</b>\n", " id", "<b id>a</b>\n"}, // an attribute
		{"a.html", "<br|/><p></p>\n", "x", "<brx/><p></p>\n"},
		{"a.tsx", "const a = <A.B| on={() => x > 1 ? <i/> : 2}>hi</A.B>;\n", "c", "const a = <A.Bc on={() => x > 1 ? <i/> : 2}>hi</A.Bc>;\n"},
		{"a.tsx", "const f = <T|,>(a: T) => a;\n", "x", "const f = <Tx,>(a: T) => a;\n"},
		{"a.xml", "<a>\n  <b|>\n  </b>\n</a>\n", "c", "<a>\n  <bc>\n  </bc>\n</a>\n"},
	} {
		h := at(t, c.name, c.text)
		for _, r := range c.keys {
			if r == '\b' {
				h.key(tea.KeyBackspace, 0)
			} else {
				h.typeText(string(r))
			}
		}
		if h.text() != c.want {
			t.Errorf("%q + %q gives %q, want %q", c.text, c.keys, h.text(), c.want)
		}
	}
	h := at(t, "a.html", "<div|>\n</div>\n")
	h.typeText("s")
	h.ctrl('z')
	if h.text() != "<div>\n</div>\n" {
		t.Fatalf("one undo step for both: %q", h.text())
	}
}

func TestClipboardHistory(t *testing.T) {
	h := at(t, "a.txt", "|one\ntwo\nthree\n")
	h.run("paste-from-history")
	if h.m.picker != nil {
		t.Fatal("nothing copied yet")
	}
	for range 3 {
		h.ctrl('c')
		h.key(tea.KeyDown, 0)
	}
	h.run("paste-from-history")
	var got []string
	for _, it := range h.m.picker.list.Items {
		got = append(got, it.Label)
	}
	if strings.Join(got, " ") != "three two one" {
		t.Fatalf("%v", got)
	}
	h.typeText("tw")
	h.enter()
	if h.text() != "one\ntwo\nthree\ntwo\n" || h.m.clips[0] != "two\n" || len(h.m.clips) != 3 {
		t.Fatalf("%q %q", h.text(), h.m.clips)
	}
}
