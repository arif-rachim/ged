//go:build !windows

package e2e

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestLocalHistory(t *testing.T) {
	s := one(t, "a.txt", "first\n")
	s.WaitFor("first")
	s.Run("Local history")
	s.WaitFor("No older versions of a.txt")
	s.Press("end")
	s.Type(" second")
	s.Save("a.txt", "first second\n")
	s.Run("Local history")
	s.WaitFor("Local history of a.txt")
	s.WaitFor("+1 -1")
	s.Press("enter")
	s.WaitFor("bring back this version")
	s.WaitFor("Changes to a.txt since")
	s.Press("alt+enter")
	s.WaitFor("Back to the version of")
	s.Save("a.txt", "first\n")
	s.Press("ctrl+z")
	s.Save("a.txt", "first second\n")
}

func TestBookmarksSurviveRestart(t *testing.T) {
	s := one(t, "a.txt", "one\ntwo\nthree\n")
	s.WaitCursor(1, 1)
	s.Press("shift+f11")
	s.WaitFor("No bookmarks")
	s.GotoLine("3:1")
	s.Press("f11")
	s.WaitFor("Bookmark set")
	s.WaitMatch(`3⚑|⚑.*three`)
	s.Press("ctrl+home", "enter") // it moves along with its line
	s.Press("ctrl+s", "ctrl+q")
	if err := s.WaitExit(); err != nil {
		t.Fatal(err)
	}
	s2 := Start(t, Options{Root: s.Root, Home: s.Home, Args: []string{"a.txt"}})
	s2.WaitCursor(1, 1)
	s2.Press("alt+K")
	s2.WaitFor("a.txt:4")
	s2.Press("enter")
	s2.WaitFor("⚑")
	s2.waitScreen("line 4", func(string) bool { return strings.Contains(s2.StatusBar(), " 4:") })
	s2.Press("alt+B")
	s2.WaitFor("Bookmark removed")
	s2.WaitGone("⚑")
}

func TestTodoList(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.go": "package a\n\n// TODO: first thing\n", "b/c.py": "# FIXME second\nTODOS = 1\n"}, Args: []string{"a.go"}})
	s.WaitFor("package a")
	s.Run("Show TODO and FIXME")
	s.WaitFor("first thing")
	s.WaitFor("FIXME second")
	s.WaitGone("TODOS = 1")
	s.Press("down", "down", "enter")
	s.waitActive("b/c.py")
}

func TestNewFolderAndFileByRightClick(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go"}})
	s.WaitFor("▸ web")
	s.RightClick("▸ web")
	s.Choose("New folder")
	s.WaitFor("New folder")
	s.Type("parts\n")
	s.waitScreen("folder on disk", func(string) bool { return exists(s, "web/parts") })
	s.WaitFor("parts")
	s.RightClick("main.go  ")
	s.Choose("Copy relative path")
	s.WaitFor("Copied main.go")
}

func TestMoveFileToOtherFolder(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"util.go"}})
	s.WaitFor("type Widget")
	s.Run("Rename or move file")
	s.WaitFor("Rename or move util.go")
	s.Press("home")
	s.Type("lib/\n")
	s.waitActive("lib/util.go")
	s.WaitFile("lib/util.go", project["util.go"])
	if exists(s, "util.go") {
		t.Fatal("the old file is still there")
	}
	// Edits go to the new place.
	s.Type("// x\n")
	s.Save("lib/util.go", "// x\n"+project["util.go"])
	s.Run("Undo rename or delete of a file")
	s.WaitFor("Undone")
	s.waitScreen("back", func(string) bool { return exists(s, "util.go") && !exists(s, "lib/util.go") })
}

func TestTabContextMenu(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go", "util.go", "docs/a.md"}})
	s.waitTabs("main.go", "util.go", "a.md")
	s.RightClick(" util.go")
	s.Choose("Close other tabs")
	s.waitTabs("util.go")
	s.waitActive("util.go")
}

