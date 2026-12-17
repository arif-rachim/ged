//go:build !windows

package e2e

import (
	"regexp"
	"strings"
	"testing"
)

// tabBar returns the first screen row, where the tabs are drawn.
func (s *Session) tabBar() string { return s.Lines()[0] }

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
		return strings.HasPrefix(strings.TrimSpace(s.StatusBar()), name)
	})
}

func TestProjectTreeOpensFile(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("func main()")
	s.Press("alt+1")
	s.WaitFor("Project:")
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
	s.WaitGone("Project:")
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

	s.Press("alt+right") // wraps
	s.waitActive("main.go")
	s.Press("alt+right")
	s.waitActive("util.go")
	s.Press("alt+left")
	s.waitActive("main.go")
	s.Press("alt+left")
	s.waitActive("docs/a.md")

	// Move the active tab to the front.
	s.Press("alt+shift+left", "alt+shift+left")
	s.waitTabs("a.md", "main.go", "util.go")

	// Ctrl+E lists open tabs; pick one by name.
	s.Press("ctrl+e")
	s.WaitFor("Open tabs")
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
	s.Press("alt+right")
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
