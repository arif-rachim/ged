package app

import (
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/git"
)

// gitHarness is a project with everything committed.
func gitHarness(t *testing.T, files map[string]string, open ...string) *harness {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+k+"_NAME", "Test")
		t.Setenv("GIT_"+k+"_EMAIL", "test@example.com")
	}
	h := newHarness(t, files, open...)
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "First")
	h.update(gitOpenedMsg{git.Open(h.m.root)})
	if h.m.git.status.Head == "" {
		t.Fatal("no status")
	}
	return h
}

func (h *harness) git(args ...string) string {
	h.t.Helper()
	out, err := exec.Command("git", append([]string{"-C", h.dir}, args...)...).CombinedOutput()
	if err != nil {
		h.t.Fatalf("git %v: %s", args, out)
	}
	return string(out)
}

func (h *harness) run(cmd string) {
	h.m.RunCommand(cmd)
	h.update(nil)
}

func TestChangesBetween(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want []change
	}{
		{"a\nb\n", "a\nb\n", nil},
		{"a\nb\n", "a\nX\nb\nY\n", []change{{1, 1, nil}, {3, 1, nil}}},
		{"a\nb\nc\n", "c\n", []change{{0, 0, []string{"a", "b"}}}},
		{"a\nb\nc\n", "a\nB\nc\n", []change{{1, 1, []string{"b"}}}},
		{"a\nb\n", "a\n", []change{{1, 0, []string{"b"}}}},
	} {
		if got := changesBetween(c.a, c.b); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q %q: %+v", c.a, c.b, got)
		}
	}
}

// Reverting every change one by one gives the committed text back.
func TestRevertChange(t *testing.T) {
	const base = "a\nb\nc\nd"
	for _, text := range []string{"a\nb\nc\nd", "X\nb\nc\nY", "b\nc", "a\nb\nc\nd\ne\nf", "new\na\nb\nc\nd", "", "a\nd", "a\nb\nc", "q\nw\ne\nr\nt"} {
		h := gitHarness(t, map[string]string{"a.txt": base}, "a.txt")
		setText(h.m.doc().Buf, text)
		h.update(nil)
		for i := 0; i < 10; i++ {
			cs := h.m.currentChanges(h.m.doc())
			if len(cs) == 0 {
				break
			}
			h.cursor(min(cs[0].line, h.m.doc().Buf.LineCount()-1), 0)
			h.run("revert-change")
		}
		if got := strings.TrimSuffix(h.text(), "\n"); got != base {
			t.Errorf("from %q: %q", text, got)
		}
	}
}

func TestGitMarksAndNavigation(t *testing.T) {
	h := gitHarness(t, map[string]string{"a.txt": "1\n2\n3\n4\n5\n6\n7\n"}, "a.txt")
	h.cursor(1, 1)
	h.typeText("x")
	h.cursor(4, 0)
	h.m.RunCommand("duplicate-line")
	h.update(nil)
	if n := len(h.m.git.marks[h.m.doc()].changes); n != 2 {
		t.Fatalf("%d changes", n)
	}
	if scr := strings.Join(h.m.Render(), "\n"); strings.Count(scr, "▎") != 2 {
		t.Fatal("bars not drawn")
	}
	h.cursor(0, 0)
	h.run("next-change")
	if l := h.m.doc().Buf.Cursor.Line; l != 1 {
		t.Fatalf("next: %d", l)
	}
	// A click on the bar offers what to do with the change.
	h.clickAt(h.m.gutterWidth(h.m.doc())-1, ty+1, 0)
	if !h.m.menu.open || h.m.menu.items[0].label != "Show change at cursor" {
		t.Fatalf("no menu: %+v", h.m.menu)
	}
	h.key(tea.KeyEscape, 0)
	h.run("revert-change")
	if !strings.HasPrefix(h.text(), "1\n2\n3\n") {
		t.Fatalf("revert: %q", h.text())
	}
}

