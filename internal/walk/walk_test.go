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

func TestReadDirMatchesWalkRules(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, ".git"), 0o755)
	mk(t, root, "src/a.ts", "src/b.log", "src/keep.log", "dist/out.js", "node_modules/x/index.js",
		"sub/c.go", "sub/gen/z.go", "Zeta.md", "alpha.md")
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte("*.log\n!keep.log\n"), 0o644)
	os.WriteFile(filepath.Join(root, "sub", ".gitignore"), []byte("gen/\n"), 0o644)
	ig := []string{"node_modules", ".git", "dist"}
	names := func(dir string) []string {
		ents, err := ReadDir(root, dir, ig)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range ents {
			n := e.Name
			if e.IsDir {
				n += "/"
			}
			out = append(out, n)
		}
		return out
	}
	eq := func(got, want []string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("got %v want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("got %v want %v", got, want)
			}
		}
	}
	eq(names(root), []string{"src/", "sub/", ".gitignore", "alpha.md", "Zeta.md"})
	eq(names(filepath.Join(root, "src")), []string{"a.ts", "keep.log"})
	eq(names(filepath.Join(root, "sub")), []string{".gitignore", "c.go"})
}

func TestIgnoredEnvFilesCanBeOpenedButNotSearched(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, ".git"), 0o755)
	mk(t, root, ".env", "api/.env.local", "a.log", "main.go", "node_modules/x/.env")
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".env*\n*.log\n"), 0o644)
	ig := []string{"node_modules", ".git"}
	list := func(walk func(string, []string, func(string) error) error) string {
		got := ""
		walk(root, ig, func(p string) error {
			r, _ := filepath.Rel(root, p)
			got += filepath.ToSlash(r) + " "
			return nil
		})
		return got
	}
	if got := list(WalkOpenable); got != ".env .gitignore api/.env.local main.go " {
		t.Errorf("WalkOpenable: %s", got)
	}
	if got := list(Walk); got != ".gitignore main.go " {
		t.Errorf("Walk: %s", got)
	}
	ents, err := ReadDir(root, root, ig)
	if err != nil || len(ents) != 4 || ents[1].Name != ".env" {
		t.Errorf("ReadDir: %v %v", ents, err)
	}
}
