package fixes

import (
	"strings"
	"testing"

	"github.com/arif-rachim/ged/internal/buffer"
)

// problem marks the part of src between « and ».
func problem(t *testing.T, src, msg string) ([]string, Problem) {
	t.Helper()
	a := strings.Index(src, "«")
	if a < 0 {
		t.Fatalf("no mark in %q", src)
	}
	pos := func(s string) buffer.Pos {
		l := strings.Split(s, "\n")
		return buffer.Pos{Line: len(l) - 1, Col: len([]rune(l[len(l)-1]))}
	}
	p := Problem{Message: msg, Error: true}
	p.Range.Start = pos(src[:a])
	src = strings.Replace(src, "«", "", 1)
	b := strings.Index(src, "»")
	p.Range.End = pos(src[:b])
	return strings.Split(strings.Replace(src, "»", "", 1), "\n"), p
}

func apply(lines []string, f Fix) string {
	b := buffer.New(strings.Join(lines, "\n"))
	for _, e := range f.Edits {
		b.Replace(buffer.Range{Start: buffer.Pos{Line: e.StartLine, Col: e.StartCol}, End: buffer.Pos{Line: e.EndLine, Col: e.EndCol}}, e.NewText)
	}
	return b.Text()
}

func TestFixes(t *testing.T) {
	for _, c := range []struct{ lang, src, msg, title, want string }{
		{"typescript", "log(«usr».name)", "Cannot find name 'usr'. Did you mean 'user'?", "Change to 'user'", "log(user.name)"},
		{"typescript", "é.«nme»", "Property 'nme' does not exist on type '{ name: string; }'. Did you mean 'name'?", "Change to 'name'", "é.name"},
		{"typescript", "import { «a», b as c } from 'x'\nc", "'a' is declared but its value is never read.", "Remove unused import 'a'", "import { b as c } from 'x'\nc"},
		{"typescript", "import D, { «a» } from 'x'\nD", "'a' is declared but its value is never read.", "Remove unused import 'a'", "import D from 'x'\nD"},
		{"typescript", "«import { a } from 'x'»\nb", "'a' is declared but its value is never read.", "Remove unused import 'a'", "b"},
		{"typescript", "import {\n  a,\n  «b»,\n} from 'x'\na", "'b' is declared but its value is never read.", "Remove unused import 'b'", "import {\n  a,\n} from 'x'\na"},
		{"typescript", "const «x» = 1\ny", "'x' is declared but its value is never read.", "Remove unused 'x'", "y"},
		{"typescript", "const «x» = run()\ny", "'x' is declared but its value is never read.", "", ""}, // may do something
		{"typescript", "const f = («a», b) => b", "'a' is declared but its value is never read.", "Rename to '_a' (unused on purpose)", "const f = (_a, b) => b"},
		{"python", "import «sys», os\nos", `Import "sys" is not accessed`, "Remove unused import 'sys'", "import os\nos"},
		{"python", "from a import «b»\nx", `Import "b" is not accessed`, "Remove unused import 'b'", "x"},
		{"go", "import (\n\t\"fmt\"\n\t«\"os\"»\n)\n", `"os" imported and not used`, "Remove unused import", "import (\n\t\"fmt\"\n)\n"},
		{"javascript", "foo(1\n«bar»()", "')' expected.", "Add missing ')'", "foo(1)\nbar()"},
		{"javascript", "log('a'\n«let» b", "',' expected.", "Add missing ')'", "log('a')\nlet b"},
		{"python", "def f«(»:\n  pass", `"(" was not closed`, "Add missing ')'", "def f():\n  pass"},
		{"python", "if x«»\n  pass", `Expected ":"`, "Add missing ':'", "if x:\n  pass"},
		{"python", "def f():\n«x» = 1", "Expected indented block", "Add 'pass'", "def f():\n    pass\nx = 1"},
		{"json", "{\n  \"a\": 1\n  «\"b\"»: 2\n}", "Expected comma", "Add missing ','", "{\n  \"a\": 1,\n  \"b\": 2\n}"},
		{"json", "{\n  \"a\": 1«,»\n}", "Trailing comma", "Remove the trailing comma", "{\n  \"a\": 1\n}"},
		{"json", "{ «'a'»: 1 }", "Property keys must be doublequoted", "Use double quotes", `{ "a": 1 }`},
		{"css", "a { color: red\n  «b»: 1 }", "semi-colon expected", "Add missing ';'", "a { color: red;\n  b: 1 }"},
		{"css", "a { color: red;\n«»", "} expected", "Add missing '}'", "a { color: red;}\n"},
		{"yaml", "c: [1, 2\n«a»: 3", "Flow sequence in block collection must be sufficiently indented and end with a ]", "Add missing ']'", "c: [1, 2]\na: 3"},
		{"bash", "f() {\n  «if» true; then\n    x\n}\n", "Couldn't find 'fi' for this 'if'.", "Add 'fi' at the end", "f() {\n  if true; then\n    x\n}\n  fi\n"},
		{"typescript", "function g() {\n  «await» f()\n}", "'await' expressions are only allowed within async functions and at the top levels of modules.", "Make the function async", "async function g() {\n  await f()\n}"},
		{"typescript", "const g = (a: number) => {\n  if (a) {\n    «await» f()\n  }\n}", "'await' expressions are only allowed within async functions", "Make the function async", "const g = async (a: number) => {\n  if (a) {\n    await f()\n  }\n}"},
		{"typescript", "class A {\n  private run(x: T): void {\n    «await» f()\n  }\n}", "'await' expressions are only allowed within async functions", "Make the function async", "class A {\n  private async run(x: T): void {\n    await f()\n  }\n}"},
		{"python", "def g():\n  «await» f()", `"await" allowed only within async function`, "Make the function async", "async def g():\n  await f()"},
		{"typescript", "«user».name", "'user' is possibly 'undefined'.", "Use ?. (skip it when there is nothing)", "user?.name"},
		{"typescript", "«user».name = 1", "'user' is possibly 'null'.", "", ""},
		{"typescript", "let «n»: number = 'x'", "Type 'string' is not assignable to type 'number'.", "Change the type to 'string'", "let n: string = 'x'"},
		{"typescript", "const x = «foo»(1, 'a,b')\n", "Cannot find name 'foo'.", "Create function 'foo'", "const x = foo(1, 'a,b')\n\nfunction foo(arg1: unknown, arg2: unknown) {\n}\n"},
		{"python", "import os\ndef a():\n    «foo»(1)\n", `"foo" is not defined`, "Create function 'foo'", "import os\ndef foo(arg1):\n    pass\n\n\ndef a():\n    foo(1)\n"},
		{"xml", "<a><b>x</«bb»></a>", "</bb> should close <b>", "Change to </b>", "<a><b>x</b></a>"},
		{"xml", "<a>\n  <«b»>\n    <c/>\n</a>", "<b> is never closed", "Add </b>", "<a>\n  <b>\n    <c/>\n  </b>\n</a>"},
		{"xml", "<a>\n  <«b»>\n</a>", "<b> is never closed", "Add </b>", "<a>\n  <b>\n  </b>\n</a>"},
		{"html", "<div></«span»></div>", "</span> closes nothing", "Remove </span>", "<div></div>"},
		{"makefile", "all:\n«    »echo hi", "Commands must start with a tab, not spaces", "Use a tab", "all:\n\techo hi"},
		{"typescript", "  «x»()", "Something else", "Ignore with // @ts-expect-error", "  // @ts-expect-error\n  x()"},
	} {
		lines, p := problem(t, c.src, c.msg)
		fs := For(lines, c.lang, p)
		if c.title == "" {
			if len(fs) > 0 && !fs[0].Last {
				t.Errorf("%s %q: unwanted %q", c.lang, c.src, fs[0].Title)
			}
			continue
		}
		if len(fs) == 0 || fs[0].Title != c.title {
			t.Errorf("%s %q: got %+v, want %q", c.lang, c.src, fs, c.title)
			continue
		}
		if got := apply(lines, fs[0]); got != c.want {
			t.Errorf("%s %s:\n got %q\nwant %q", c.lang, c.title, got, c.want)
		}
	}
}

