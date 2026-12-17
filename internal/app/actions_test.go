package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
)

// pickAction opens the actions at the cursor and runs the first whose title
// contains want.
func pickAction(t *testing.T, m *Model, drain func(), want string) {
	t.Helper()
	var seen []string
	defer func() { t.Logf("actions: %q, status %q", seen, m.Status()) }()
	retry(t, "action "+want, func() bool {
		m.closeMenu()
		m.RunCommand("show-actions")
		drain()
		if !m.menu.open {
			return false
		}
		seen = nil
		for i, it := range m.menu.items {
			seen = append(seen, it.label)
			if strings.Contains(it.label, want) {
				m.runMenuItem(i)
				drain()
				return true
			}
		}
		return false
	})
}

const goMain = `package main

type shape interface{ area() int }

type box struct{ w, h int }

func (b box) area() int { return b.w * b.h }

func add(first int, second string) int { return first }

func main() {
	x := 1 + 2
	_ = x
	var s shape = box{}
	_ = s
}
`

func TestGoplsActionsAndParameters(t *testing.T) {
	m, _, drain := serverModel(t, "go", "main.go", map[string]string{"go.mod": "module x\n\ngo 1.24\n", "main.go": goMain})
	b := m.Active().Buf

	// Go to implementation and to the type.
	b.SetCursor(buffer.Pos{Line: 2, Col: 6}, false)
	retry(t, "implementation", func() bool {
		m.RunCommand("goto-implementation")
		drain()
		return b.Cursor.Line == 4
	})
	b.SetCursor(buffer.Pos{Line: 14, Col: 5}, false)
	m.RunCommand("goto-type")
	drain()
	if b.Cursor.Line != 2 {
		t.Fatalf("type: %v", b.Cursor)
	}

	// Parameter info follows the cursor and closes after the call.
	b.SetCursor(buffer.Pos{Line: 14, Col: 6}, false)
	typeKeys(m, drain, "\n")
	m.RunCommand("newline")
	drain()
	typeKeys(m, drain, "add(")
	if s := m.lsp.sig; s == nil || s.label[s.start:s.end] != "first int" {
		t.Fatalf("signature %+v, status %q", s, m.Status())
	}
	if scr := strings.Join(m.Render(), "\n"); !strings.Contains(scr, "first int") {
		t.Fatal("not drawn")
	}
	typeKeys(m, drain, "1, ")
	if s := m.lsp.sig; s == nil || s.label[s.start:s.end] != "second string" {
		t.Fatalf("second parameter %+v", s)
	}
	typeKeys(m, drain, `"")`)
	if m.lsp.sig != nil {
		t.Fatalf("still open: %+v", m.lsp.sig)
	}

	// Extract a constant from a selection.
	b.SetCursor(buffer.Pos{Line: 11, Col: 6}, false)
	b.SetCursor(buffer.Pos{Line: 11, Col: 11}, true)
	pickAction(t, m, drain, "Extract constant")
	if !strings.Contains(b.Text(), "= 1 + 2\n") {
		t.Fatalf("extract: status %q\n%s", m.Status(), b.Text())
	}
	// Reformat with the server.
	b.Insert(buffer.Pos{Line: 1}, "var   y    =  2\n")
	m.RunCommand("reformat")
	drain()
	if !strings.Contains(b.Text(), "var y = 2\n") {
		t.Fatalf("reformat: status %q\n%s", m.Status(), b.Text())
	}
}

func TestTypeScriptQuickFixAddsImport(t *testing.T) {
	m, msgs, drain := serverModel(t, "typescript", "main.ts", map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"module":"esnext","moduleResolution":"bundler"},"include":["*.ts"]}`,
		"util.ts":       "export function formatMoney(n: number) { return n }\n",
		"main.ts":       "formatMoney(1);\n",
	})
	d := m.Active()
	d.Buf.SetCursor(buffer.Pos{Line: 0, Col: 14}, false) // same line, not on the name
	retry(t, "diagnostics", func() bool {
		for {
			select {
			case msg := <-msgs:
				m.Update(msg)
				drain()
				continue
			default:
			}
			break
		}
		m.RunCommand("show-actions")
		drain()
		return m.menu.open && strings.Contains(m.menu.items[0].label, "import")
	})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	drain()
	retry(t, "problem to go away", func() bool { m.Update(nil); drain(); return len(m.docDiags(d)) == 0 })
	if !strings.HasPrefix(d.Buf.Text(), `import { formatMoney } from "./util";`) {
		t.Fatalf("status %q\n%s", m.Status(), d.Buf.Text())
	}
}
