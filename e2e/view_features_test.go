//go:build !windows

package e2e

import (
	"fmt"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

var longGo = func() string {
	var b strings.Builder
	b.WriteString("package a\n\nfunc first() {\n\tif true {\n")
	for i := range 80 {
		fmt.Fprintf(&b, "\t\tline%d()\n", i)
	}
	b.WriteString("\t}\n}\n\nfunc second() {\n\tbody()\n}\n")
	return b.String()
}()

func TestFoldAllAndByClick(t *testing.T) {
	s := one(t, "a.go", longGo)
	s.WaitFor("line3()")
	s.Run("Fold all")
	s.WaitFor("func first() { ⋯")
	s.WaitFor("func second() { ⋯")
	s.Run("Unfold all")
	s.WaitFor("line3()")
	s.GotoLine("3:1") // the arrow shows on the line of the cursor
	x, y := s.Locate("▾  3")
	s.Click(x, y)
	s.WaitGone("line3()")
	s.WaitFor("body()")
	s.Click(x, y)
	s.WaitFor("line3()")
}

func TestStickyLines(t *testing.T) {
	s := one(t, "a.go", longGo)
	s.GotoLine("60:1")
	s.WaitFor("line55()")
	s.waitScreen("start of the blocks at the top", func(string) bool {
		l := s.Lines()
		return strings.Contains(l[2], "func first() {") && strings.Contains(l[3], "if true {")
	})
	off := one(t, "a.go", longGo, "sticky_lines = false")
	off.GotoLine("60:1")
	off.WaitFor("line55()")
	if strings.Contains(off.Screen(), "func first()") {
		t.Fatal("sticky lines are off")
	}
}

func TestSplitShowsTwoFiles(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go", "util.go"}, Config: "project_tree = false\n"})
	s.waitTabs("main.go", "util.go")
	s.RightClick(" main.go")
	s.Choose("Split editor")
	s.WaitFor("goes to the other side")
	s.Press("ctrl+pgdown")
	s.WaitFor("type Widget")
	s.WaitFor("func main()")
	s.waitActive("util.go")
	s.Type("// x\n")
	s.Press("alt+\\")
	s.waitActive("main.go")
	s.Type("// y\n")
	s.WaitFor("// x")
	s.WaitFor("// y")
	s.Run("Close split")
	s.WaitGone("// x")
	s.Run("Close split")
	s.WaitFor("The editor is not split")
}

// The menu bar, every menu: each opens inside a border and Esc closes it.
func TestAllMenusOpen(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	for _, m := range []struct{ title, entry string }{
		{"File", "New file"}, {"Edit", "Undo"}, {"View", "Project tree"}, {"Search", "Find in file"}, {"Go", "Go to class"},
		{"Code", "Reformat code"}, {"Run", "Run…"}, {"Git", "Commit"}, {"Help", "Keyboard shortcuts"},
	} {
		x, _ := s.Locate(" " + m.title + " ")
		s.Click(x+1, 0)
		s.WaitMatch(`(?m)│ +` + m.entry + `.*│`)
		s.WaitFor("╭")
		s.WaitFor("╰")
		s.Press("esc")
		s.WaitGone("╭")
	}
	// Keys: F10, move to the next menu, run an entry.
	s.Press("f10")
	s.WaitFor("New file")
	s.Press("left") // around to Help
	s.WaitMatch(`(?m)│ +Find action`)
	s.Press("enter")
	s.WaitFor("File and tabs")
}

func TestSettings(t *testing.T) {
	s := one(t, "a.txt", "one\ntwo\n", "menu_bar = false", "project_tree = false", "[keys]", `"alt+g" = "goto-line"`, `"ctrl+d" = ""`)
	if strings.Contains(s.Screen(), "Project  ") || strings.Contains(s.Lines()[0], "File  Edit") {
		t.Fatalf("switched off:\n%s", s.Screen())
	}
	s.Press("ctrl+d") // unbound
	s.Press("alt+g")
	s.WaitFor("Go to line[:column]")
	s.Type("2\n")
	s.WaitCursor(2, 1)
	s.Press("f10")
	s.WaitFor("New file")
	s.Press("esc")
	s.Type("x")
	s.Save("a.txt", "one\nxtwo\n")
}

func TestMouseOff(t *testing.T) {
	s := one(t, "a.txt", "one\ntwo\n", "mouse = false")
	s.WaitCursor(1, 1)
	x, y := s.Locate("two")
	s.Click(x+1, y)
	s.Press("right")
	s.WaitCursor(1, 2)
}

func TestTreeTargetButton(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go", "web/app.ts"}})
	s.WaitFor("export function greet")
	s.waitActive("web/app.ts")
	x, y := s.Locate("▾ web") // close the folder
	s.Click(x, y)
	s.WaitFor("▸ web")
	x, y = s.Locate("◉")
	s.Click(x, y)
	s.WaitFor("▾ web")
	s.WaitFor("TS app.ts")
}

func TestBackAndForward(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.txt": strings.Repeat("a line\n", 100), "b.txt": "b\n"}, Args: []string{"a.txt"}})
	s.WaitCursor(1, 1)
	s.GotoLine("80:3")
	s.Press("ctrl+p")
	s.Type("b.txt")
	s.WaitFirstResult("b.txt", "b.txt")
	s.Press("enter")
	s.waitActive("b.txt")
	s.Press("alt+left")
	s.waitActive("a.txt")
	s.WaitCursor(80, 3)
	s.Press("alt+left")
	s.WaitCursor(1, 1)
	s.Press("alt+right", "alt+right")
	s.waitActive("b.txt")
}

func TestEditorContextMenu(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.ts": "const total = 1\nprint(total)\n"}, Args: []string{"a.ts"}})
	s.WaitFor("print(total)")
	s.RightClick("total)")
	s.WaitFor("│  Go to definition")
	s.Choose("Find usages")
	s.WaitFor("Usages of total (text match)")
	s.WaitFor("1 usage")
	s.Press("esc")
	// With a selection: what can be done with it.
	x, y := s.Locate("print(")
	s.Click(x+1, y)
	s.Click(x+1, y)
	s.RightClick("print(")
	s.WaitFor("│  Find selection in files")
	s.Choose("Cut ")
	s.WaitMatch(`2 \(total\)`)
	s.RightClick("(total)")
	s.Choose("Paste")
	s.WaitMatch(`2 \(?print`)
	// A click beside the menu closes it.
	s.RightClick("const")
	s.WaitFor("│  Copy line")
	s.Click(100, 30)
	s.WaitGone("│  Copy line")
}

func TestResultsPanelContextMenu(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	s.Press("alt+f")
	s.Type("hello")
	s.WaitFor("util.go")
	s.Press("alt+enter")
	s.WaitMatch(`3:6\s+func hello`)
	s.RightClick("func hello")
	s.WaitFor("│  Close panel")
	s.Choose("Open")
	s.waitActive("util.go")
	s.Press("f3")
	s.waitScreen("a result", func(string) bool { return !strings.Contains(s.Screen(), "│  Close panel") })
}

// Every popup works in a small window and after resizing.
func TestSmallWindowAndResize(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}, W: 50, H: 12})
	s.waitScreen("the file", func(scr string) bool { return strings.Contains(scr, "package") })
	for _, k := range []string{"f1", "alt+a", "ctrl+t", "ctrl+f", "ctrl+r", "alt+f", "alt+r", "ctrl+g", "f10", "alt+o", "ctrl+e"} {
		s.Press(k)
		s.WaitFor("╭")
		s.Press("esc")
		s.WaitGone("╭")
	}
	s.Resize(100, 30)
	s.WaitFor("func main()")
	s.Press("f1")
	s.Resize(20, 5)
	s.Resize(3, 2)
	s.Resize(120, 36)
	s.WaitFor("Keyboard shortcuts")
	s.Press("esc")
	s.WaitFor("func main()")
}

func TestClassPickerAndSymbolPrefix(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	s.Press("alt+c")
	s.WaitTab("Classes")
	s.Type("Widget")
	s.WaitFirstResult("Widget", "util.go:5")
	s.Press("enter")
	s.waitActive("util.go")
	s.Press("ctrl+t")
	s.Type("@hello") // in this file
	s.WaitFirstResult("@hello", "hello")
	s.Press("enter")
	s.WaitCursor(3, 11)
	s.Press("ctrl+t")
	s.Type(":5") // Enter at once takes this, not an earlier result
	s.Press("enter")
	s.WaitCursor(5, 1)
}

func TestMiddleClickClosesTab(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go", "util.go"}})
	s.waitTabs("main.go", "util.go")
	x, y := s.Locate(" main.go")
	s.emu.SendMouse(uv.MouseClickEvent{X: x + 1, Y: y, Button: uv.MouseMiddle})
	s.waitTabs("util.go")
}
