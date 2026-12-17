package app

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/config"
)

// pump delivers messages from background services until cond holds.
func pump(t *testing.T, m *Model, msgs chan tea.Msg, what string, cond func() bool) {
	t.Helper()
	deadline := time.After(60 * time.Second)
	for !cond() {
		select {
		case msg := <-msgs:
			m.Update(msg)
			for len(m.syncQueue) > 0 {
				q := m.syncQueue
				m.syncQueue = nil
				for _, x := range q {
					m.Update(x)
				}
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %s (status %q)", what, m.Status())
		}
	}
}

func TestLSPGoToDefinitionAndUsages(t *testing.T) {
	if testing.Short() {
		t.Skip("integration")
	}
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skip("gopls not installed")
	}
	root, _ := filepath.Abs("../../testdata/go")
	cfg := config.Default()
	cfg.BackupDir = t.TempDir()
	m := New(Options{Root: root, Config: cfg, Files: []OpenRequest{{Path: filepath.Join(root, "main.go"), Line: 7, Col: 15}}})
	m.syncCmds = true
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	msgs := make(chan tea.Msg, 256)
	m.SetSender(func(msg tea.Msg) { msgs <- msg })
	defer m.shutdown()
	pump(t, m, msgs, "gopls ready", func() bool { return m.primary(m.Active()) != nil })
	if !strings.Contains(m.lspStatus(m.Active()), "gopls") {
		t.Fatalf("status %q", m.lspStatus(m.Active()))
	}
	// Retry: gopls may still be loading the package.
	deadline := time.Now().Add(30 * time.Second)
	for m.Active().Name() != "user.go" && time.Now().Before(deadline) {
		m.Active().Buf.SetCursor(buffer.Pos{Line: 6, Col: 15}, false)
		m.RunCommand("goto-definition")
		for _, q := range m.syncQueue {
			m.Update(q)
		}
		m.syncQueue = nil
		time.Sleep(200 * time.Millisecond)
	}
	d := m.Active()
	if d.Name() != "user.go" || d.Buf.Cursor.Line != 6 {
		t.Fatalf("definition went to %s:%v", d.Name(), d.Buf.Cursor)
	}
	// Find usages of GetUserByID from its declaration.
	m.RunCommand("find-usages")
	for len(m.syncQueue) > 0 { // an answer may lead to more work
		q := m.syncQueue[0]
		m.syncQueue = m.syncQueue[1:]
		m.Update(q)
	}
	if m.panel == nil || !strings.Contains(m.panel.info, "3 usages in 2 files") {
		info := ""
		if m.panel != nil {
			info = m.panel.info
		}
		t.Fatalf("usages panel: %q", info)
	}
	// Back returns to main.go.
	m.RunCommand("nav-back")
	if m.Active().Name() != "main.go" {
		t.Fatalf("back to %s", m.Active().Name())
	}
	// Editing sends didChange; a type error must then show as a diagnostic.
	b := m.Active().Buf
	b.BeginGroup("")
	b.Insert(buffer.Pos{Line: 5, Col: 0}, "\tvar x int = \"oops\"\n")
	b.Checkpoint()
	m.Update(lspFlushMsg{})
	pump(t, m, msgs, "diagnostic", func() bool { return m.gutterFor(m.Active())[5].Char == '●' })
}
