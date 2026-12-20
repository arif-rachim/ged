//go:build !windows

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Repairs that need no language server: ged finds the problem itself.
func TestSuggestionWithoutServer(t *testing.T) {
	s := one(t, "a.xml", "<a>\n  <item>x</itme>\n  <b>\n</a>\n")
	s.WaitCursor(1, 1)
	s.Press("alt+.")
	s.WaitCursor(2, 12)
	s.WaitFor("Alt+Enter: Change to </item>")
	x, y := s.Locate("Alt+Enter: Change")
	s.Click(x+3, y)
	s.WaitMatch(`(?m)│ +Change to </item>.*│`)
	s.Press("enter")
	s.WaitFor("<item>x</item>")
	s.Press("alt+.")
	s.WaitCursor(3, 4)
	s.WaitFor("Alt+Enter: Add </b>")
	s.Press("alt+enter")
	s.WaitMatch(`(?m)│ +Add </b>.*│`)
	s.Press("enter")
	s.Save("a.xml", "<a>\n  <item>x</item>\n  <b>\n  </b>\n</a>\n")
	s.Press("alt+.")
	s.WaitFor("No problems in this file")
	s.Press("ctrl+z")
	s.WaitFor("Alt+Enter: Add </b>")
}

func TestSuggestionMakefile(t *testing.T) {
	s := one(t, "Makefile", "all:\n    echo hi\n")
	s.Press("alt+.")
	s.WaitFor("Alt+Enter: Use a tab")
	s.Press("alt+enter", "enter")
	s.Save("Makefile", "all:\n\techo hi\n")
}

func TestSuggestionHintOff(t *testing.T) {
	s := one(t, "a.xml", "<a></b>\n", "fix_hints = false")
	s.Press("alt+.")
	time.Sleep(600 * time.Millisecond)
	if strings.Contains(s.Screen(), "Alt+Enter:") {
		t.Fatal("switched off")
	}
	s.Press("alt+enter")
	s.WaitFor("Change to </a>")
}

func TestSuggestionGopls(t *testing.T) {
	s := startGopls(t, "main.go:4:3")
	s.Press("end", "enter")
	s.Type("helo()")
	s.WaitFor("Alt+Enter: Change to 'hello'")
	s.Press("alt+enter")
	s.WaitMatch(`(?m)│ +Change to 'hello'.*│`)
	s.Press("enter")
	s.Save("main.go", "package main\n\nfunc main() {\n\thello()\n\thello()\n\thello()\n}\n")
}

// serverPath is a PATH with the server bin, or skips the test. Servers that
// ged installed for the user count too.
func serverPath(t *testing.T, bin string) string {
	t.Helper()
	if testing.Short() {
		t.Skip("language server test (-short)")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	p, err := exec.LookPath(bin)
	if err != nil {
		data := os.Getenv("XDG_DATA_HOME")
		if data == "" {
			home, _ := os.UserHomeDir()
			data = filepath.Join(home, ".local", "share")
		}
		found, _ := filepath.Glob(filepath.Join(data, "ged", "servers", "*", "node_modules", ".bin", bin))
		if len(found) == 0 {
			t.Skip(bin + " not installed")
		}
		p = found[0]
	}
	return filepath.Dir(p) + ":" + filepath.Dir(node) + ":/usr/bin:/bin"
}

// One common mistake per language: the suggestion shows up behind the line
// and Alt+Enter, Enter repairs it.
func TestSuggestionsRealServers(t *testing.T) {
	old := waitTimeout
	waitTimeout = 45 * time.Second
	t.Cleanup(func() { waitTimeout = old })
	tsconfig := `{"compilerOptions":{"strict":true,"noUnusedLocals":true,"module":"esnext","moduleResolution":"bundler"},"include":["*"]}`
	for _, c := range []struct {
		name, bin, at, text, hint, want string
	}{
		{"ts", "tsgo", "a.ts:2", "export const user = { name: 'a' }\nuser.nme\n", "Change to 'name'", "export const user = { name: 'a' }\nuser.name\n"},
		{"ts unused", "tsgo", "b.ts:1", "const unused = 1\nexport {}\n", "Remove unused 'unused'", "export {}\n"},
		{"js", "tsgo", "a.js:2", "console.log('a'\nlet b = 1\n", "Add missing ')'", "console.log('a')\nlet b = 1\n"},
		{"python", "basedpyright-langserver", "a.py:2", "customer = 1\nprint(custmer)\n", "Change to 'customer'", "customer = 1\nprint(customer)\n"},
		{"json", "vscode-json-language-server", "a.json:3", "{\n  \"a\": 1\n  \"b\": 2\n}\n", "Add missing ','", "{\n  \"a\": 1,\n  \"b\": 2\n}\n"},
		{"css", "vscode-css-language-server", "a.css:2", "a {\n  colr: red;\n}\n", "Rename to 'color'", "a {\n  color: red;\n}\n"},
		{"scss", "vscode-css-language-server", "a.scss:2", "a {\n  b { colr: red; }\n}\n", "Rename to 'color'", "a {\n  b { color: red; }\n}\n"},
		{"yaml", "yaml-language-server", "a.yaml:2", "c: [1, 2\na: 3\n", "Add missing ']'", "c: [1, 2]\na: 3\n"},
		{"ts property", "tsgo", "c.ts:3:22", "class A { x = 1 }\nconst a = new A()\nexport const b = a.y\n", "Declare property 'y' in A", "class A { y: any; x = 1 }\nconst a = new A()\nexport const b = a.y\n"},
		{"python attribute", "basedpyright-langserver", "b.py:5:22", "class A:\n    def __init__(self):\n        self.x = 1\n    def f(self):\n        return self.y\n", "Add attribute 'y' to class A",
			"class A:\n    def __init__(self):\n        self.x = 1\n        self.y = None\n    def f(self):\n        return self.y\n"},
		{"python import", "basedpyright-langserver", "c.py:1:8", "print(format_money(1))\n", "from helpers import format_money", "from helpers import format_money\n\n\nprint(format_money(1))\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := serverPath(t, c.bin)
			file, _, _ := strings.Cut(c.at, ":")
			s := Start(t, Options{Files: map[string]string{file: c.text, "tsconfig.json": tsconfig, "helpers.py": "def format_money(n):\n    return str(n)\n"}, Args: []string{c.at}, Env: []string{"PATH=" + path}})
			s.waitActive(file)
			s.WaitFor("Alt+Enter: " + c.hint)
			s.Press("alt+enter")
			s.WaitMatch(`(?m)│ +` + strings.NewReplacer("(", `\(`, ")", `\)`, "[", `\[`, "]", `\]`).Replace(c.hint) + `.*│`)
			s.Press("enter")
			s.Save(file, c.want)
		})
	}
}

