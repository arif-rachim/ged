package walk

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func mk(t *testing.T, root string, files ...string) {
	for _, f := range files {
		p := filepath.Join(root, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
}

func TestWalkRespectsGitignore(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, ".git"), 0o755)
	mk(t, root,
		"src/a.ts", "src/b.log", "src/keep.log", "dist/out.js", "node_modules/x/index.js",
		"docs/tmp/x.md", "docs/readme.md", "sub/c.go", "sub/gen/z.go", "build/x.txt")
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte("*.log\n!keep.log\n/docs/tmp/\n"), 0o644)
	os.WriteFile(filepath.Join(root, "sub", ".gitignore"), []byte("gen/\n"), 0o644)
	var got []string
	Walk(root, []string{"node_modules", ".git", "dist", "build"}, func(p string) error {
		r, _ := filepath.Rel(root, p)
		got = append(got, filepath.ToSlash(r))
		return nil
	})
	sort.Strings(got)
	want := []string{".gitignore", "docs/readme.md", "src/a.ts", "src/keep.log", "sub/.gitignore", "sub/c.go"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestCompileRule(t *testing.T) {
	cases := []struct {
		pat, path string
		want      bool
	}{
		{"*.log", "a/b/c.log", true},
		{"/build", "build/x", true},
		{"/build", "src/build", false},
		{"a/**/b", "a/x/y/b", true},
		{"a/**/b", "a/b", true},
		{"**/foo", "x/foo", true},
		{"foo?", "foo1", true},
		{"[ab].txt", "a.txt", true},
		{"[ab].txt", "c.txt", false},
	}
	for _, c := range cases {
		r, _ := compileRule(c.pat)
		if got := r.re.MatchString(c.path); got != c.want {
			t.Errorf("%s ~ %s = %v", c.pat, c.path, got)
		}
	}
}

func TestMatchMask(t *testing.T) {
	if !MatchMask("*.ts,*.tsx", "a/b.tsx") || MatchMask("*.ts,*.tsx", "b.js") {
		t.Fatal("include mask")
	}
	if MatchMask("*.ts,!*.test.ts", "a.test.ts") || !MatchMask("!*.test.ts", "a.ts") {
		t.Fatal("exclude mask")
	}
	if !MatchMask("", "x") {
		t.Fatal("empty mask")
	}
}