func TestInstall(t *testing.T) {
	for msg, want := range map[string]string{
		"Cannot find module 'zod' or its corresponding type declarations.":                                                              "zod",
		"Cannot find module '@scope/pkg/sub' or its corresponding type declarations.":                                                   "@scope/pkg",
		"Cannot find module './util' or its corresponding type declarations.":                                                           "",
		"Cannot find module '@/lib/x' or its corresponding type declarations.":                                                          "",
		"Cannot find module 'node:fs' or its corresponding type declarations.":                                                          "",
		"Could not find a declaration file for module '@a/b'. 'x' implicitly has":                                                       "@types/a__b",
		"Cannot find name 'process'. Do you need to install type definitions for node? Try `npm i --save-dev @types/node` and then add": "@types/node",
	} {
		got := ""
		for _, f := range For([]string{"import process"}, "typescript", Problem{Message: msg}) {
			got += f.Install
		}
		if got != want {
			t.Errorf("%s: %q, want %q", msg, got, want)
		}
	}
}

func TestStaleProblemIsLeftAlone(t *testing.T) {
	_, p := problem(t, "log(«usr»)", "Cannot find name 'usr'. Did you mean 'user'?")
	if fs := For([]string{"log(new)"}, "typescript", p); len(fs) > 0 {
		t.Fatalf("%+v", fs)
	}
	if fs := For([]string{""}, "typescript", Problem{Range: buffer.Range{Start: buffer.Pos{Line: 9}}}); fs != nil {
		t.Fatal("outside of the text")
	}
}