func TestGitCommitDialog(t *testing.T) {
	h := gitHarness(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n", "c.txt": "c\n"}, "a.txt")
	h.typeText("new ") // not saved yet
	os.WriteFile(h.path("b.txt"), []byte("B\n"), 0o644)
	os.WriteFile(h.path("n.txt"), []byte("n\n"), 0o644)
	h.run("git-commit")
	p := h.m.picker
	if p == nil || len(p.list.Items) != 3 {
		t.Fatalf("dialog %+v %s", p, h.m.status)
	}
	badges := ""
	for _, it := range p.list.Items {
		badges += it.Badge
	}
	if badges != "[x][x][ ]" {
		t.Fatalf("chosen: %s", badges)
	}
	h.key(tea.KeyEnter, 0)
	if h.m.picker == nil {
		t.Fatal("committed without a message")
	}
	h.typeText("My message")
	h.key(tea.KeyDown, 0)
	h.key(tea.KeyTab, 0) // leave b.txt out
	h.key(tea.KeyEnter, 0)
	if got := h.git("show", "--format=%s", "--name-only"); got != "My message\n\na.txt\n" {
		t.Fatalf("%q (%s)", got, h.m.status)
	}
	if h.m.git.status.Files[h.path("b.txt")] != git.Modified || len(h.m.git.status.Files) != 2 {
		t.Fatalf("status after: %+v", h.m.git.status.Files)
	}
	if len(h.m.git.marks[h.m.doc()].changes) != 0 {
		t.Fatal("marks must go after a commit")
	}
	// A failing hook: nothing is committed and the message is kept.
	os.WriteFile(h.path(".git/hooks/pre-commit"), []byte("#!/bin/sh\necho lint failed >&2\necho line 2 >&2\nexit 1\n"), 0o755)
	h.run("git-commit")
	h.typeText("Second")
	h.key(tea.KeyEnter, 0)
	if !h.m.statusErr || !strings.Contains(h.m.status, "lint failed") || h.m.git.draft != "Second" {
		t.Fatalf("hook: %q draft %q", h.m.status, h.m.git.draft)
	}
}

func TestGitLogAndBlame(t *testing.T) {
	h := gitHarness(t, map[string]string{"a.txt": "a\nb\n", "b.txt": "b\n"}, "a.txt")
	os.WriteFile(h.path("b.txt"), []byte("B\n"), 0o644)
	h.git("commit", "-qam", "Second")
	h.run("git-file-log")
	if p := h.m.picker; p == nil || len(p.list.Items) != 1 || p.list.Items[0].Label != "First" {
		t.Fatalf("file log: %+v", h.m.picker)
	}
	h.key(tea.KeyEscape, 0)
	h.run("git-log")
	if p := h.m.picker; p == nil || len(p.list.Items) != 2 {
		t.Fatalf("log: %+v", h.m.picker)
	}
	h.key(tea.KeyEnter, 0)
	found := false
	for _, it := range h.m.panel.list.Items {
		if r, ok := it.Data.(resultTarget); ok && it.Badge == "+" && it.Label == "B" {
			found = r.abs == h.path("b.txt") && r.line == 0
		}
	}
	if !found {
		t.Fatalf("patch: %+v", h.m.panel.list.Items)
	}
	h.m.panel = nil
	h.run("git-blame")
	scr := strings.Join(h.m.Render(), "\n")
	if !strings.Contains(scr, "Test") {
		t.Fatalf("no authors: %s", h.m.status)
	}
	// The text moved to the right, and clicks still hit it.
	h.clickAt(h.m.gutterWidth(h.m.doc())+1, ty+1, 0)
	if c := h.m.doc().Buf.Cursor; c.Line != 1 || c.Col != 1 {
		t.Fatalf("click: %v", c)
	}
	h.clickAt(3, ty, 0)
	h.update(nil)
	if h.m.panel == nil || !strings.HasPrefix(h.m.panel.title, "Commit ") {
		t.Fatal("a click on the author must show the commit")
	}
	h.run("git-blame")
	if h.m.sideWidth(h.m.doc()) != 0 {
		t.Fatal("still shown")
	}
}
