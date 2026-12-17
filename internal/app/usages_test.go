package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func (h *harness) panelText() string {
	var out []string
	for _, it := range h.m.panel.list.Items {
		if it.Header {
			out = append(out, "["+it.Label+" "+it.Detail+"]")
		} else {
			out = append(out, it.Label)
		}
	}
	return strings.Join(out, "\n")
}

var usageFiles = map[string]string{
	"api.ts": "export function getUser(id) {\n  return id\n}\n// getUser is great\nconst getUsers = 1\n",
	"app.tsx": "import { getUser } from './api'\n\nclass Page {\n  load() {\n    return getUser(1)\n  }\n}\n" +
		"function main() {\n  getUser(2)\n}\ngetUser(3)\n",
	"notes.md": "getUser\n",
	"x.py":     "getUser()\n",
}

func TestUsagesWithoutServer(t *testing.T) {
	h := newHarness(t, usageFiles, "api.ts")
	h.rightClick(gx+18, ty)
	h.choose("Find usages")
	got := h.panelText()
	want := "[app.tsx 4 usages]\n1:10  import { getUser } from './api'\n11:1  getUser(3)\n" +
		"[Page.load ]\n5:12  return getUser(1)\n[main ]\n9:3  getUser(2)"
	if got != want || !strings.Contains(h.m.panel.title, "text match") {
		t.Fatalf("%s\n%s", h.m.panel.title, got)
	}
	// Unsaved text wins over the disk.
	h.m.openAt(h.path("app.tsx"), 11, 1, false)
	h.escape() // from the panel to the editor
	h.typeText("getUser(4);")
	h.m.openAt(h.path("app.tsx"), 11, 3, false)
	h.key(tea.KeyF7, tea.ModAlt)
	if !strings.Contains(h.panelText(), "11:12") {
		t.Fatalf("unsaved usage missing:\n%s", h.panelText())
	}
}

func TestUsagesOnlyOfferedOnSymbols(t *testing.T) {
	h := newHarness(t, map[string]string{
		"a.go":  "package main\n\n// note here\nfunc run() { x := \"text\" }\n",
		"a.txt": "word\n",
	}, "a.go")
	offered := func(x, line int) bool {
		defer h.escape()
		return strings.Contains(strings.Join(h.rightClick(gx+x, ty+line), "|"), "Find usages")
	}
	if !offered(6, 3) || !offered(13, 3) {
		t.Error("function and variable should offer usages")
	}
	if offered(1, 3) || offered(4, 2) || offered(20, 3) {
		t.Error("keyword, comment and string should not")
	}
	h.m.openAt(h.path("a.txt"), 0, 0, false)
	if offered(1, 0) {
		t.Error("plain text should not")
	}
}