func TestCloseOtherTabsKeepsUnsaved(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go", "util.go", "docs/a.md"}, Config: "[autosave]\noff = true\n"})
	s.waitTabs("main.go", "util.go", "a.md")
	s.Type("draft")
	s.WaitFor("draft")
	s.Press("ctrl+pgdown")
	s.waitActive("main.go")
	s.Run("Close other tabs")
	s.WaitFor("Kept 1 tab with unsaved changes open")
	s.waitTabs("main.go", "a.md")
}

func TestRecentFilesReopensClosedTab(t *testing.T) {
	s := Start(t, Options{Files: project, Args: []string{"main.go", "util.go"}})
	s.waitTabs("main.go", "util.go")
	s.Press("ctrl+w")
	s.waitTabs("main.go")
	s.Press("ctrl+e")
	s.WaitFor("Recent files")
	s.Type("util")
	s.WaitFirstResult("util", "util.go")
	s.Press("enter")
	s.waitActive("util.go")
}

func TestUntitledFileAsksForName(t *testing.T) {
	s := Start(t, Options{})
	s.WaitFor("Project  ")
	s.Press("esc")
	s.Type("hello")
	s.WaitFor("hello")
	s.Press("ctrl+s")
	s.WaitFor("Save as")
	s.Type("notes/new.txt\n")
	s.WaitFile("notes/new.txt", "hello")
	s.waitActive("notes/new.txt")
}

func TestConflictWithChangeOnDisk(t *testing.T) {
	cfg := "[autosave]\noff = true\n"
	change := func(s *Session) {
		s.Type("mine ")
		s.WaitFor("mine old")
		if err := os.WriteFile(s.Path("a.txt"), []byte("theirs\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		s.WaitFor("changed on disk")
	}
	t.Run("keep", func(t *testing.T) {
		s := one(t, "a.txt", "old\n", cfg)
		change(s)
		s.Type("k")
		s.WaitFor("Kept your version")
		if got := s.ReadFile("a.txt"); got != "theirs\n" {
			t.Fatalf("overwritten without asking: %q", got)
		}
	})
	t.Run("reload", func(t *testing.T) {
		s := one(t, "a.txt", "old\n", cfg)
		change(s)
		s.Type("r")
		s.WaitFor("theirs")
		s.WaitGone("mine old")
	})
}

func TestAutosaveWhenTerminalLosesFocus(t *testing.T) {
	s := one(t, "a.txt", "old\n")
	s.WaitCursor(1, 1)
	s.Type("new ")
	s.WaitFor("new old")
	s.Send("\x1b[O")
	s.WaitFile("a.txt", "new old\n")
	s.Send("\x1b[I")
	s.Type("x")
	s.WaitFor("new xold")
}

func TestAutosaveAfterDelay(t *testing.T) {
	s := one(t, "a.txt", "old\n", "[autosave]", "after_delay = true", "delay_ms = 200")
	s.WaitCursor(1, 1)
	s.Type("new ")
	s.WaitFile("a.txt", "new old\n")
}

func TestDeletedFileIsWrittenAgain(t *testing.T) {
	s := one(t, "a.txt", "text\n")
	s.WaitFor("text")
	if err := os.Remove(s.Path("a.txt")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	s.Type("x")
	s.Save("a.txt", "xtext\n")
}

// What a file looks like on disk is kept: line ends, no last line break.
func TestLineEndsAndUnicodeAreKept(t *testing.T) {
	s := one(t, "a.txt", "één\r\n日本 😀\r\nlast")
	s.WaitFor("één")
	s.Press("down", "end")
	s.Type("!")
	s.Press("enter")
	s.Type("ok")
	s.Save("a.txt", "één\r\n日本 😀!\r\nok\r\nlast")
}

func TestReplaceInFolderByRightClick(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a/x.txt": "needle\n", "b/y.txt": "needle\n", "main.txt": "start\n"}, Args: []string{"main.txt"}})
	s.WaitFor("▸ a")
	s.RightClick("▸ a")
	s.Choose("Find in this folder")
	s.WaitFor("Find in")
	s.Type("needle")
	s.WaitFor("x.txt")
	s.WaitGone("y.txt")
	s.Press("enter")
	s.waitActive("a/x.txt")
}
