package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/config"
	"github.com/arif-rachim/ged/internal/langs"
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

func TestCompletionEnter(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": ""}, "a.txt")
	text := func() string { return h.m.doc().Buf.Text() }
	h.typeText("fo")
	openComp(h, lsp.CompletionItem{Label: "format"})
	h.key(tea.KeyEnter, 0)
	if text() != "format" {
		t.Fatalf("enter: %q", text())
	}
	// A complete word: Enter is a new line, even with longer matches.
	openComp(h, lsp.CompletionItem{Label: "formatter", SortText: "1"}, lsp.CompletionItem{Label: "format", SortText: "2"})
	if h.m.lsp.comp == nil {
		t.Fatal("no popup")
	}
	h.key(tea.KeyEnter, 0)
	if text() != "format\n" || h.m.lsp.comp != nil {
		t.Fatalf("complete word: %q", text())
	}
	// A list opened by a space does not take Enter unless an entry is chosen.
	space := func() {
		h.m.lsp.compSeq++
		cur := h.m.doc().Buf.Cursor
		h.update(lspCompletionMsg{seq: h.m.lsp.compSeq, doc: h.m.doc(), line: cur.Line, start: cur.Col, trigger: " ", items: []lsp.CompletionItem{{Label: "one"}, {Label: "two"}}})
	}
	space()
	h.key(tea.KeyEnter, 0)
	if text() != "format\n\n" {
		t.Fatalf("after space: %q", text())
	}
	space()
	h.key(tea.KeyDown, 0)
	h.key(tea.KeyEnter, 0)
	if text() != "format\n\ntwo" {
		t.Fatalf("chosen: %q", text())
	}
}

func TestCompletionAddsImport(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "first\n"}, "a.txt")
	d := h.m.doc()
	imp := func(line int) []lsp.TextEdit {
		p := lsp.Position{Line: line}
		return []lsp.TextEdit{{Range: lsp.Range{Start: p, End: p}, NewText: "import x\n"}}
	}
	d.Buf.SetCursor(buffer.Pos{Line: 1}, false)
	h.typeText("fo")
	openComp(h, lsp.CompletionItem{Label: "foo", AdditionalTextEdits: imp(0)})
	h.key(tea.KeyEnter, 0)
	h.typeText("!")
	if got := d.Buf.Text(); got != "import x\nfirst\nfoo!" {
		t.Fatalf("got %q", got)
	}
	// A late answer is dropped when the text above changed meanwhile.
	before := "import x\nfirst\n"
	d.Buf.Insert(buffer.Pos{}, "new\n")
	now := d.Buf.Text()
	h.update(lspImportMsg{doc: d, before: before, edits: imp(1), enc: lsp.UTF16})
	if d.Buf.Text() != now || !strings.Contains(h.m.Status(), "not added") {
		t.Fatalf("got %q, status %q", d.Buf.Text(), h.m.Status())
	}
}

func TestCompletionFromOpenFiles(t *testing.T) {
	h := newHarness(t, map[string]string{
		"a.ts": "const userName = 1 // userComment\nconst s = 'userString'\n\n",
		"b.ts": "export const userOther = 2\n", "c.py": "user_python = 1\n",
	}, "b.ts", "c.py", "a.ts")
	shown := func() string {
		var out []string
		if c := h.m.lsp.comp; c != nil {
			for _, i := range c.shown {
				out = append(out, c.items[i].Label)
			}
		}
		return strings.Join(out, " ")
	}
	h.m.doc().Buf.SetCursor(buffer.Pos{Line: 2}, false)
	h.typeText("u")
	if got := shown(); got != "" {
		t.Fatalf("after one letter: %q", got)
	}
	h.typeText("s")
	if got := shown(); got != "userName userOther" {
		t.Fatalf("got %q", got)
	}
	// The popup has a border and takes clicks.
	scr := h.m.Render()
	box := h.m.lsp.comp.box
	if !strings.Contains(scr[box.y], "╭") || !strings.Contains(scr[box.y+box.h-1], "╰") {
		t.Fatalf("no border: %q", scr[box.y])
	}
	h.clickAt(box.x+3, box.listY+1, 0)
	if got := string(h.m.doc().Buf.Line(2)); got != "userOther" {
		t.Fatalf("click gave %q", got)
	}
	h.typeText(" // us")
	if got := shown(); got != "" {
		t.Fatalf("in a comment: %q", got)
	}
	h.m.RunCommand("complete")
	if got := shown(); got == "" {
		t.Fatal("Ctrl+Space in a comment shows nothing")
	}
}

