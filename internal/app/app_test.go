package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/config"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

type harness struct {
	t     *testing.T
	m     *Model
	dir   string
	clock *fakeClock
	cfg   *config.Config
	// w, when set, receives the messages and m follows its Model.
	w *Window
}

func newHarness(t *testing.T, files map[string]string, open ...string) *harness {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Default()
	cfg.BackupDir = t.TempDir()
	cfg.ProjectTree = false // tests that need the tree open it
	h := &harness{t: t, dir: dir, clock: &fakeClock{t: time.Unix(1_700_000_000, 0)}, cfg: cfg}
	h.m = h.newModel(open...)
	return h
}

func (h *harness) newModel(open ...string) *Model {
	var reqs []OpenRequest
	for _, o := range open {
		reqs = append(reqs, OpenRequest{Path: filepath.Join(h.dir, o)})
	}
	m := New(Options{Root: h.dir, Config: h.cfg, Files: reqs, NoServices: true, Now: h.clock.now})
	m.syncCmds = true
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m
}

// update sends msg and then every message produced by its commands.
func (h *harness) update(msg tea.Msg) {
	h.send(msg)
	for len(h.m.syncQueue) > 0 {
		q := h.m.syncQueue
		h.m.syncQueue = nil
		for _, x := range q {
			h.send(x)
		}
	}
}

func (h *harness) send(msg tea.Msg) {
	if h.w == nil {
		h.m.Update(msg)
		return
	}
	h.w.Update(msg)
	h.m = h.w.Model()
}

func (h *harness) path(name string) string { return filepath.Join(h.dir, name) }

func (h *harness) read(name string) string {
	b, err := os.ReadFile(h.path(name))
	if err != nil {
		return "<" + err.Error() + ">"
	}
	return string(b)
}

func (h *harness) write(name, content string) {
	// Make sure mtime moves even on coarse file systems.
	p := h.path(name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		h.t.Fatal(err)
	}
	future := time.Now().Add(time.Duration(len(content)%7+1) * time.Second)
	os.Chtimes(p, future, future)
}

func (h *harness) typeText(s string) {
	for _, r := range s {
		h.update(tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
	}
}

func (h *harness) key(code rune, mod tea.KeyMod) {
	h.update(tea.KeyPressMsg(tea.Key{Code: code, Mod: mod}))
}

func (h *harness) ctrl(r rune) { h.key(r, tea.ModCtrl) }

func (h *harness) changed(names ...string) {
	var ps []string
	for _, n := range names {
		ps = append(ps, h.path(n))
	}
	h.m.Update(FilesChangedMsg{Paths: ps})
}

func TestTypingUndoSave(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "hello\n"}, "a.txt")
	h.key(tea.KeyEnd, 0)
	h.typeText(" world")
	if got := h.m.Active().Buf.Text(); got != "hello world\n" {
		t.Fatalf("text %q", got)
	}
	h.ctrl('z')
	if got := h.m.Active().Buf.Text(); got != "hello\n" {
		t.Fatalf("after undo %q", got)
	}
	h.key('z', tea.ModCtrl|tea.ModShift)
	h.ctrl('s')
	if h.read("a.txt") != "hello world\n" {
		t.Fatalf("disk %q", h.read("a.txt"))
	}
	if h.m.Active().Buf.Dirty() {
		t.Fatal("dirty after save")
	}
}

func TestExternalWriteReloadsCleanBuffer(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "one\ntwo\nthree\n"}, "a.go")
	h.m.Active().Buf.SetCursor(posOf(2, 3), false)
	h.write("a.go", "one\nTWO\n")
	h.changed("a.go")
	d := h.m.Active()
	if d.Buf.Text() != "one\nTWO\n" {
		t.Fatalf("not reloaded: %q", d.Buf.Text())
	}
	if d.Buf.Cursor.Line != 2 || d.Buf.Cursor.Col != 0 {
		t.Fatalf("cursor not clamped: %v", d.Buf.Cursor)
	}
	if !strings.Contains(h.m.Status(), "Reloaded: changed on disk") {
		t.Fatalf("status %q", h.m.Status())
	}
	if d.Buf.Dirty() {
		t.Fatal("reloaded buffer is dirty")
	}
	h.ctrl('z') // reload is one undo step
	if d.Buf.Text() != "one\ntwo\nthree\n" {
		t.Fatalf("undo reload: %q", d.Buf.Text())
	}
}

