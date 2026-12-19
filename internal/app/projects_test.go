package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// windowHarness starts a Window on the harness folder (project A) and makes
// a second project folder B.
func windowHarness(t *testing.T, open ...string) (h *harness, b string) {
	t.Helper()
	h = newHarness(t, map[string]string{"a.txt": "one\ntwo\nthree\n", "lib/x.txt": "x\n"})
	b = t.TempDir()
	for name, body := range map[string]string{"b.txt": "bee\n", "src/main.go": "package main\n", "go.mod": "module b\n"} {
		os.MkdirAll(filepath.Join(b, filepath.Dir(name)), 0o755)
		os.WriteFile(filepath.Join(b, name), []byte(body), 0o644)
	}
	var reqs []OpenRequest
	for _, o := range open {
		reqs = append(reqs, OpenRequest{Path: h.path(o)})
	}
	h.w = NewWindow(Options{Root: h.dir, Config: h.cfg, Files: reqs, NoServices: true, Now: h.clock.now})
	h.w.m.syncCmds = true
	h.m = h.w.Model()
	h.update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return h, b
}

func joinLabels(items []string) string { return strings.Join(items, " ") }

func (h *harness) pickerLabels() string {
	var out []string
	for _, it := range h.m.picker.list.Items {
		out = append(out, it.Label)
	}
	return joinLabels(out)
}

func TestOpenFolderPicker(t *testing.T) {
	h, b := windowHarness(t, "a.txt")
	first := h.m
	h.key('o', tea.ModCtrl|tea.ModShift)
	p := h.m.picker
	if p == nil || p.title != "Open Folder" {
		t.Fatal("Ctrl+Shift+O did not open the folder picker")
	}
	if got, want := p.input.String(), withSlash(tildePath(filepath.Dir(h.dir))); got != want {
		t.Fatalf("starts in %q, want the parent folder %q", got, want)
	}
	p.input.Set(b + "/")
	p.query(p.input.String(), 0)
	if got := h.pickerLabels(); got != filepath.Base(b)+"/ src/" {
		t.Fatalf("folders = %q", got)
	}
	if it := p.list.Items[0]; it.Detail != "this folder" || it.Right != "go" {
		t.Fatalf("first item = %+v", it)
	}
	h.typeText("sr")
	if got := h.pickerLabels(); got != "src/" {
		t.Fatalf("typing filters: %q", got)
	}
	h.key(tea.KeyTab, 0)
	if got := p.input.String(); got != tildePath(b)+"/src/" {
		t.Fatalf("Tab went into %q", got)
	}
	h.key(tea.KeyBackspace, 0)
	if got := p.input.String(); got != tildePath(b)+"/" {
		t.Fatalf("Backspace went up to %q", got)
	}
	h.cfg.ProjectTree = true
	h.enter()
	if h.m == first || h.m.root != b {
		t.Fatalf("project is %s, want %s", h.m.root, b)
	}
	if !strings.Contains(h.m.Status(), "Opened") || len(h.m.docs) != 1 || !h.m.doc().Untitled() {
		t.Fatalf("new project: status %q, %d docs", h.m.Status(), len(h.m.docs))
	}
	if !strings.Contains(h.screen(), "b.txt") {
		t.Fatalf("the tree shows the new folder:\n%s", h.screen())
	}
}

func TestProjectsKeepTheirTabs(t *testing.T) {
	h, b := windowHarness(t, "lib/x.txt", "a.txt")
	h.key(tea.KeyDown, 0)
	h.key(tea.KeyDown, 0)
	h.m.noteProject()
	h.m.openProject(b)
	h.update(nil)
	if h.m.root != b {
		t.Fatal("did not switch")
	}
	h.m.noteProject()
	h.m.openAt(filepath.Join(b, "b.txt"), 0, 0, false)

	h.m.runCommand("recent-projects")
	if h.m.picker == nil || h.pickerLabels() != filepath.Base(h.dir) {
		t.Fatalf("recent projects should list only the other project")
	}
	h.enter()
	if h.m.root != h.dir {
		t.Fatalf("back in %s", h.m.root)
	}
	var names []string
	for _, d := range h.m.docs {
		names = append(names, d.Name())
	}
	if got := joinLabels(names); got != "x.txt a.txt" || h.m.doc().Name() != "a.txt" || h.m.doc().Buf.Cursor.Line != 2 {
		t.Fatalf("tabs %q, active %s at line %d", got, h.m.doc().Name(), h.m.doc().Buf.Cursor.Line)
	}
	if got := h.m.recentProjects(); len(got) != 2 || got[0] != b {
		t.Fatalf("recent projects = %v", got)
	}

	h.m.openProject(b)
	h.update(nil)
	if h.m.doc().Name() != "b.txt" {
		t.Fatalf("project B reopened %s", h.m.doc().Name())
	}
}

