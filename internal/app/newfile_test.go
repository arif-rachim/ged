package app

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/lang"
)

func TestNewFileNames(t *testing.T) {
	for _, ty := range newFileTypes {
		if ty.ext == "" {
			continue
		}
		if got := lang.Detect("x"+ty.ext, "").Name; got != ty.name {
			t.Errorf("%s: %s is detected as %s", ty.name, ty.ext, got)
		}
	}
	ts := newFileType{"TypeScript", ".ts"}
	for in, want := range map[string]string{
		"app": "app.ts", "app.ts": "app.ts", "app.test": "app.test.ts", "app.js": "app.js", "a/b": "a/b.ts",
	} {
		if got := ts.fileName(in); got != want {
			t.Errorf("%s -> %s, want %s", in, got, want)
		}
	}
	if got := (newFileType{"Other", ""}).fileName("Dockerfile"); got != "Dockerfile" {
		t.Error(got)
	}
}

func TestNewFileNextToActive(t *testing.T) {
	h := newHarness(t, map[string]string{"src/a.ts": "x\n"}, "src/a.ts")
	h.key('n', tea.ModCtrl|tea.ModAlt)
	if h.m.picker == nil {
		t.Fatal("no type list")
	}
	h.typeText("tsx")
	h.enter()
	h.typeText("ui/button")
	h.enter()
	d := h.m.Active()
	if d.Abs != h.path("src/ui/button.tsx") || d.Lang != lang.TSX || h.read("src/ui/button.tsx") != "" {
		t.Fatalf("created %q (%s), status %q", d.Abs, d.Lang.Name, h.m.Status())
	}
	h.typeText("z")
	if d.Buf.Text() != "z" {
		t.Fatal("typing should go to the new file")
	}
}

func TestNewFileInSelectedFolderNeverOverwrites(t *testing.T) {
	h := newHarness(t, map[string]string{"main.py": "m\n", "pkg/a.py": "keep\n"}, "main.py")
	h.m.RunCommand("toggle-project-tree")
	h.selectTree("pkg")
	row := []rune(strings.Split(h.screen(), "\n")[2])
	h.clickAt(strings.IndexRune(string(row), '+'), 2, 0)
	if h.m.picker == nil {
		t.Fatal("+ did not open the type list")
	}
	h.typeText("python")
	h.enter()
	h.typeText("a")
	h.enter()
	if h.m.prompt == nil || !strings.Contains(h.m.Status(), "already exists") || h.read("pkg/a.py") != "keep\n" {
		t.Fatalf("existing file: status %q", h.m.Status())
	}
	h.typeText("b")
	h.enter()
	if _, err := os.Stat(h.path("pkg/ab.py")); err != nil || h.m.prompt != nil {
		t.Fatal("not created in the selected folder", err)
	}
	if tr := h.m.tree; tr.focused || tr.rows[tr.sel].name != "ab.py" {
		t.Fatalf("new file not selected in the tree: %v", h.treeNames())
	}
}
