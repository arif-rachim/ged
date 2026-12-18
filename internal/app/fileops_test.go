package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// submit replaces the text of the open prompt and presses Enter.
func (h *harness) submit(s string) {
	h.t.Helper()
	if h.m.prompt == nil {
		h.t.Fatalf("no prompt: %q", h.m.status)
	}
	h.m.prompt.input.Set(s)
	h.key(tea.KeyEnter, 0)
}

func TestRenameFileFollows(t *testing.T) {
	h := newHarness(t, map[string]string{"src/a.go": "package a\n", "src/b.go": "package a\n", "c.go": "package c\n"}, "src/a.go")
	h.m.RunCommand("toggle-bookmark")
	h.typeText("// hi ")
	h.m.RunCommand("rename-file")
	h.submit("c.go")
	if h.m.prompt == nil || h.read("c.go") != "package c\n" {
		t.Fatal("overwrote an existing file, or closed the prompt")
	}
	h.submit("lib/x/a.ts")
	d := h.m.doc()
	if d.Abs != h.path("lib/x/a.ts") || !d.Buf.Dirty() || d.Lang.ID != "typescript" {
		t.Fatalf("tab did not follow: %s dirty=%v %s (%s)", d.Abs, d.Buf.Dirty(), d.Lang.ID, h.m.status)
	}
	if h.m.bookmarks[0].Path != d.Abs {
		t.Fatalf("bookmark %+v", h.m.bookmarks)
	}
	h.ctrl('s')
	if h.read("lib/x/a.ts") != "// hi package a\n" || !strings.HasPrefix(h.read("src/a.go"), "<") {
		t.Fatalf("saved in the wrong place")
	}
	h.m.RunCommand("undo-file-operation")
	if h.m.doc().Abs != h.path("src/a.go") || h.read("src/a.go") != "// hi package a\n" {
		t.Fatalf("undo: %s", h.m.status)
	}
	// A folder takes its files along, but not into itself.
	h.m.renameFilePrompt(h.path("src"))
	h.submit("src/deep")
	if h.m.prompt == nil {
		t.Fatal("moved a folder into itself")
	}
	h.submit("code")
	if h.m.doc().Abs != h.path("code/a.go") || h.read("code/b.go") != "package a\n" {
		t.Fatalf("folder: %s %s", h.m.doc().Abs, h.m.status)
	}
}

func TestDeleteFileAndUndo(t *testing.T) {
	h := newHarness(t, map[string]string{"d/a.txt": "a\n", "d/b.txt": "b\n", "c.txt": "c\n"}, "d/a.txt", "c.txt")
	h.m.goToTab(0)
	h.typeText("new ")
	h.m.goToTab(1)
	h.m.deleteFileAsk(h.path("d"))
	h.typeText("n")
	if strings.HasPrefix(h.read("d/a.txt"), "<") {
		t.Fatal("deleted after no")
	}
	h.m.deleteFileAsk(h.path("d"))
	h.typeText("y")
	if _, err := os.Stat(h.path("d")); err == nil {
		t.Fatal("still there")
	}
	if len(h.m.docs) != 1 || h.m.doc().Abs != h.path("c.txt") {
		t.Fatalf("tabs: %d, active %s", len(h.m.docs), h.m.doc().Abs)
	}
	h.m.RunCommand("undo-file-operation")
	if h.read("d/a.txt") != "new a\n" || h.read("d/b.txt") != "b\n" {
		t.Fatalf("undo lost text: %q (%s)", h.read("d/a.txt"), h.m.status)
	}
	// The project itself is never offered.
	h.m.deleteFileAsk(h.m.root)
	if h.m.prompt != nil {
		t.Fatal("asked to delete the project")
	}
}

func TestTreeKeysRenameDelete(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n"}, "a.txt")
	h.m.RunCommand("toggle-project-tree")
	h.key(tea.KeyDown, 0)
	h.key(tea.KeyF2, 0)
	h.submit("z.txt")
	if h.read("z.txt") != "b\n" {
		t.Fatalf("rename: %s", h.m.status)
	}
	if r := h.m.tree.rows[h.m.tree.sel]; r.name != "z.txt" {
		t.Fatalf("selected %s", r.name)
	}
	h.key(tea.KeyDelete, 0)
	h.typeText("y")
	if !strings.HasPrefix(h.read("z.txt"), "<") {
		t.Fatalf("delete: %s", h.m.status)
	}
	h.ctrl('z')
	if h.read("z.txt") != "b\n" {
		t.Fatalf("undo: %s", h.m.status)
	}
	h.m.newFolderIn(h.m.root)
	h.submit("x/y")
	if fi, err := os.Stat(h.path("x/y")); err != nil || !fi.IsDir() {
		t.Fatalf("folder: %v", err)
	}
}

func TestLocalHistory(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "one\n"}, "a.txt")
	for _, s := range []string{"2", "3"} {
		h.clock.t = h.clock.t.Add(time.Hour)
		h.typeText(s)
		h.ctrl('s')
	}
	// Saves in quick succession become one version.
	for i := 0; i < 5; i++ {
		h.clock.t = h.clock.t.Add(time.Second)
		h.typeText("x")
		h.ctrl('s')
	}
	vs := h.m.versions(h.path("a.txt"))
	if len(vs) < 4 || len(vs) > 5 {
		t.Fatalf("%d versions", len(vs))
	}
	h.m.RunCommand("local-history")
	p := h.m.picker
	if p == nil {
		t.Fatalf("no list: %s", h.m.status)
	}
	p.list.Sel = len(p.list.Items) - 1 // the oldest: before the first save
	h.key(tea.KeyEnter, 0)
	if h.m.panel == nil || h.m.panel.apply == nil {
		t.Fatal("no diff")
	}
	h.key(tea.KeyEnter, tea.ModAlt)
	h.want("restored", "one\n")
	h.ctrl('z')
	h.want("undone", "23xxxxxone\n")
}

