package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/config"
	"github.com/arif-rachim/ged/internal/lsp"
)

func TestApplyRuneEditsKeepsCursor(t *testing.T) {
	b := buffer.New("foo := 1\nbar(foo, foo)\n")
	b.SetCursor(buffer.Pos{Line: 1, Col: 10}, false) // inside the 2nd "foo" on line 1
	edits, err := lsp.ToRuneEdits([]lsp.TextEdit{
		{Range: lsp.Range{Start: lsp.Position{Line: 0, Character: 0}, End: lsp.Position{Line: 0, Character: 3}}, NewText: "longer"},
		{Range: lsp.Range{Start: lsp.Position{Line: 1, Character: 4}, End: lsp.Position{Line: 1, Character: 7}}, NewText: "longer"},
		{Range: lsp.Range{Start: lsp.Position{Line: 1, Character: 9}, End: lsp.Position{Line: 1, Character: 12}}, NewText: "longer"},
	}, lsp.UTF16, b.Line)
	if err != nil {
		t.Fatal(err)
	}
	applyRuneEdits(b, edits)
	if b.Text() != "longer := 1\nbar(longer, longer)\n" {
		t.Fatalf("text %q", b.Text())
	}
	if b.Cursor != (buffer.Pos{Line: 1, Col: 13}) {
		t.Fatalf("cursor %v", b.Cursor)
	}
	b.Undo()
	if b.Text() != "foo := 1\nbar(foo, foo)\n" {
		t.Fatalf("one undo step: %q", b.Text())
	}
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, e.Name()), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLSPRenameAcrossFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("integration")
	}
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skip("gopls not installed")
	}
	root := t.TempDir()
	copyDir(t, "../../testdata/go", root)
	cfg := config.Default()
	cfg.BackupDir = t.TempDir()
	m := New(Options{Root: root, Config: cfg, Files: []OpenRequest{{Path: filepath.Join(root, "main.go"), Line: 7, Col: 15}}})
	m.syncCmds = true
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	msgs := make(chan tea.Msg, 256)
	m.SetSender(func(msg tea.Msg) { msgs <- msg })
	defer m.shutdown()
	pump(t, m, msgs, "gopls ready", func() bool { return m.primary(m.Active()) != nil })

	drain := func() {
		for len(m.syncQueue) > 0 {
			q := m.syncQueue
			m.syncQueue = nil
			for _, x := range q {
				m.Update(x)
			}
		}
	}
	// gopls may still be loading the package: retry until the prompt opens.
	deadline := time.Now().Add(30 * time.Second)
	for m.prompt == nil && time.Now().Before(deadline) {
		m.Active().Buf.SetCursor(buffer.Pos{Line: 6, Col: 15}, false)
		m.Update(tea.KeyPressMsg{Code: tea.KeyF6, Mod: tea.ModShift})
		drain()
		if m.prompt == nil {
			time.Sleep(200 * time.Millisecond)
		}
	}
	if m.prompt == nil || m.prompt.input.String() != "GetUserByID" {
		t.Fatalf("no rename prompt (status %q)", m.Status())
	}
	m.prompt.input.Set("FindUser")
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	drain()
	if !strings.Contains(m.Status(), "5 occurrences in 2 files") {
		t.Fatalf("status %q", m.Status())
	}
	// gopls renames the doc comment too. main.go is open: changed in the buffer. user.go is not: changed on disk.
	if got := m.Active().Buf.LineString(6); !strings.Contains(got, "FindUser(42)") {
		t.Fatalf("main.go line %q", got)
	}
	data, _ := os.ReadFile(filepath.Join(root, "user.go"))
	if strings.Contains(string(data), "GetUserByID(") || strings.Count(string(data), "FindUser") != 4 {
		t.Fatalf("user.go:\n%s", data)
	}
	// One command undoes the whole rename.
	m.RunCommand("undo-replace-in-files")
	data, _ = os.ReadFile(filepath.Join(root, "user.go"))
	if !strings.Contains(string(data), "func GetUserByID(") || !strings.Contains(m.Active().Buf.LineString(6), "GetUserByID(42)") {
		t.Fatalf("undo: %s / %q", data, m.Active().Buf.LineString(6))
	}
}
