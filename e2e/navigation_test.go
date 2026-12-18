//go:build !windows

package e2e

import (
	"regexp"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

// tabBar returns the row below the menu bar, where the tabs are drawn.
// tabBar is the tab bar: the second row, right of the project tree, as
// the names of the tabs without their icons and close buttons.
func (s *Session) tabBar() string {
	bar := s.Lines()[1]
	if strings.HasPrefix(strings.TrimSpace(bar), "Project") {
		if i := strings.Index(bar, "│"); i >= 0 {
			bar = bar[i+len("│"):]
		}
	}
	var out []string
	for _, f := range strings.Fields(bar) {
		if !tabIcons[f] {
			out = append(out, f)
		}
	}
	return strings.Join(out, " ")
}

// tabIcons are the file icons and the close button of tabs.
var tabIcons = map[string]bool{"TS": true, "JS": true, "{}": true, "M↓": true, "<>": true, "#": true, "Go": true,
	"Py": true, ">_": true, "≡": true, "$": true, "▣": true, "×": true}

// tabCount matches the "active/total" counter at the right of the tab bar.
var tabCount = regexp.MustCompile(`\s+\d+/\d+$`)

// waitTabs waits until the tab bar shows exactly these tabs, in order.
func (s *Session) waitTabs(want ...string) {
	s.t.Helper()
	s.waitScreen("tabs "+strings.Join(want, ", "), func(string) bool {
		bar := tabCount.ReplaceAllString(s.tabBar(), "")
		return strings.Join(strings.Fields(strings.ReplaceAll(bar, "●", "")), " ") == strings.Join(want, " ")
	})
}

func (s *Session) waitActive(name string) {
	s.t.Helper()
	s.waitScreen("active file "+name, func(string) bool {
		// "project › src › name"
		bar := strings.TrimSpace(s.StatusBar())
		_, path, _ := strings.Cut(bar, " › ")
		return strings.HasPrefix(path, strings.ReplaceAll(name, "/", " › "))
	})
}

func TestProjectTreeOpensFile(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	s.Press("alt+1")
	s.WaitFor("Project  ")
	s.WaitFor("▸ docs")
	s.WaitFor("▸ web")
	// Rows: docs, web, main.go, util.go; the open file is selected.
	s.Press("up")    // web
	s.Press("right") // expand
	s.WaitFor("▾ web")
	s.WaitFor("app.ts")
	s.Press("down", "enter")
	s.WaitFor("export function greet")
	s.waitActive("web/app.ts")
	s.waitTabs("main.go", "app.ts")

	// Alt+1 again hides the panel.
	s.Press("alt+1")
	s.Press("alt+1")
	s.WaitGone("Project  ")
}

func TestProjectTreeRevealsActiveFile(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"web/app.ts"}})
	s.WaitFor("export function greet")
	s.Press("alt+f1")
	s.WaitFor("▾ web")
	s.WaitFor("app.ts")
}

func TestTabs(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go", "util.go", "docs/a.md"}})
	s.waitTabs("main.go", "util.go", "a.md")
	s.waitActive("docs/a.md") // the last file named is active

	s.Press("ctrl+pgdown") // wraps
	s.waitActive("main.go")
	s.Press("ctrl+pgdown")
	s.waitActive("util.go")
	s.Press("ctrl+pgup")
	s.waitActive("main.go")
	s.Press("ctrl+pgup")
	s.waitActive("docs/a.md")

	// Move the active tab to the front.
	s.Press("alt+shift+left", "alt+shift+left")
	s.waitTabs("a.md", "main.go", "util.go")

	// Ctrl+E lists open tabs; pick one by name.
	s.Press("ctrl+e")
	s.WaitFor("Recent files")
	s.Type("util")
	s.WaitFirstResult("util", "util.go")
	s.Press("enter")
	s.waitActive("util.go")

	// Ctrl+W closes the active tab.
	s.Press("ctrl+w")
	s.waitTabs("a.md", "main.go")
}

func TestCloseTabAsksToSave(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"util.go", "main.go"}})
	s.waitTabs("util.go", "main.go")
	s.waitActive("main.go")
	s.Type("// x\n")
	s.WaitFor("// x")
	s.Press("ctrl+w")
	s.WaitFor("Save main.go before closing?")
	s.Type("y")
	s.waitTabs("util.go")
	s.WaitFile("main.go", "// x\n"+project["main.go"])
}

func TestAutosaveOnTabSwitch(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"util.go", "main.go"}})
	s.waitTabs("util.go", "main.go")
	s.waitActive("main.go")
	s.Type("// x\n")
	s.WaitFor("// x")
	s.Press("ctrl+pgdown")
	s.waitActive("util.go")
	s.WaitFile("main.go", "// x\n"+project["main.go"])
}

func TestShortcutHelp(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	s.Press("f1")
	s.WaitFor("Keyboard shortcuts")
	s.WaitFor("File and tabs")
	s.Type("rename")
	s.WaitFor("Rename symbol")
	s.WaitGone("File and tabs")
	s.Press("esc")
	s.WaitGone("Keyboard shortcuts")

	s.Press("alt+k") // fallback key
	s.WaitFor("Keyboard shortcuts")
}

func TestMouseClickMovesCursorAndSwitchesTab(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"util.go", "main.go"}})
	s.WaitFor("func main()")
	x, y := s.Locate("hello()")
	s.Click(x+2, y) // on the "l" of hello
	s.WaitCursor(4, 4)

	x, y = s.Locate("util.go") // its tab
	s.Click(x+1, y)
	s.waitActive("util.go")
	s.WaitFor("type Widget")
}

func TestMenuBarAndTreeAtStart(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("Project  ")
	s.Click(1, 0) // File
	s.WaitFor("Close other tabs")
	x, y := s.Locate("Quit")
	s.Click(x, y)
	if err := s.WaitExit(); err != nil {
		t.Fatal(err)
	}
}

func TestNewFileFromMenu(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"web/app.ts"}})
	s.WaitFor("export function greet")
	s.Click(1, 0) // File
	s.WaitFor("New file")
	x, y := s.Locate("New file")
	s.Click(x, y)
	s.Type("xml")
	s.WaitFirstResult("xml", "XML")
	s.Press("enter")
	s.WaitFor("New XML file in web/")
	s.Type("data\n")
	s.waitActive("web/data.xml")
	s.Type("<a>")
	s.Press("ctrl+s")
	s.waitScreen("saved file", func(string) bool { return strings.HasPrefix(s.ReadFile("web/data.xml"), "<a>") })
}

func TestRightClickOnFolder(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("▸ web")
	x, y := s.Locate("▸ web")
	s.emu.SendMouse(uv.MouseClickEvent{X: x + 2, Y: y, Button: uv.MouseRight})
	s.WaitFor("New file in this folder")
	x, y = s.Locate("Expand")
	s.Click(x, y)
	s.WaitFor("app.ts")
}

func TestIgnoredEnvFile(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{
		".git/HEAD": "", ".gitignore": ".env\n", ".env": "# db\nDB_URL=secret\n", "main.go": "package main\n",
	}, Args: []string{"main.go"}})
	s.WaitFor("package main")
	x, y := s.Locate(" .env")
	s.Click(x+1, y)
	s.Click(x+1, y) // double click opens
	s.WaitFor("DB_URL=secret")
	s.waitActive(".env")
	if !strings.Contains(s.StatusBar(), "Env") {
		t.Fatalf("status bar %q", s.StatusBar())
	}
	s.Press("ctrl+p")
	s.Type(".env")
	s.WaitFirstResult(".env", ".env")
}