func TestClosest(t *testing.T) {
	got := Closest("usre", []string{"user", "use", "users", "other", "user"}, 3)
	if len(got) == 0 || got[0] != "user" {
		t.Fatalf("%v", got)
	}
	if got := Closest("ab", []string{"xy", "nm"}, 3); len(got) > 0 {
		t.Fatalf("%v", got)
	}
}

func TestCheckTags(t *testing.T) {
	for _, c := range []struct{ lang, src, want string }{
		{"xml", "<?xml version=\"1.0\"?>\n<!-- <x> -->\n<a b='>'><c/><![CDATA[<q>]]></a>", ""},
		{"xml", "<a><b></a>", "<b> is never closed"},
		{"xml", "<item></itme>", "</itme> should close <item>"},
		{"html", "<!DOCTYPE html>\n<ul><li>a<li>b</ul><br><img src=x><p>one<p>two", ""},
		{"html", "<script>if (a < b) { x = '<div>' }</script><style>a > b {}</style>", ""},
		{"html", "<DIV></div>", ""},
		{"html", "<div><span>x</div>", "<span> is never closed"},
		{"html", "a < b and </b>", "</b> closes nothing"},
		{"html", "<div class=", ""}, // still typing
	} {
		var msgs []string
		for _, p := range Check(c.lang, strings.Split(c.src, "\n")) {
			msgs = append(msgs, p.Message)
		}
		if got := strings.Join(msgs, "; "); got != c.want {
			t.Errorf("%q: %q, want %q", c.src, got, c.want)
		}
	}
	mk := "X = 1\nifdef X\n  Y = 2\nendif\nall: a \\\n   b\n\techo\n  bad\n"
	if ps := Check("makefile", strings.Split(mk, "\n")); len(ps) != 1 || ps[0].Range.Start.Line != 7 {
		t.Fatalf("%+v", ps)
	}
}
