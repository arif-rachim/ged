package app

import (
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/arif-rachim/ged/internal/buffer"
)

func TestSetTextKeepsCursor(t *testing.T) {
	b := buffer.New("a\nfoo( 1,2 )\nb\nc\n")
	b.SetCursor(buffer.Pos{Line: 1, Col: 6}, false) // after "1"
	if !setText(b, "new\na\n  foo(1, 2)\nb\nc\n") {
		t.Fatal("no change")
	}
	if b.Text() != "new\na\n  foo(1, 2)\nb\nc\n" || b.Cursor != (buffer.Pos{Line: 2, Col: 7}) {
		t.Fatalf("%q %v", b.Text(), b.Cursor)
	}
	b.Undo()
	if b.Text() != "a\nfoo( 1,2 )\nb\nc\n" {
		t.Fatalf("undo: %q", b.Text())
	}
}

func TestSetTextRandom(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	gen := func() string {
		var l []string
		for i := r.Intn(7); i >= 0; i-- {
			l = append(l, []string{"", "a", "  b", "c d"}[r.Intn(4)])
		}
		return strings.Join(l, "\n")
	}
	for i := 0; i < 5000; i++ {
		from, to := gen(), gen()
		b := buffer.New(from)
		b.SetCursor(b.Clamp(buffer.Pos{Line: r.Intn(8), Col: r.Intn(4)}), false)
		setText(b, to)
		if b.Text() != to || b.Clamp(b.Cursor) != b.Cursor {
			t.Fatalf("%q -> %q gave %q, cursor %v", from, to, b.Text(), b.Cursor)
		}
	}
}

func fakeTool(t *testing.T, h *harness, name, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	p := h.path(filepath.Join("node_modules", ".bin", name))
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestReformatWithPrettier(t *testing.T) {
	h := newHarness(t, map[string]string{"src/a.ts": "let  a = 1\n"}, "src/a.ts")
	h.m.RunCommand("reformat")
	if !strings.Contains(h.m.Status(), "No formatter") {
		t.Fatalf("status %q", h.m.Status())
	}
	run := func(cmd string) {
		h.m.RunCommand(cmd)
		h.update(nil)
	}
	fakeTool(t, h, "prettier", `[ "$1" = --stdin-filepath ] || exit 3
sed 's/  */ /g; s/$/;/'
`)
	run("reformat")
	if got := h.m.doc().Buf.Text(); got != "let a = 1;\n" {
		t.Fatalf("got %q, status %q", got, h.m.Status())
	}
	if h.read("src/a.ts") != "let  a = 1\n" {
		t.Fatal("reformat saved the file")
	}
	// On save only when asked for.
	run("save")
	if h.read("src/a.ts") != "let a = 1;\n" {
		t.Fatalf("saved %q", h.read("src/a.ts"))
	}
	h.cfg.FormatOnSave, h.cfg.EslintOnSave = true, true
	fakeTool(t, h, "eslint", `printf '%s' '[{"output":"var  a = 1\n"}]'; exit 1`+"\n")
	run("save")
	if h.read("src/a.ts") != "var a = 1;\n" || h.m.doc().Buf.Dirty() {
		t.Fatalf("saved %q, status %q", h.read("src/a.ts"), h.m.Status())
	}
	// A syntax error must not stop the save or change the text.
	fakeTool(t, h, "prettier", "echo 'SyntaxError: oops (1:2)' >&2; exit 2\n")
	h.cfg.EslintOnSave = false
	h.typeText("x")
	run("save")
	if !strings.Contains(h.read("src/a.ts"), "x") || !strings.Contains(h.m.Status(), "oops") {
		t.Fatalf("saved %q, status %q", h.read("src/a.ts"), h.m.Status())
	}
}
