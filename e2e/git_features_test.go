//go:build !windows

package e2e

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// gitProject is a repository with one commit of the files.
func gitProject(t *testing.T, files map[string]string) (root string, run func(args ...string) string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root = t.TempDir()
	run = func(args ...string) string {
		t.Helper()
		out, err := execOutput("git", append([]string{"-C", root}, args...)...)
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return out
	}
	for n, text := range files {
		writeFile(t, root+"/"+n, text)
	}
	run("init", "-q", "-b", "main")
	run("config", "user.name", "Test")
	run("config", "user.email", "test@example.com")
	run("config", "commit.gpgsign", "false")
	run("add", "-A")
	run("commit", "-q", "-m", "First")
	return root, run
}

func TestGitChangesInFile(t *testing.T) {
	root, _ := gitProject(t, map[string]string{"a.txt": "one\ntwo\nthree\nfour\nfive\nsix\n"})
	s := Start(t, Options{Root: root, Args: []string{"a.txt"}})
	s.WaitFor("git:main")
	s.Run("Next change")
	s.WaitFor("No changes since the last commit")
	s.GotoLine("2:1")
	s.Type("new ")
	s.GotoLine("5:1")
	s.Type("old ")
	s.WaitFor("5▎old five")
	s.Press("ctrl+home")
	s.Press("ctrl+alt+shift+down")
	s.WaitCursor(2, 1)
	s.Press("ctrl+alt+shift+down")
	s.WaitCursor(5, 1)
	s.Press("ctrl+alt+shift+down")
	s.WaitFor("No more changes below")
	s.Press("ctrl+alt+shift+up")
	s.WaitCursor(2, 1)

	s.Run("Show change at cursor")
	s.WaitFor("Change in a.txt")
	s.WaitMatch(`-\s+two`)
	s.WaitMatch(`\+\s+new two`)
	s.Press("esc")
	s.Run("Show changes in this file")
	s.WaitFor("Changes in a.txt since the last commit")
	s.WaitFor("old five")
	s.Press("esc")
	s.Run("Revert change at cursor")
	s.WaitFor("Change reverted")
	s.Save("a.txt", "one\ntwo\nthree\nfour\nold five\nsix\n")
}

func TestGitCommitOnlySomeFiles(t *testing.T) {
	root, run := gitProject(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n"})
	for _, n := range []string{"a.txt", "b.txt", "new.txt"} {
		if err := os.WriteFile(root+"/"+n, []byte("changed\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := Start(t, Options{Root: root, Args: []string{"a.txt"}})
	s.WaitFor("git:main")
	s.Press("alt+0")
	s.WaitFor("[x] a.txt")
	s.WaitFor("[ ] new.txt") // new files are a choice
	s.Press("enter")
	s.WaitFor("Type a message first")
	s.Press("tab")
	s.WaitFor("[ ] a.txt")
	s.Type("Only b\n")
	s.WaitFor("Committed 1 file")
	if got := run("show", "--name-only", "--format=%s", "HEAD"); strings.Join(strings.Fields(got), " ") != "Only b b.txt" {
		t.Fatalf("commit: %q", got)
	}
}

func TestGitCommitHookFailureIsShown(t *testing.T) {
	root, run := gitProject(t, map[string]string{"a.txt": "a\n"})
	writeFile(t, root+"/.git/hooks/pre-commit", "#!/bin/sh\necho lint says no\nexit 1\n")
	if err := os.Chmod(root+"/.git/hooks/pre-commit", 0o755); err != nil {
		t.Fatal(err)
	}
	s := Start(t, Options{Root: root, Args: []string{"a.txt"}})
	s.WaitFor("git:main")
	s.Type("x")
	s.Press("ctrl+s")
	s.WaitFile("a.txt", "xa\n")
	s.Press("alt+0")
	s.WaitFor("[x] a.txt")
	s.Type("Message\n")
	s.WaitFor("lint says no")
	if got := run("log", "--format=%s"); strings.TrimSpace(got) != "First" {
		t.Fatalf("log %q", got)
	}
}

func TestGitBlameAndLogs(t *testing.T) {
	root, run := gitProject(t, map[string]string{"a.txt": "one\ntwo\n", "b.txt": "b\n"})
	writeFile(t, root+"/a.txt", "one\nsecond line\n")
	run("commit", "-q", "-a", "-m", "Change line two")
	writeFile(t, root+"/b.txt", "bb\n")
	run("commit", "-q", "-a", "-m", "Other file")

	s := Start(t, Options{Root: root, Args: []string{"a.txt"}})
	s.WaitFor("git:main")
	s.Run("Show or hide authors (blame)")
	s.WaitFor("Click an author")
	s.WaitMatch(`Test.*second line`)
	x, y := s.Locate("Test")
	s.Click(x, y+1)
	s.WaitFor("Change line two")
	s.WaitMatch(`\+\s+second line`)
	s.Press("esc")
	s.Run("Show or hide authors (blame)")
	s.waitScreen("no authors", func(scr string) bool { return !strings.Contains(scr, "Test ") })

	s.Run("Commits of this file")
	s.WaitFor("Commits of a.txt")
	s.WaitFor("Change line two")
	s.WaitGone("Other file")
	s.Press("esc")
	s.Press("alt+9")
	s.WaitFor("Other file")
	s.Type("other")
	s.WaitFirstResult("other", "Other file")
	s.Press("enter")
	s.WaitFor("Commit ")
	s.WaitMatch(`\+\s+bb`)
}

func TestNoGitRepository(t *testing.T) {
	s := one(t, "a.txt", "a\n")
	s.Press("alt+0")
	s.WaitFor("not in a Git repository")
}
