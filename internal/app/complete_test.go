package app

import (
	"encoding/json"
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

// openComp fakes a server answer for the word left of the cursor.
func openComp(h *harness, items ...lsp.CompletionItem) {
	d := h.m.doc()
	cur := d.Buf.Cursor
	h.m.lsp.compSeq++
	h.update(lspCompletionMsg{seq: h.m.lsp.compSeq, doc: d, line: cur.Line, start: wordStart(d.Buf.Line(cur.Line), cur.Col), enc: lsp.UTF16, items: items})
}

func TestCompletionFilterAndTabAccept(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": ""}, "a.txt")
	h.typeText("x := fo")
	openComp(h,
		lsp.CompletionItem{Label: "bar"},
		lsp.CompletionItem{Label: "format", Kind: 3},
		lsp.CompletionItem{Label: "foo", Kind: 6, Detail: "int"},
	)
	c := h.m.lsp.comp
	if c == nil || len(c.shown) != 2 {
		t.Fatalf("popup: %+v", c)
	}
	if got := c.items[c.shown[0]].Label; got != "foo" {
		t.Fatalf("first %q", got)
	}
	screen := strings.Join(h.m.Render(), "\n")
	if !strings.Contains(screen, "format") || !strings.Contains(screen, "func") {
		t.Fatalf("popup not drawn:\n%s", screen)
	}
	h.typeText("r") // "for" narrows to format
	if c = h.m.lsp.comp; c == nil || len(c.shown) != 1 {
		t.Fatalf("after r: %+v", c)
	}
	h.key(tea.KeyTab, 0)
	if got := h.m.doc().Buf.Text(); got != "x := format" {
		t.Fatalf("text %q", got)
	}
	if h.m.lsp.comp != nil {
		t.Fatal("popup still open")
	}
	// Undo removes the completion in one step.
	h.ctrl('z')
	if got := h.m.doc().Buf.Text(); got != "x := for" {
		t.Fatalf("undo %q", got)
	}
}

func TestCompletionKeysAndTextEdit(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": ""}, "a.txt")
	h.typeText("a.pr")
	te, _ := json.Marshal(map[string]any{
		"range":   lsp.Range{Start: lsp.Position{Line: 0, Character: 2}, End: lsp.Position{Line: 0, Character: 4}},
		"newText": "Println(${1:x})",
	})
	openComp(h,
		lsp.CompletionItem{Label: "Print", SortText: "1"},
		lsp.CompletionItem{Label: "Println", SortText: "2", InsertTextFormat: 2, TextEdit: te},
	)
	h.key(tea.KeyDown, 0)
	h.typeText("i") // narrowing keeps both, selection resets
	h.key(tea.KeyDown, 0)
	h.key(tea.KeyTab, 0)
	if got := h.m.doc().Buf.Text(); got != "a.Println(x)" {
		t.Fatalf("text %q", got)
	}
	// Esc closes; Tab then indents as usual.
	h.typeText(" pr")
	openComp(h, lsp.CompletionItem{Label: "Print"})
	h.key(tea.KeyEscape, 0)
	if h.m.lsp.comp != nil {
		t.Fatal("esc did not close")
	}
	// Moving the cursor closes the popup.
	openComp(h, lsp.CompletionItem{Label: "Print"})
	h.key(tea.KeyLeft, 0)
	if h.m.lsp.comp != nil {
		t.Fatal("left did not close")
	}
	// Backspace past the word start closes.
	h.key(tea.KeyRight, 0)
	openComp(h, lsp.CompletionItem{Label: "Print"})
	h.key(tea.KeyBackspace, 0)
	if h.m.lsp.comp == nil {
		t.Fatal("backspace inside word should keep the popup")
	}
	h.key(tea.KeyBackspace, 0)
	h.key(tea.KeyBackspace, 0)
	if h.m.lsp.comp != nil {
		t.Fatal("backspace past word start should close")
	}
}

func TestCompletionStaleResultDropped(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": ""}, "a.txt")
	h.typeText("fo")
	d := h.m.doc()
	h.update(lspCompletionMsg{seq: h.m.lsp.compSeq - 1, doc: d, line: 0, start: 0, items: []lsp.CompletionItem{{Label: "foo"}}})
	if h.m.lsp.comp != nil {
		t.Fatal("stale result shown")
	}
}

func TestLSPCompletionGopls(t *testing.T) {
	if testing.Short() {
		t.Skip("integration")
	}
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skip("gopls not installed")
	}
	root, _ := filepath.Abs("../../testdata/go")
	cfg := config.Default()
	cfg.BackupDir = t.TempDir()
	m := New(Options{Root: root, Config: cfg, Files: []OpenRequest{{Path: filepath.Join(root, "main.go"), Line: 7, Col: 1}}})
	m.syncCmds = true
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	msgs := make(chan tea.Msg, 256)
	m.SetSender(func(msg tea.Msg) { msgs <- msg })
	defer m.shutdown()
	pump(t, m, msgs, "gopls ready", func() bool { return m.completionClient(m.Active()) != nil })
	b := m.Active().Buf
	b.SetCursor(buffer.Pos{Line: 6, Col: 1}, false)
	for _, r := range "fmt.Sprin" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	deadline := time.Now().Add(30 * time.Second)
	for m.lsp.comp == nil && time.Now().Before(deadline) {
		m.RunCommand("complete")
		for len(m.syncQueue) > 0 {
			q := m.syncQueue
			m.syncQueue = nil
			for _, x := range q {
				m.Update(x)
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	if m.lsp.comp == nil {
		t.Fatal("no completion popup")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	got := string(b.Line(6))
	if !strings.HasPrefix(strings.TrimSpace(got), "fmt.Sprint") {
		t.Fatalf("line %q", got)
	}
}