func TestBookmarksFollowAndPersist(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "a\nb\nc\n"}, "a.txt")
	h.cursor(1, 0)
	h.m.RunCommand("toggle-bookmark")
	line := func() int { return h.m.bookmarks[0].Line }
	h.cursor(0, 0)
	h.key(tea.KeyEnter, 0)
	if line() != 2 {
		t.Fatalf("after newline above: %d", line())
	}
	h.cursor(2, 1)
	h.key(tea.KeyEnter, 0)
	if line() != 2 {
		t.Fatalf("after newline at its end: %d", line())
	}
	h.cursor(2, 0)
	h.key(tea.KeyEnter, 0)
	if line() != 3 {
		t.Fatalf("after newline at its start: %d", line())
	}
	h.key(tea.KeyBackspace, 0)
	if line() != 2 {
		t.Fatalf("after joining: %d", line())
	}
	if !strings.Contains(strings.Join(h.m.Render(), "\n"), "⚑") {
		t.Fatal("not drawn")
	}
	h.ctrl('s')
	h.m.shutdown()
	m2 := h.newModel()
	if len(m2.bookmarks) != 1 || m2.bookmarks[0].Line != 2 {
		t.Fatalf("next session: %+v", m2.bookmarks)
	}
	if len(m2.sym.recentFiles) != 1 {
		t.Fatalf("recent files: %v", m2.sym.recentFiles)
	}
	// Ctrl+E offers the closed file.
	m2.RunCommand("switch-tab")
	found := false
	for _, it := range m2.picker.list.Items {
		found = found || it.Label == "a.txt"
	}
	if !found {
		t.Fatalf("closed file missing: %+v", m2.picker.list.Items)
	}
}

func TestTodos(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "// TODO: one\n// todo no\n", "b/c.py": "# FIXME two\nTODOS = 1\n"}, "a.go")
	h.m.RunCommand("show-todos")
	h.update(nil)
	if h.m.panel == nil || !strings.Contains(h.m.panel.info, "2 notes in 2 files") {
		t.Fatalf("panel %+v, %s", h.m.panel, h.m.status)
	}
}

var tsProject = map[string]string{
	"tsconfig.json": `{"compilerOptions":{"strict":true,"module":"esnext","moduleResolution":"bundler"},"include":["*.ts"]}`,
	"util.ts":       "export const a = 1\nlet q: string = 3\n",
	"main.ts":       "import { a } from './util'\nconsole.log(a)\n",
	"other.ts":      "import { a } from './util'\nexport default a\n",
}

// Counting usages must not keep the server from finding the imports.
func TestUsageCountsThenRenamePython(t *testing.T) {
	m, _, drain := serverModel(t, "python", "util.py", map[string]string{
		"util.py": "def f():\n    return 1\n", "main.py": "from util import f\nprint(f())\n"})
	d := m.doc()
	retry(t, "usage counts", func() bool {
		m.Update(nil)
		drain()
		return strings.HasSuffix(d.useText(0), "usages")
	})
	if got := d.useText(0); got != "2 usages" {
		t.Fatalf("counted %q", got)
	}
	m.renameFile(filepath.Join(m.root, "util.py"), filepath.Join(m.root, "helper.py"))
	drain()
	if !strings.Contains(m.status, "updated") {
		t.Fatalf("imports not updated: %q", m.status)
	}
}

func TestRenameUpdatesImports(t *testing.T) {
	for _, c := range []struct {
		srv, open, from, to string
		files               map[string]string
		want                map[string]string
	}{
		{"typescript", "main.ts", "util.ts", "helper.ts", tsProject,
			map[string]string{"main.ts": "'./helper'", "other.ts": "'./helper'"}},
		{"python", "main.py", "util.py", "helper.py",
			map[string]string{"util.py": "a = 1\n", "main.py": "from util import a\nprint(a)\n"},
			map[string]string{"main.py": "from helper import a"}},
	} {
		t.Run(c.srv, func(t *testing.T) {
			m, _, drain := serverModel(t, c.srv, c.open, c.files)
			undo := func() {
				m.RunCommand("undo-file-operation")
				m.RunCommand("undo")
				drain()
			}
			abs := filepath.Join(m.root, c.from)
			retry(t, "imports updated", func() bool {
				m.renameFile(abs, filepath.Join(m.root, c.to))
				drain()
				if strings.Contains(m.status, "updated") {
					return true
				}
				undo() // the server was not ready
				return false
			})
			if _, err := os.Stat(filepath.Join(m.root, c.to)); err != nil {
				t.Fatal(err)
			}
			for f, want := range c.want {
				text, _ := m.readCurrent(filepath.Join(m.root, f))
				if !strings.Contains(text, want) {
					t.Errorf("%s: %q", f, text)
				}
			}
		})
	}
}

func TestProjectProblems(t *testing.T) {
	m, _, drain := serverModel(t, "typescript", "main.ts", tsProject)
	retry(t, "problem in a file that is not open", func() bool {
		m.Update(tickMsg(time.Now()))
		m.RunCommand("show-project-problems")
		drain()
		if m.panel == nil {
			return false
		}
		for _, it := range m.panel.list.Items {
			if r, ok := it.Data.(resultTarget); ok && filepath.Base(r.abs) == "util.ts" && r.line == 1 {
				return true
			}
		}
		return false
	})
}
