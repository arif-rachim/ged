package app

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lsp"
)

// One common mistake per language, repaired with what is suggested first.
func TestSuggestionsWithRealServers(t *testing.T) {
	ts := `{"compilerOptions":{"strict":true,"noUnusedLocals":true,"module":"esnext","moduleResolution":"bundler"},"include":["*"]}`
	for _, c := range []struct {
		name, srv, file, text string
		line                  int
		hint, want            string
		files                 map[string]string
	}{
		{"ts typo", "typescript", "a.ts", "export const user = { name: 'a' }\nuser.nme\n", 1, "Change to 'name'", "user.name", map[string]string{"tsconfig.json": ts}},
		{"ts import", "typescript", "a.ts", "formatMoney(1)\nexport {}\n", 0, "import", "from \"./util\"", map[string]string{"tsconfig.json": ts, "util.ts": "export function formatMoney(n: number) { return n }\n"}},
		{"ts unused import", "typescript", "a.ts", "import { x, y } from './util'\nexport const z = x\n", 0, "Remove unused import 'y'", "import { x } from", map[string]string{"tsconfig.json": ts, "util.ts": "export const x = 1, y = 2\n"}},
		{"ts await", "typescript", "a.ts", "export function f() {\n  await g()\n}\nasync function g() {}\n", 1, "Make the function async", "export async function f", map[string]string{"tsconfig.json": ts}},
		{"js bracket", "typescript", "a.js", "console.log('a'\nlet b = 1\n", 1, "Add missing", "console.log('a')", nil},
		{"py typo", "python", "a.py", "customer = 1\nprint(custmer)\n", 1, "Change to 'customer'", "print(customer)", nil},
		{"py member", "python", "a.py", "name = 'a'\nname.uper()\n", 1, "Change to 'upper'", "name.upper()", nil},
		{"py import", "python", "a.py", "os.getcwd()\n", 0, "import os", "import os\n", nil},
		{"go typo", "go", "a.go", "package main\n\nfunc main() {\n\tcustomer := 1\n\tprintln(customer, custmer)\n}\n", 4, "Change to 'customer'", "println(customer, customer)", map[string]string{"go.mod": "module x\n\ngo 1.21\n"}},
		{"go member", "go", "a.go", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Printn(1)\n}\n", 5, "Change to 'Print", "fmt.Print", map[string]string{"go.mod": "module x\n\ngo 1.21\n"}},
		{"json", "json", "a.json", "{\n  \"a\": 1\n  \"b\": 2\n}\n", 2, "Add missing ','", "\"a\": 1,", nil},
		{"css", "css", "a.css", "a {\n  colr: red;\n}\n", 1, "Rename to 'color'", "color: red", nil},
		{"scss", "css", "a.scss", "a {\n  b { colr: red; }\n}\n", 1, "Rename to 'color'", "color: red", nil},
		{"yaml", "yaml", "a.yaml", "c: [1, 2\na: 3\n", 1, "Add missing ']'", "c: [1, 2]", nil},
		{"bash", "bash", "a.sh", "#!/bin/bash\nx=$1\necho $x\n", 2, "Apply fix for SC2086", `echo "$x"`, nil},
		{"html", "", "a.html", "<div>\n  <span>hi\n</div>\n", 1, "Add </span>", "</span>", nil},
		{"xml", "", "a.xml", "<a>\n  <item>x</itme>\n</a>\n", 1, "Change to </item>", "<item>x</item>", nil},
		{"makefile", "", "Makefile", "all:\n    echo hi\n", 1, "Use a tab", "\n\techo hi", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{c.file: c.text}
			for n, s := range c.files {
				files[n] = s
			}
			var m *Model
			var msgs chan tea.Msg
			var drain func()
			if c.srv != "" {
				m, msgs, drain = serverModel(t, c.srv, c.file, files)
			} else {
				h, _ := runHarness(t, files, c.file)
				m, msgs, drain = h.m, make(chan tea.Msg), func() { h.update(nil) }
			}
			if c.srv == "bash" && !strings.Contains(strings.Join(shellcheckOf(m), ""), "shellcheck") {
				t.Skip("ShellCheck not installed")
			}
			d := m.Active()
			d.Buf.SetCursor(buffer.Pos{Line: c.line, Col: d.Buf.LineLen(c.line)}, false)
			retry(t, "suggestion "+c.hint, func() bool {
				for more := true; more; {
					select {
					case msg := <-msgs:
						m.Update(msg)
					default:
						more = false
					}
					drain()
				}
				m.Update(tickMsg(time.Now()))
				drain()
				return strings.Contains(strings.ToLower(m.hint.title), strings.ToLower(c.hint))
			})
			if !strings.Contains(strings.Join(m.Render(), "\n"), "Alt+Enter: ") {
				t.Fatal("not shown behind the line")
			}
			m.RunCommand("show-actions")
			drain()
			if !m.menu.open {
				t.Fatalf("no menu: %s", m.Status())
			}
			m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			drain()
			if !strings.Contains(d.Buf.Text(), c.want) {
				t.Fatalf("status %q, text %q", m.Status(), d.Buf.Text())
			}
		})
	}
}

func shellcheckOf(m *Model) []string {
	s := m.lsp.specs["bash"]
	b, _ := s.Settings["bashIde"].(map[string]any)
	p, _ := b["shellcheckPath"].(string)
	return []string{p}
}

func TestHintAndProblemKeys(t *testing.T) {
	h := newHarness(t, map[string]string{"a.xml": "<a>\n  <b>x</bb>\n  <c>\n</a>\n"}, "a.xml")
	h.update(nil)
	if n := len(h.m.docDiags(h.m.doc())); n != 2 {
		t.Fatalf("%d problems", n)
	}
	if strings.Contains(h.screen(), "Alt+Enter:") {
		t.Fatal("hint without a problem on the line")
	}
	if !strings.Contains(strings.Join(h.m.Render(), "\n"), "\x1b[0;4;") {
		t.Fatal("nothing underlined")
	}
	h.run("next-problem")
	if !strings.Contains(h.screen(), "Alt+Enter: Change to </b>") {
		t.Fatalf("no hint:\n%s", h.screen())
	}
	h.run("next-problem")
	if l := h.m.doc().Buf.Cursor.Line; l != 2 {
		t.Fatalf("second problem: %d", l)
	}
	h.run("prev-problem")
	// A click on the hint opens the list; Enter takes the first.
	h.clickAt(gx+30, ty+1, 0)
	h.update(nil)
	if !h.m.menu.open {
		t.Fatal("click did nothing")
	}
	h.key(tea.KeyEnter, 0)
	if !strings.Contains(h.text(), "<b>x</b>") {
		t.Fatalf("%q", h.text())
	}
	h.ctrl('z')
	h.want("undo", "<a>\n  <b>x</bb>\n  <c>\n</a>\n")
	h.cfg.FixHints = false
}

// Servers with other encodings must not shift the place of a repair.
func TestOwnFixEncoding(t *testing.T) {
	h := newHarness(t, map[string]string{"a.ts": "😀x.«nme\n"}, "a.ts")
	h.m.setDiags(h.path("a.ts"), checkName, []lsp.Diagnostic{{Severity: 1, Message: "Property 'nme' does not exist on type 'X'. Did you mean 'name'?",
		Range: lsp.Range{Start: lsp.Position{Character: 4}, End: lsp.Position{Character: 7}}}})
	h.update(nil)
	h.run("show-actions")
	h.key(tea.KeyEnter, 0)
	h.want("fixed", "😀x.«name\n")
}
