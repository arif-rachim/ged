package search

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestFindAllOptions(t *testing.T) {
	text := "Foo foo food\nfoo.bar"
	cases := []struct {
		q    string
		o    Options
		want int
	}{
		{"foo", Options{}, 4},
		{"foo", Options{CaseSensitive: true}, 3},
		{"foo", Options{WholeWord: true}, 3},
		{"fo+d", Options{Regex: true}, 1},
		{"foo.bar", Options{}, 1},
		{"foo.", Options{Regex: true, CaseSensitive: true}, 3},
	}
	for _, c := range cases {
		ms, err := FindAll(text, c.q, c.o)
		if err != nil || len(ms) != c.want {
			t.Errorf("%q %+v: %d matches (%v), want %d", c.q, c.o, len(ms), err, c.want)
		}
	}
}

func TestReplaceAllRegexGroups(t *testing.T) {
	out, n, err := ReplaceAll("getA getB", `get(\w)`, "fetch$1", Options{Regex: true, CaseSensitive: true})
	if err != nil || n != 2 || out != "fetchA fetchB" {
		t.Fatalf("%q %d %v", out, n, err)
	}
	out, n, _ = ReplaceAll("a.b a.b", "a.b", "$x", Options{})
	if out != "$x $x" || n != 2 {
		t.Fatalf("literal replace %q", out)
	}
}

func TestLineIndex(t *testing.T) {
	li := NewLineIndex("ab\n漢字x\n")
	if l, c := li.Pos(3 + 6); l != 1 || c != 2 {
		t.Fatalf("pos %d %d", l, c)
	}
	if li.Line(1) != "漢字x" {
		t.Fatal(li.Line(1))
	}
}

func fixture(t *testing.T) string {
	root := t.TempDir()
	files := map[string]string{
		".git/HEAD":               "ref",
		".gitignore":              "ignored.ts\n",
		"src/a.ts":                "const userName = 1\nexport function getUser() {}\n",
		"src/b.tsx":               "// 漢字 getUser()\n",
		"src/c.py":                "def get_user(): pass\n",
		"ignored.ts":              "getUser",
		"node_modules/x/index.js": "getUser",
		"bin.dat":                 "getUser\x00\x00",
	}
	for n, c := range files {
		p := filepath.Join(root, n)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	return root
}

func testProject(t *testing.T, noRG bool) {
	root := fixture(t)
	o := ProjectOptions{IgnoreDirs: []string{"node_modules", ".git"}, NoRipgrep: noRG}
	res, err := Project(context.Background(), root, "getUser", o)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 {
		t.Fatalf("results %+v", res)
	}
	if filepath.Base(res[0].Path) != "a.ts" || res[0].Line != 1 || res[0].Col != 16 {
		t.Fatalf("first %+v", res[0])
	}
	if filepath.Base(res[1].Path) != "b.tsx" || res[1].Col != 6 || res[1].EndCol != 13 {
		t.Fatalf("rune columns %+v", res[1])
	}
	o.Mask = "*.tsx"
	res, _ = Project(context.Background(), root, "getuser", o)
	if len(res) != 1 {
		t.Fatalf("mask %+v", res)
	}
	o.Mask = ""
	o.WholeWord = true
	o.Regex = true
	res, _ = Project(context.Background(), root, `get_?user`, o)
	if len(res) != 3 {
		t.Fatalf("regex %+v", res)
	}
}

func TestProjectGo(t *testing.T) { testProject(t, true) }

func TestProjectRipgrep(t *testing.T) {
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("rg not installed")
	}
	testProject(t, false)
}

func TestPlanReplace(t *testing.T) {
	files := map[string]string{"a": "foo bar foo", "b": "nothing", "c": "Foo"}
	plan, err := PlanReplace([]string{"a", "b", "c", "a"}, "foo", "baz", Options{}, func(p string) (string, error) { return files[p], nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 2 || plan[0].New != "baz bar baz" || plan[0].Count != 2 || plan[1].New != "baz" {
		t.Fatalf("%+v", plan)
	}
}
