//go:build !windows

package e2e

import (
	"os"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

const mainGo = "package main\n\nfunc main() {\n\thello()\n}\n"

func TestStartupShowsFileAndStatus(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"main.go": mainGo}, Args: []string{"main.go"}})
	s.WaitFor("func main() {")
	s.WaitCursor(1, 1)
	if !strings.Contains(s.StatusBar(), "Go") {
		t.Errorf("status bar should name the language:\n%s", s.StatusBar())
	}
	// No language server on PATH: ged must still start and say so.
	s.WaitFor("not installed")
}

func TestVersionFlag(t *testing.T) {
	if coverDir != "" {
		t.Setenv("GOCOVERDIR", coverDir)
	}
	out, err := execOutput(gedBin, "-version")
	if err != nil || !strings.HasPrefix(out, "ged ") {
		t.Fatalf("ged -version = %q, %v", out, err)
	}
}

func TestOpenAtLineAndColumn(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"main.go": mainGo}, Args: []string{"main.go:4:3"}})
	s.WaitFor("hello()")
	s.WaitCursor(4, 3)
}

func TestTypeAndSave(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"main.go": mainGo}, Args: []string{"main.go"}})
	s.WaitFor("func main() {")
	s.Press("ctrl+end")
	s.Type("// end")
	s.WaitFor("// end")
	s.WaitFor("[+]") // dirty marker in the status bar
	s.Press("ctrl+s")
	s.WaitFor("saved")
	s.WaitGone("[+]")
	s.WaitFile("main.go", mainGo+"// end")
}

func TestEditingKeys(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.txt": "one\ntwo\n"}, Args: []string{"a.txt"}})
	s.WaitFor("one")
	s.Press("ctrl+d") // duplicate line
	s.Press("end", "backspace", "backspace", "backspace")
	s.Type("ONE")
	s.Press("down", "home", "shift+end", "delete") // delete selection "two"
	s.Type("2")
	s.Press("enter")
	s.Type("three")
	s.Press("ctrl+s")
	s.WaitFile("a.txt", "one\nONE\n2\nthree\n")
}

func TestUndoRedo(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.txt": "alpha\n"}, Args: []string{"a.txt"}})
	s.WaitFor("alpha")
	s.Press("end")
	s.Type(" beta")
	s.WaitFor("alpha beta")
	s.Press("ctrl+z")
	s.WaitGone("beta")
	s.Press("ctrl+z")
	s.WaitFor("Nothing to undo")
	s.Press("ctrl+y")
	s.WaitFor("alpha beta")
	s.Press("ctrl+s")
	s.WaitFile("a.txt", "alpha beta\n")
}

func TestToggleComment(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"main.go": mainGo}, Args: []string{"main.go:4:1"}})
	s.WaitFor("hello()")
	s.WaitCursor(4, 1)
	s.Press("ctrl+/")
	s.WaitFor("// hello()")
	s.Press("ctrl+s")
	s.WaitFile("main.go", strings.Replace(mainGo, "\thello()", "\t// hello()", 1))
}

func TestQuitAsksAboutUnsavedChanges(t *testing.T) {
	t.Run("save and quit", func(t *testing.T) {
		s := Start(t, Options{Files: map[string]string{"a.txt": "a\n"}, Args: []string{"a.txt"}})
		s.WaitFor("a")
		s.Type("x")
		s.WaitFor("xa")
		s.Press("ctrl+q")
		s.WaitFor("1 unsaved file")
		s.Type("s")
		if err := s.WaitExit(); err != nil {
			t.Fatalf("exit: %v", err)
		}
		if got := s.ReadFile("a.txt"); got != "xa\n" {
			t.Fatalf("a.txt = %q", got)
		}
	})
	t.Run("discard and quit", func(t *testing.T) {
		s := Start(t, Options{Files: map[string]string{"a.txt": "a\n"}, Args: []string{"a.txt"}})
		s.WaitFor("a")
		s.Type("x")
		s.WaitFor("xa")
		s.Press("ctrl+q")
		s.WaitFor("1 unsaved file")
		s.Type("d")
		if err := s.WaitExit(); err != nil {
			t.Fatalf("exit: %v", err)
		}
		if got := s.ReadFile("a.txt"); got != "a\n" {
			t.Fatalf("a.txt = %q", got)
		}
	})
	t.Run("cancel", func(t *testing.T) {
		s := Start(t, Options{Files: map[string]string{"a.txt": "a\n"}, Args: []string{"a.txt"}})
		s.WaitFor("a")
		s.Type("x")
		s.WaitFor("xa")
		s.Press("ctrl+q")
		s.WaitFor("1 unsaved file")
		s.Type("c")
		s.WaitGone("unsaved file")
		if s.Exited() {
			t.Fatal("ged quit after Cancel")
		}
	})
}