// Autocomplete of something in another file also writes its import.
func TestAutoImportRealServer(t *testing.T) {
	path := serverPath(t, "tsgo")
	old := waitTimeout
	waitTimeout = 45 * time.Second
	t.Cleanup(func() { waitTimeout = old })
	s := Start(t, Options{Files: map[string]string{
		"tsconfig.json": `{"compilerOptions":{"module":"esnext","moduleResolution":"bundler"},"include":["*"]}`,
		"util.ts":       "export function formatMoney(n: number) { return n }\n",
		"main.ts":       "const a = 1\n",
	}, Args: []string{"main.ts:2"}, Env: []string{"PATH=" + path}})
	s.waitActive("main.ts")
	s.WaitFor("LSP: ")
	s.WaitGone("(starting…)")
	s.Type("formatMon")
	for range 20 { // the server may still be reading the project
		s.Press("esc", "ctrl+space")
		time.Sleep(time.Second)
		if strings.Contains(s.Screen(), "formatMoney") {
			break
		}
	}
	s.WaitMatch(`formatMoney.*util`)
	s.Press("tab")
	s.WaitFor(`import { formatMoney } from "./util"`)
}

// An import Python cannot find offers to install its package, once.
func TestSuggestionPythonPackage(t *testing.T) {
	path := serverPath(t, "basedpyright-langserver")
	old := waitTimeout
	waitTimeout = 45 * time.Second
	t.Cleanup(func() { waitTimeout = old })
	s := Start(t, Options{Files: map[string]string{"a.py": "import skimage\nskimage.x\n"}, Args: []string{"a.py:1:8"}, Env: []string{"PATH=" + path}})
	s.waitActive("a.py")
	s.WaitFor("Alt+Enter: Install package scikit-image")
	s.Press("alt+enter")
	s.WaitMatch(`(?m)│ +Install package scikit-image.*│`)
	if n := len(regexp.MustCompile(`│ +Install package`).FindAllString(s.Screen(), -1)); n != 1 {
		t.Fatalf("offered twice:\n%s", s.Screen())
	}
}

// Next to tsgo, TypeScript's own server offers its refactorings.
func TestTypeScriptRefactorsNextToTsgo(t *testing.T) {
	path := serverPath(t, "tsgo")
	tsls, err := exec.LookPath("typescript-language-server")
	if err != nil {
		t.Skip("no typescript-language-server")
	}
	path = filepath.Dir(tsls) + string(os.PathListSeparator) + path
	old := waitTimeout
	waitTimeout = 45 * time.Second
	t.Cleanup(func() { waitTimeout = old })
	s := Start(t, Options{Files: map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true},"include":["*"]}`,
		"a.ts":          "export function add(a: number, b: number) { return a + b }\n",
	}, Args: []string{"a.ts:1:17"}, Env: []string{"PATH=" + path}})
	s.waitActive("a.ts")
	s.WaitFor("tsgo+typescript-language-server")
	for range 20 { // tsserver may still be reading the project
		s.Press("esc", "alt+enter")
		time.Sleep(time.Second)
		if strings.Contains(s.Screen(), "Infer function return type") {
			break
		}
	}
	s.WaitMatch(`(?m)│ +Infer function return type.*│`)
	s.WaitFor("Move to a new file")
}