// The popup stays on screen with the cursor anywhere.
func TestCompletionPopupFits(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": strings.Repeat("\n", 40)}, "a.txt")
	var items []lsp.CompletionItem
	for _, r := range "abcdefghijklmnop" {
		items = append(items, lsp.CompletionItem{Label: "x" + string(r)})
	}
	for _, height := range []int{30, 14, 9, 6} {
		h.update(tea.WindowSizeMsg{Width: 60, Height: height})
		for line := 0; line < 30; line++ {
			h.m.doc().Buf.SetCursor(buffer.Pos{Line: line}, false)
			openComp(h, items...)
			h.key(tea.KeyUp, 0) // the last one
			scr := h.m.Render()
			if len(scr) != height {
				t.Fatalf("%d rows at height %d", len(scr), height)
			}
			if b := h.m.lsp.comp.box; b.h > 0 && (b.y < 1 || b.y+b.h > height-1 || !strings.Contains(scr[b.listY+b.listH-1], "xp")) {
				t.Fatalf("height %d line %d: box %+v", height, line, b)
			}
			h.key(tea.KeyEscape, 0)
		}
	}
}

// serverModel opens file of a new project with a real language server.
// drain handles every message that is waiting.
func serverModel(t *testing.T, srv, file string, files map[string]string) (m *Model, msgs chan tea.Msg, drain func()) {
	t.Helper()
	if testing.Short() {
		t.Skip("integration")
	}
	if _, ok := langs.Specs(nil)[srv].Resolve(); !ok {
		t.Skip(srv + " server not installed")
	}
	root := t.TempDir()
	for n, s := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(root, n)), 0o755)
		if err := os.WriteFile(filepath.Join(root, n), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return serverModelIn(t, srv, root, file)
}

// serverModelIn opens file of the project in root with a real server.
func serverModelIn(t *testing.T, srv, root, file string) (m *Model, msgs chan tea.Msg, drain func()) {
	t.Helper()
	cfg := config.Default()
	cfg.BackupDir = t.TempDir()
	m = New(Options{Root: root, Config: cfg, Files: []OpenRequest{{Path: filepath.Join(root, file)}}})
	m.syncCmds = true
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	msgs = make(chan tea.Msg, 256)
	m.SetSender(func(msg tea.Msg) { msgs <- msg })
	t.Cleanup(m.shutdown)
	drain = func() {
		for len(m.syncQueue) > 0 {
			q := m.syncQueue[0]
			m.syncQueue = m.syncQueue[1:]
			m.Update(q)
		}
	}
	pump(t, m, msgs, srv+" ready", func() bool { return m.primary(m.Active()) != nil })
	return m, msgs, drain
}

func typeKeys(m *Model, drain func(), text string) {
	for _, r := range text {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		drain()
	}
}

// retry runs try until it is true: servers may still be loading.
func retry(t *testing.T, what string, try func() bool) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if try() {
			return
		}
	}
	t.Fatal("timed out: " + what)
}

// autoImport types word at the end of file and accepts what a real server
// suggests from module.
func autoImport(t *testing.T, srv, file, word, module string, files map[string]string) string {
	t.Helper()
	m, _, drain := serverModel(t, srv, file, files)
	b := m.Active().Buf
	b.SetCursor(b.End(), false)
	typeKeys(m, drain, word)
	retry(t, "suggestion from "+module, func() bool {
		m.RunCommand("complete")
		drain()
		p := m.lsp.comp
		if p == nil {
			return false
		}
		for k, i := range p.shown {
			if strings.Contains(p.items[i].Info(), module) {
				p.sel = k
				m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
				drain()
				return true
			}
		}
		return false
	})
	return b.Text()
}

func TestAutoImportTypeScript(t *testing.T) {
	got := autoImport(t, "typescript", "main.ts", "formatMon", "./util", map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"module":"esnext","moduleResolution":"bundler"},"include":["*.ts"]}`,
		"util.ts":       "export function formatMoney(n: number) { return n }\n", "main.ts": "const a = 1\n",
	})
	if !strings.HasPrefix(got, `import { formatMoney } from "./util";`) || !strings.HasSuffix(got, "const a = 1\nformatMoney") {
		t.Fatalf("got %q", got)
	}
}

func TestAutoImportPython(t *testing.T) {
	got := autoImport(t, "python", "main.py", "format_mon", "util", map[string]string{
		"util.py": "def format_money(n):\n    return n\n", "main.py": "a = 1\n",
	})
	if !strings.HasPrefix(got, "from util import format_money\n") || !strings.HasSuffix(got, "a = 1\nformat_money") {
		t.Fatalf("got %q", got)
	}
}