func TestQuitWithoutChanges(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.txt": "a\n"}, Args: []string{"a.txt"}})
	s.WaitFor("a.txt")
	s.Press("ctrl+q")
	if err := s.WaitExit(); err != nil {
		t.Fatalf("exit: %v", err)
	}
}

func TestReloadsFileChangedOnDisk(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.txt": "old text\n"}, Args: []string{"a.txt"}})
	s.WaitFor("old text")
	if err := os.WriteFile(s.Path("a.txt"), []byte("new text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.WaitFor("new text")
	s.WaitFor("Reloaded")
}

func TestHotExitRestoresUnsavedChanges(t *testing.T) {
	cfg := "hot_exit = true\n"
	s := Start(t, Options{Files: map[string]string{"a.txt": "saved\n"}, Args: []string{"a.txt"}, Config: cfg})
	s.WaitFor("saved")
	s.Press("end")
	s.Type(" draft")
	s.WaitFor("saved draft")
	s.Press("ctrl+q") // no question with hot exit
	if err := s.WaitExit(); err != nil {
		t.Fatalf("exit: %v", err)
	}
	if got := s.ReadFile("a.txt"); got != "saved\n" {
		t.Fatalf("hot exit must not write the file, got %q", got)
	}

	s2 := Start(t, Options{Root: s.Root, Home: s.Home, Args: []string{"a.txt"}, Config: cfg})
	s2.WaitFor("saved draft")
	s2.WaitFor("Restored unsaved changes")
	s2.WaitFor("[+]")
}

func TestCrashBackupIsOffered(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.txt": "saved\n"}, Args: []string{"a.txt"}})
	s.WaitFor("saved")
	s.Press("end")
	s.Type(" lost?")
	s.WaitFor("saved lost?")
	s.waitBackup()
	s.Kill()

	s2 := Start(t, Options{Root: s.Root, Home: s.Home, Args: []string{"a.txt"}})
	s2.WaitFor("Unsaved changes from a previous session found")
	s2.Type("r")
	s2.WaitFor("saved lost?")
	s2.Press("ctrl+s")
	s2.WaitFile("a.txt", "saved lost?\n")
}

func TestColumnSelection(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.txt": "aa 11 x\nbb 22 y\ncc 33 z\n"}, Args: []string{"a.txt"}})
	s.WaitFor("aa 11 x")
	x, y := s.Locate("11 x")
	ctrl := uv.KeyMod(uv.ModCtrl)
	s.emu.SendMouse(uv.MouseClickEvent{X: x, Y: y, Button: uv.MouseLeft, Mod: ctrl})
	s.emu.SendMouse(uv.MouseMotionEvent{X: x + 2, Y: y + 2, Button: uv.MouseLeft, Mod: ctrl})
	s.emu.SendMouse(uv.MouseReleaseEvent{X: x + 2, Y: y + 2, Button: uv.MouseLeft, Mod: ctrl})
	s.WaitFor("3 lines × 2 columns")
	s.Type("ok")
	s.Press("ctrl+s")
	s.WaitFile("a.txt", "aa ok x\nbb ok y\ncc ok z\n")
}

func TestAutocompleteWithoutServer(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.ts": "const customerName = 1\nconst customerAge = 2\n"}, Args: []string{"a.ts:3"}, W: 80})
	s.WaitCursor(3, 1)
	s.Type("cus")
	s.WaitFor("│ customerAge")
	t.Log("\n" + s.Screen())
	s.Press("down")
	s.Press("enter")
	s.Type(" + cust")
	s.WaitFor("│ customerAge")
	s.Press("tab")
	s.Press("ctrl+s")
	s.WaitFile("a.ts", "const customerName = 1\nconst customerAge = 2\ncustomerName + customerName")
}

func TestSeveralCursorsAndTemplates(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.ts": "foo(foo);\nlast\n"}, Args: []string{"a.ts"}})
	s.WaitCursor(1, 1)
	s.Press("alt+j")
	s.Press("alt+j")
	s.WaitFor("2 cursors")
	s.Type("ab")
	s.WaitFor("ab(ab);")
	s.Press("esc")
	s.Press("ctrl+g")
	s.Type("2\n")
	s.WaitCursor(2, 1)
	s.Send("\x1b[1;4A") // Alt+Shift+Up
	s.WaitCursor(1, 1)
	s.Press("end")
	s.Press("enter")
	s.Type("log")
	s.Press("tab")
	s.WaitFor("console.log()")
	s.Type("1")
	s.Press("ctrl+s")
	s.WaitFile("a.ts", "last\nconsole.log(1);\nab(ab);\n")
}