func TestDirtyBufferGetsBannerNeverOverwritten(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "orig\n"}, "a.go")
	h.typeText("mine ")
	h.write("a.go", "theirs\n")
	h.changed("a.go")
	d := h.m.Active()
	if d.Banner != bannerExternal {
		t.Fatal("no banner")
	}
	if d.Buf.Text() != "mine orig\n" {
		t.Fatalf("buffer overwritten: %q", d.Buf.Text())
	}
	// Losing focus must not autosave over the disk version.
	h.m.Update(tea.BlurMsg{})
	if h.read("a.go") != "theirs\n" {
		t.Fatalf("disk overwritten: %q", h.read("a.go"))
	}
	// Keep mine -> conflict; saving asks first.
	h.typeText("k")
	if d.Banner != bannerNone || !d.Conflict {
		t.Fatalf("keep: banner=%v conflict=%v", d.Banner, d.Conflict)
	}
	h.m.Update(tea.BlurMsg{})
	if h.read("a.go") != "theirs\n" {
		t.Fatal("conflicted buffer was autosaved")
	}
	h.ctrl('s')
	if h.m.prompt == nil {
		t.Fatal("no overwrite confirmation")
	}
	h.typeText("y")
	if h.read("a.go") != "mine orig\n" {
		t.Fatalf("save after confirm: %q", h.read("a.go"))
	}
}

func TestBannerReloadDiscardsMine(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "orig\n"}, "a.go")
	h.typeText("x")
	h.write("a.go", "theirs\n")
	h.changed("a.go")
	h.typeText("r")
	d := h.m.Active()
	if d.Buf.Text() != "theirs\n" || d.Buf.Dirty() || d.Banner != bannerNone {
		t.Fatalf("reload: %q dirty=%v", d.Buf.Text(), d.Buf.Dirty())
	}
}

func TestOwnSaveDoesNotReload(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "a\n"}, "a.go")
	h.typeText("b")
	h.ctrl('s')
	h.m.setStatus("")
	h.changed("a.go")
	if h.m.Status() != "" {
		t.Fatalf("own save triggered: %q", h.m.Status())
	}
	h.ctrl('z')
	if h.m.Active().Buf.Text() != "a\n" {
		t.Fatal("history lost: own save was treated as reload")
	}
}

func TestTouchOnlyIgnored(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "a\n"}, "a.go")
	future := time.Now().Add(time.Hour)
	os.Chtimes(h.path("a.go"), future, future)
	h.changed("a.go")
	if h.m.Status() != "" || h.m.Active().Buf.CanUndo() {
		t.Fatalf("touch reloaded: %q", h.m.Status())
	}
}

func TestDeletedOnDiskRecreatedOnSave(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "a\n"}, "a.go")
	os.Remove(h.path("a.go"))
	h.changed("a.go")
	d := h.m.Active()
	if !d.Deleted || d.Buf.Text() != "a\n" {
		t.Fatalf("deleted=%v text=%q", d.Deleted, d.Buf.Text())
	}
	h.ctrl('s')
	if h.read("a.go") != "a\n" || d.Deleted {
		t.Fatal("not recreated")
	}
}

func TestBatchSummary(t *testing.T) {
	files := map[string]string{}
	var names []string
	for i := 0; i < 50; i++ {
		n := "f" + itoa(i) + ".txt"
		files[n] = "v1\n"
		names = append(names, n)
	}
	h := newHarness(t, files, names...)
	// One of them is dirty -> conflict.
	h.typeText("dirty")
	for _, n := range names {
		h.write(n, "v2\n")
	}
	h.changed(names...)
	if got := h.m.Status(); got != "Reloaded 49 files, 1 conflict" {
		t.Fatalf("status %q", got)
	}
}

func TestAutosaveModes(t *testing.T) {
	t.Run("focus lost", func(t *testing.T) {
		h := newHarness(t, map[string]string{"a.go": "a\n"}, "a.go")
		h.typeText("x")
		h.m.Update(tea.BlurMsg{})
		if h.read("a.go") != "xa\n" {
			t.Fatalf("not saved: %q", h.read("a.go"))
		}
	})
	t.Run("off", func(t *testing.T) {
		h := newHarness(t, map[string]string{"a.go": "a\n"}, "a.go")
		h.cfg.Autosave.Off = true
		h.typeText("x")
		h.m.Update(tea.BlurMsg{})
		h.ctrl(tea.KeyPgDown)
		if h.read("a.go") != "a\n" {
			t.Fatal("saved while off")
		}
	})
	t.Run("on switch", func(t *testing.T) {
		h := newHarness(t, map[string]string{"a.go": "a\n", "b.go": "b\n"}, "a.go", "b.go")
		h.m.switchTo(0)
		h.typeText("x")
		h.ctrl(tea.KeyPgDown) // next tab
		if h.m.Active().Name() != "b.go" || h.read("a.go") != "xa\n" {
			t.Fatalf("switch save: active=%s disk=%q", h.m.Active().Name(), h.read("a.go"))
		}
	})
	t.Run("after delay", func(t *testing.T) {
		h := newHarness(t, map[string]string{"a.go": "a\n"}, "a.go")
		h.cfg.Autosave.AfterDelay = true
		h.cfg.Autosave.DelayMS = 1000
		h.typeText("x")
		h.clock.t = h.clock.t.Add(500 * time.Millisecond)
		h.m.Update(tickMsg(h.clock.t))
		if h.read("a.go") != "a\n" {
			t.Fatal("saved too early")
		}
		h.clock.t = h.clock.t.Add(600 * time.Millisecond)
		h.m.Update(tickMsg(h.clock.t))
		if h.read("a.go") != "xa\n" {
			t.Fatal("not saved after delay")
		}
	})
	t.Run("exclusions", func(t *testing.T) {
		h := newHarness(t, map[string]string{"a.lock": "a\n", "ro.txt": "r\n"}, "a.lock", "ro.txt")
		h.cfg.Autosave.Exclude = []string{"*.lock"}
		h.m.switchTo(0)
		h.typeText("x")
		h.m.Update(tea.BlurMsg{})
		if h.read("a.lock") != "a\n" {
			t.Fatal("excluded file autosaved")
		}
		ro := h.m.Docs()[1]
		ro.ReadOnly = true
		ro.Buf.Insert(posOf(0, 0), "y")
		h.m.Update(tea.BlurMsg{})
		if h.read("ro.txt") != "r\n" {
			t.Fatal("read-only autosaved")
		}
		// Untitled buffers are never autosaved (and never crash).
		u := newUntitled()
		u.Buf.Insert(posOf(0, 0), "z")
		if h.m.canAutosave(u) {
			t.Fatal("untitled autosave")
		}
	})
}

