package symbols

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func buildFixture(t testing.TB, files map[string]string) *Index {
	root := t.TempDir()
	for n, c := range files {
		p := filepath.Join(root, n)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	ix := NewIndex(root, []string{".git", "node_modules"}, filepath.Join(root, ".ged", "index"))
	ix.Build(nil, nil)
	return ix
}

var mixed = map[string]string{
	"web/user.ts":           "export function getUserById(id) {}\nexport class UserService {\n  findAll() {}\n}\n",
	"api/users.py":          "def get_user_by_id(uid):\n    pass\n\nclass UserRepository:\n    def find_all(self):\n        pass\n",
	"svc/user.go":           "package svc\n\nfunc GetUserByID(id int) {}\n\ntype UserStore struct{}\n\nfunc (s *UserStore) FindAll() {}\n",
	"node_modules/x/lib.ts": "export function getUserByIdLib() {}\n",
}

func TestSearchAcrossLanguages(t *testing.T) {
	ix := buildFixture(t, mixed)
	hits := ix.Search(Query{Text: "gUB"})
	names := map[string]bool{}
	for _, h := range hits {
		names[h.Name] = true
	}
	for _, want := range []string{"getUserById", "get_user_by_id", "GetUserByID"} {
		if !names[want] {
			t.Errorf("gUB did not find %s (hits %v)", want, hits)
		}
	}
	if names["getUserByIdLib"] {
		t.Error("library symbol shown without include-libs")
	}
	hits = ix.Search(Query{Text: "US.find"})
	if len(hits) == 0 || hits[0].Name != "findAll" || hits[0].Container != "UserService" {
		t.Fatalf("US.find: %+v", hits)
	}
	hits = ix.Search(Query{Text: "user", Kind: func(k Kind) bool { return k.IsClassLike() }})
	for _, h := range hits {
		if !h.Kind.IsClassLike() {
			t.Fatalf("class filter let %s through", h.Name)
		}
	}
	if len(hits) != 3 {
		t.Fatalf("classes: %+v", hits)
	}
}

func TestSearchFilesWeightsName(t *testing.T) {
	ix := buildFixture(t, mixed)
	fh := ix.SearchFiles("user", false, nil)
	if len(fh) < 3 {
		t.Fatalf("files %+v", fh)
	}
	if filepath.Base(fh[0].Path) != "user.go" && filepath.Base(fh[0].Path) != "user.ts" {
		t.Fatalf("first file %s", fh[0].Path)
	}
}

func TestIncrementalUpdateAndCache(t *testing.T) {
	ix := buildFixture(t, mixed)
	p := filepath.Join(ix.Root, "web", "user.ts")
	os.WriteFile(p, []byte("export function renamedThing() {}\n"), 0o644)
	future := time.Now().Add(time.Minute)
	os.Chtimes(p, future, future)
	ix.Update(p)
	if len(ix.Lookup("getUserById")) != 0 || len(ix.Lookup("renamedThing")) != 1 {
		t.Fatal("update not applied")
	}
	if _, err := os.Stat(ix.CacheFile); err != nil {
		t.Fatal("no cache written")
	}
	// A fresh index loads from the cache.
	ix2 := NewIndex(ix.Root, ix.IgnoreDirs, ix.CacheFile)
	ix2.Build(nil, nil)
	if len(ix2.Lookup("GetUserByID")) != 1 {
		t.Fatal("cache reload")
	}
}

// TestSearchSpeed: a 5k-file project must answer within ~100 ms.
func TestSearchSpeed(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	files := map[string]string{}
	for i := 0; i < 5000; i++ {
		files[fmt.Sprintf("pkg%d/file%d.ts", i%50, i)] = fmt.Sprintf(
			"export function handler%dAlpha() {}\nexport class Service%d {\n  fetchItems%d() {}\n  saveItem%d() {}\n}\nexport const CONFIG_%d = 1;\n", i, i, i, i, i)
	}
	ix := buildFixture(t, files)
	start := time.Now()
	for _, q := range []string{"sI", "Service42", "fetchItems", "hA", "cfg"} {
		ix.Search(Query{Text: q})
	}
	per := time.Since(start) / 5
	t.Logf("%d symbols, %v per query", 5000*5, per)
	if per > 150*time.Millisecond {
		t.Fatalf("search too slow: %v per query", per)
	}
}
