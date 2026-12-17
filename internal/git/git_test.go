package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func testRepo(t *testing.T) *Repo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+k+"_NAME", "Test")
		t.Setenv("GIT_"+k+"_EMAIL", "test@example.com")
	}
	if out, err := exec.Command("git", "-C", dir, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	r := Open(dir)
	if r == nil {
		t.Fatal("not opened")
	}
	return r
}

func (r *Repo) put(t *testing.T, name, text string) string {
	t.Helper()
	p := r.Abs(name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRepo(t *testing.T) {
	r := testRepo(t)
	if Open(t.TempDir()) != nil {
		t.Fatal("a plain folder is no repository")
	}
	a := r.put(t, "dir/a é.txt", "one\r\ntwo\r\n")
	b := r.put(t, "b*.txt", "b\n")
	r.put(t, "bc.txt", "not chosen\n")
	if s, err := r.Status(); err != nil || s.Head != "" || s.Branch != "main" || s.Files[a] != Untracked {
		t.Fatalf("%+v %v", s, err)
	}
	if _, err := r.Commit([]string{a, b}, "First\n\nbody"); err != nil {
		t.Fatal(err)
	}
	s, _ := r.Status()
	if want := map[string]Kind{r.Abs("bc.txt"): Untracked}; !reflect.DeepEqual(s.Files, want) || s.Head == "" {
		t.Fatalf("a name was taken for a pattern: %+v", s)
	}
	if text, ok := r.Show("HEAD", a); !ok || text != "one\ntwo\n" {
		t.Fatalf("%q %v", text, ok)
	}
	// From a folder below the top.
	sub := Open(r.Abs("dir"))
	if sub == nil || sub.Top != r.Top {
		t.Fatalf("%+v", sub)
	}

	r.put(t, "dir/a é.txt", "one\nTWO\n")
	os.Remove(b)
	c := r.put(t, "c.txt", "c\n")
	exec.Command("git", "-C", r.Top, "add", "c.txt").Run()
	s, _ = r.Status()
	if s.Files[a] != Modified || s.Files[b] != Deleted || s.Files[c] != Added {
		t.Fatalf("%+v", s.Files)
	}
	if _, err := r.Commit([]string{a, b}, "Second"); err != nil {
		t.Fatal(err)
	}
	if s, _ = r.Status(); s.Files[c] != Added || len(s.Files) != 2 {
		t.Fatalf("other staged files must stay: %+v", s.Files)
	}
	if _, err := r.Commit([]string{c}, " "); err == nil {
		t.Fatal("committed without a message")
	}

	es, err := r.Log(a, 10)
	if err != nil || len(es) != 2 || es[0].Subject != "Second" || es[1].Path != "dir/a é.txt" || es[0].Author != "Test" {
		t.Fatalf("%+v %v", es, err)
	}
	if es, _ = r.Log("", 1); len(es) != 1 {
		t.Fatalf("%+v", es)
	}
	p, err := r.Patch(es[0].Hash, "dir/a é.txt")
	if err != nil || !strings.Contains(p, "+TWO") || strings.Contains(p, "b*.txt") {
		t.Fatalf("%s %v", p, err)
	}

	bl, err := r.Blame(a, "one\nTWO\nnew\n")
	if err != nil || len(bl) != 3 || bl[1].Subject != "Second" || bl[1].Author != "Test" || bl[2].Hash != "" {
		t.Fatalf("%+v %v", bl, err)
	}
}

func TestParseStatus(t *testing.T) {
	r := &Repo{Top: "/r"}
	s := r.parseStatus("# branch.oid abc\x00# branch.head (detached)\x00u UU N... 1 2 3 4 a b c x y.txt\x001 AD N... 1 2 3 a b gone\x001 D. N... 1 2 3 a b del\x00")
	want := Status{Head: "abc", Files: map[string]Kind{filepath.FromSlash("/r/x y.txt"): Conflict, filepath.FromSlash("/r/del"): Deleted}}
	if !reflect.DeepEqual(s, want) {
		t.Fatalf("%+v", s)
	}
}