func TestBackupRestoredAfterCrash(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "disk\n"}, "a.go")
	h.typeText("unsaved ")
	h.clock.t = time.Now().Add(time.Hour) // newer than the file's mtime
	h.m.Update(tickMsg(h.clock.t.Add(6 * time.Second)))
	// Simulated crash: the model is dropped without quitting.
	m2 := h.newModel("a.go")
	d := m2.Active()
	if d.Banner != bannerBackup {
		t.Fatal("no restore offer")
	}
	m2.Update(tea.KeyPressMsg(tea.Key{Code: 'r', Text: "r"}))
	if d.Buf.Text() != "unsaved disk\n" || !d.Buf.Dirty() {
		t.Fatalf("restore: %q dirty=%v", d.Buf.Text(), d.Buf.Dirty())
	}
	// Saving deletes the backup.
	m2.Update(tea.KeyPressMsg(tea.Key{Code: 's', Mod: tea.ModCtrl}))
	if e, _ := m2.files.backups.Read(h.path("a.go")); e != nil {
		t.Fatal("backup not deleted after save")
	}
}

func TestBackupDiscard(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "disk\n"}, "a.go")
	h.typeText("u")
	h.clock.t = time.Now().Add(time.Hour)
	h.m.Update(tickMsg(h.clock.t.Add(6 * time.Second)))
	m2 := h.newModel("a.go")
	m2.Update(tea.KeyPressMsg(tea.Key{Code: 'x', Text: "x"}))
	if m2.Active().Buf.Text() != "disk\n" {
		t.Fatal("discard changed buffer")
	}
	if e, _ := m2.files.backups.Read(h.path("a.go")); e != nil {
		t.Fatal("backup kept")
	}
}

func TestHotExit(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "disk\n"}, "a.go")
	h.cfg.HotExit = true
	h.clock.t = time.Now().Add(time.Hour)
	h.typeText("hot ")
	h.ctrl('q')
	if !h.m.quit {
		t.Fatal("hot exit should quit without asking")
	}
	m2 := h.newModel() // no args: reopen hot-exit buffers
	if len(m2.Docs()) != 1 || m2.Active().Buf.Text() != "hot disk\n" || !m2.Active().Buf.Dirty() {
		t.Fatalf("hot exit restore: %d docs, %q", len(m2.Docs()), m2.Active().Buf.Text())
	}
}

func TestQuitAsksWhenDirty(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "a\n"}, "a.go")
	h.typeText("x")
	h.ctrl('q')
	if h.m.quit || h.m.prompt == nil {
		t.Fatal("quit without asking")
	}
	h.typeText("c")
	if h.m.quit {
		t.Fatal("cancel quit")
	}
	h.ctrl('q')
	h.typeText("s")
	if !h.m.quit || h.read("a.go") != "xa\n" {
		t.Fatal("save and quit")
	}
}

func TestWatcherDetectsAtomicRename(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "notes.txt")
	os.WriteFile(p, []byte("v1\n"), 0o644)
	cfg := config.Default()
	cfg.BackupDir = t.TempDir()
	m := New(Options{Root: dir, Config: cfg, Files: []OpenRequest{{Path: p}}})
	msgs := make(chan tea.Msg, 16)
	m.SetSender(func(msg tea.Msg) { msgs <- msg })
	defer m.shutdown()
	tmp := filepath.Join(dir, ".notes.tmp")
	os.WriteFile(tmp, []byte("v2\n"), 0o644)
	os.Rename(tmp, p)
	deadline := time.After(3 * time.Second)
	for {
		select {
		case msg := <-msgs:
			if fc, ok := msg.(FilesChangedMsg); ok {
				m.Update(fc)
				if m.Active().Buf.Text() == "v2\n" {
					return
				}
			}
		case <-deadline:
			t.Fatal("atomic rename not detected")
		}
	}
}
