//go:build !windows

package e2e

import (
	"strings"
	"testing"
)

var project = map[string]string{
	"main.go":    "package main\n\nfunc main() {\n\thello()\n\thello()\n}\n",
	"util.go":    "package main\n\nfunc hello() {}\n\ntype Widget struct{}\n",
	"docs/a.md":  "# Title\n\nhello world\n",
	"web/app.ts": "export function greet(name: string) {\n  return `hello ${name}`\n}\n",
}

func TestFindInFile(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	s.Press("ctrl+f")
	s.WaitFor("Enter=next")
	s.Type("hello")
	s.WaitFor("1/2")
	s.WaitCursor(4, 7) // match selected, cursor at its end
	s.Press("enter")
	s.WaitFor("2/2")
	s.WaitCursor(5, 7)
	s.Press("f3") // wraps around
	s.WaitFor("1/2")
	s.Press("esc")
	s.WaitGone("Enter=next")
	s.Press("ctrl+f")
	s.Type("nothing-like-this")
	s.WaitFor("no matches")
}

func TestReplaceInFile(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")

	// Replace one match, then the rest with Alt+A.
	s.Press("ctrl+r")
	s.WaitFor("Enter=replace with")
	s.Type("hello")
	s.Press("enter")
	s.WaitFor(`Replace "hello" with`)
	s.Type("bye")
	s.Press("enter")
	s.WaitFor("bye()")
	s.Press("esc")
	s.Press("ctrl+s")
	s.WaitFile("main.go", "package main\n\nfunc main() {\n\tbye()\n\thello()\n}\n")

	s.Press("ctrl+home", "ctrl+r")
	s.WaitFor("Enter=replace with")
	s.Press("enter")
	s.WaitFor(`Replace "hello" with`)
	s.Press("alt+a")
	s.WaitGone("hello()")
	s.Press("ctrl+s")
	s.WaitFile("main.go", "package main\n\nfunc main() {\n\tbye()\n\tbye()\n}\n")
}

func TestGotoLine(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	s.Press("ctrl+g")
	s.WaitFor("Go to line")
	s.Type("5:3")
	s.Press("enter")
	s.WaitCursor(5, 3)
}

func TestFindInFilesOpensResult(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	s.Press("alt+f")
	s.WaitFor("Find in files")
	s.Type("hello world") // results come while typing
	s.WaitFor("1 match in 1 file")
	s.Press("enter")
	s.WaitFor("# Title")
	s.WaitCursor(3, 12)
}

func TestReplaceInFilesAndUndo(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	s.Press("alt+r")
	s.WaitFor("Replace in files")
	s.Type("hello")
	s.Press("enter")
	s.WaitFor(`Replace "hello" in files with`)
	s.Type("hi")
	s.Press("enter")
	s.WaitFor("Replace preview: hello → hi")
	s.WaitFor("5 replacements in 4 files")
	s.Press("alt+enter")
	s.WaitFor("Replaced in 4 files")
	s.WaitFile("util.go", "package main\n\nfunc hi() {}\n\ntype Widget struct{}\n")
	s.WaitFile("docs/a.md", "# Title\n\nhi world\n")
	s.WaitFor("4     hi()") // the open buffer follows the change

	// Undo through the command palette (Ctrl+Shift+U needs the kitty protocol).
	s.Press("alt+a")
	s.WaitFor("Search Everywhere")
	s.Type("undo last replace")
	s.WaitFirstResult("undo last replace", "Undo last replace in files")
	s.Press("enter")
	s.WaitFile("util.go", project["util.go"])
	s.WaitFile("docs/a.md", project["docs/a.md"])
	s.WaitFile("main.go", project["main.go"])
}

func TestSearchEverywhereJumpsToSymbol(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	s.Press("ctrl+t")
	s.WaitFor("Search Everywhere")
	s.Type("Widg")
	s.WaitFirstResult("Widg", "Widget  util.go:5")
	s.Press("enter")
	s.WaitGone("Search Everywhere")
	s.WaitFor("type Widget struct{}")
	s.WaitCursor(5, 12) // "Widget" selected
	if !strings.Contains(s.StatusBar(), "util.go") {
		t.Errorf("status bar should show util.go:\n%s", s.StatusBar())
	}
}

func TestGotoFile(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	s.Press("alt+n")
	s.WaitTab("Files")
	s.Type("app.ts")
	s.WaitFirstResult("app.ts", "web/app.ts")
	s.Press("enter")
	s.WaitFor("export function greet")
	s.WaitFor("TypeScript")
}

func TestFileStructure(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"util.go"}})
	s.WaitFor("type Widget")
	s.Press("alt+o")
	s.WaitFor("Widget")
	s.Type("hello")
	s.WaitFirstResult("hello", "hello")
	s.Press("enter")
	s.WaitCursor(3, 11) // "hello" selected
}

func TestCommandPaletteRunsAction(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	s.Press("alt+a")
	s.WaitTab("Actions")
	s.Type("go to line")
	s.WaitFirstResult("go to line", "Go to line[:column]")
	s.Press("enter")
	s.WaitGone("Search Everywhere")
	s.WaitFor("Go to line[:column]")
}

func TestFindInFilesOptions(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{
		"a.txt": "Word word1 wORD\n", "b.md": "word x1 x22\n", "main.txt": "start\n",
	}, Args: []string{"main.txt"}})
	s.WaitFor("start")
	s.Press("alt+f")
	s.Type("word")
	s.WaitFor("a.txt")
	s.WaitFor("b.md")
	s.Press("alt+w") // whole word
	s.WaitFor("[W]")
	s.Press("alt+c") // and the same letters: only b.md is left
	s.WaitGone("1:1  Word")
	s.Press("alt+c", "alt+w", "alt+x")
	for range 4 {
		s.Press("backspace")
	}
	s.Type(`x\d\d`)
	s.WaitMatch(`x1 x22`)
	s.Press("enter")
	s.waitActive("b.md")
	s.WaitCursor(1, 12)
}

// A click on a result opens it, a click outside closes the popup.
func TestPickerByMouse(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	s.Press("ctrl+p")
	s.Type("util")
	s.WaitFirstResult("util", "util.go")
	_, y := s.Locate("› util")
	s.Click(30, y+2) // below the input and the line under it
	s.waitActive("util.go")
	s.Press("ctrl+p")
	s.WaitTab("Files")
	s.Click(1, 20)
	s.WaitGone("Search Everywhere")
}
