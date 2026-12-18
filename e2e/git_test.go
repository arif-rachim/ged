package e2e

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestGitCommitFromEditor(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		out, err := execOutput("git", append([]string{"-C", root}, args...)...)
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return out
	}
	if err := os.WriteFile(root+"/a.txt", []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("init", "-q", "-b", "main")
	run("config", "user.name", "Test")
	run("config", "user.email", "test@example.com")
	run("config", "commit.gpgsign", "false")
	run("add", "-A")
	run("commit", "-q", "-m", "First")

	s := Start(t, Options{Root: root, Args: []string{"a.txt"}})
	s.WaitFor("git:main")
	s.Type("new ")
	s.WaitFor("1▎new one")
	s.Press("alt+0")
	s.WaitFor("[x] a.txt")
	s.Type("From ged\n")
	s.WaitFor("Committed 1 file")
	s.WaitGone("▎")
	if got := run("log", "-1", "--format=%s"); strings.TrimSpace(got) != "From ged" {
		t.Fatalf("log: %q", got)
	}
	s.Press("alt+9")
	s.WaitFor("From ged")
	s.WaitFor("First")
}