func TestOpenProjectAsksAboutUnsavedFiles(t *testing.T) {
	h, b := windowHarness(t, "a.txt")
	h.typeText("x")
	h.m.openProject(b)
	h.update(nil)
	if h.m.prompt == nil || h.m.root != h.dir {
		t.Fatal("should ask first")
	}
	h.typeText("c")
	h.update(nil)
	if h.m.root != h.dir || h.m.doc().Buf.Text() != "xone\ntwo\nthree\n" {
		t.Fatal("cancel must stay")
	}
	h.m.openProject(b)
	h.typeText("s")
	if h.m.root != b || h.read("a.txt") != "xone\ntwo\nthree\n" {
		t.Fatalf("save and open: root %s, a.txt %q", h.m.root, h.read("a.txt"))
	}
}

func TestOpenProjectKeepsUnsavedChangesWithHotExit(t *testing.T) {
	h, b := windowHarness(t, "a.txt")
	h.cfg.HotExit = true
	h.clock.t = time.Now().Add(time.Hour) // backups newer than the file
	h.typeText("x")
	h.m.openProject(b)
	h.update(nil)
	if h.m.root != b {
		t.Fatal("hot exit switches without asking")
	}
	if h.read("a.txt") != "one\ntwo\nthree\n" {
		t.Fatal("the file must not be saved")
	}
	h.m.openProject(h.dir)
	h.update(nil)
	if d := h.m.doc(); d.Name() != "a.txt" || d.Buf.Text() != "xone\ntwo\nthree\n" || !d.Buf.Dirty() {
		t.Fatalf("unsaved changes not restored: %s %q", d.Name(), d.Buf.Text())
	}
}

func TestWindowDropsMessagesOfTheLeftProject(t *testing.T) {
	h, b := windowHarness(t)
	h.m.openProject(b)
	h.update(nil)
	h.m.openAt(filepath.Join(b, "b.txt"), 0, 0, false)
	os.WriteFile(filepath.Join(b, "b.txt"), []byte("changed\n"), 0o644)

	h.w.Update(stampedMsg{0, FilesChangedMsg{Paths: []string{filepath.Join(b, "b.txt")}}})
	if h.m.doc().Buf.Text() != "bee\n" {
		t.Fatal("a message of the old project reached the new one")
	}
	h.w.Update(stampedMsg{h.w.gen, FilesChangedMsg{Paths: []string{filepath.Join(b, "b.txt")}}})
	if h.m.doc().Buf.Text() != "changed\n" {
		t.Fatal("a message of the current project was dropped")
	}
	// Bubble Tea's own messages go back to the program.
	_, cmd := h.w.Update(stampedMsg{0, tea.QuitMsg{}})
	if cmd == nil {
		t.Fatal("QuitMsg dropped")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("QuitMsg not passed on")
	}
}

func TestOpenProjectRejectsFiles(t *testing.T) {
	h, _ := windowHarness(t)
	h.m.openProject(h.path("a.txt"))
	h.update(nil)
	if h.m.root != h.dir || !strings.Contains(h.m.Status(), "Not a folder") {
		t.Fatalf("root %s, status %q", h.m.root, h.m.Status())
	}
	h.m.openProject(h.dir)
	if !strings.Contains(h.m.Status(), "already open") {
		t.Fatalf("status %q", h.m.Status())
	}
}

func TestHomePaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := tildePath(filepath.Join(home, "code", "app")); got != "~/code/app" {
		t.Fatal(got)
	}
	if got := tildePath(home + "x"); got != home+"x" {
		t.Fatal(got)
	}
	if got := expandHome("~/code"); got != filepath.Join(home, "code") {
		t.Fatal(got)
	}
	os.MkdirAll(filepath.Join(home, "code"), 0o755)
	os.MkdirAll(filepath.Join(home, ".hidden"), 0o755)
	if got := folderItems("~/"); len(got) != 2 || got[1].Label != "code/" {
		t.Fatalf("hidden folders are left out: %+v", got)
	}
	if got := folderItems("~/.h"); len(got) != 1 || got[0].Label != ".hidden/" {
		t.Fatalf("unless asked for: %+v", got)
	}
}
