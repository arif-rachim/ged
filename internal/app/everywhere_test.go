package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

var mixedProject = map[string]string{
	"web/user.ts":  "export function getUserById(id) {}\nexport class UserService {\n  findAll() {}\n}\n",
	"web/main.ts":  "import { getUserById } from './user';\ngetUserById(1);\n",
	"api/users.py": "def get_user_by_id(uid):\n    pass\n\nclass UserRepository:\n    def find_all(self):\n        pass\n",
	"svc/user.go":  "package svc\n\nfunc GetUserByID(id int) {}\n\ntype UserStore struct{}\n\nfunc (s *UserStore) FindAll() {}\n",
	"README.md":    "# Project\n\n## Install\n",
}

func labels(h *harness) []string {
	var out []string
	for _, it := range h.m.picker.list.Items {
		badge := it.Badge
		if badge == "" && it.Icon.Glyph != "" {
			badge = "F" // a file
		}
		out = append(out, badge+" "+it.Label)
	}
	return out
}

func TestSearchEverywhereSymbols(t *testing.T) {
	h := newHarness(t, mixedProject, "web/main.ts")
	h.ctrl('t')
	if h.m.picker == nil {
		t.Fatal("no popup")
	}
	h.typeText("gUB")
	got := strings.Join(labels(h), "|")
	for _, want := range []string{"ƒ getUserById", "ƒ get_user_by_id", "ƒ GetUserByID"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s in %s", want, got)
		}
	}
	// Current language (TypeScript) ranks first.
	if labels(h)[0] != "ƒ getUserById" {
		t.Fatalf("first = %s", labels(h)[0])
	}
	h.enter()
	d := h.m.Active()
	if d.Name() != "user.ts" || d.Buf.Selection().Start != posOf(0, 16) {
		t.Fatalf("jumped to %s %v", d.Name(), d.Buf.Selection())
	}
}

func TestSearchEverywherePrefixes(t *testing.T) {
	h := newHarness(t, mixedProject, "svc/user.go")
	h.ctrl('t')
	h.typeText("US.find")
	if l := labels(h); len(l) == 0 || l[0] != "m UserStore.FindAll" {
		t.Fatalf("US.find: %v", l)
	}
	h.escape()
	h.key('a', tea.ModAlt) // command palette
	h.typeText("save")
	if l := labels(h); len(l) == 0 || !strings.HasPrefix(l[0], "> Save") {
		t.Fatalf("actions: %v", l)
	}
	h.escape()
	h.ctrl('t')
	h.typeText("@find")
	if l := labels(h); len(l) != 1 || !strings.Contains(l[0], "FindAll") {
		t.Fatalf("@ scope: %v", l)
	}
	h.escape()
	h.ctrl('t')
	h.typeText("/readme")
	if l := labels(h); len(l) == 0 || l[0] != "F README.md" {
		t.Fatalf("files: %v", l)
	}
	h.escape()
	h.ctrl('n') // go to class
	h.typeText("user")
	for _, l := range labels(h) {
		if !strings.HasPrefix(l, "C ") && !strings.HasPrefix(l, "I ") && !strings.HasPrefix(l, "T ") {
			t.Fatalf("class tab shows %s", l)
		}
	}
	h.escape()
	h.ctrl('t')
	h.typeText(":3")
	h.enter()
	if h.m.Active().Buf.Cursor.Line != 2 {
		t.Fatalf(": go to line %v", h.m.Active().Buf.Cursor)
	}
}

func TestSearchEverywhereRecents(t *testing.T) {
	h := newHarness(t, mixedProject, "web/main.ts", "svc/user.go")
	h.ctrl('t')
	l := labels(h)
	if len(l) < 2 || l[0] != "F svc/user.go" {
		t.Fatalf("recent files first: %v", l)
	}
}

func TestFallbackDefinitionWithoutServer(t *testing.T) {
	h := newHarness(t, mixedProject, "web/main.ts")
	h.m.Active().Buf.SetCursor(posOf(1, 3), false)
	h.ctrl('b')
	d := h.m.Active()
	if d.Name() != "user.ts" || d.Buf.Cursor.Line != 0 {
		t.Fatalf("fallback definition: %s %v (%s)", d.Name(), d.Buf.Cursor, h.m.Status())
	}
}

func TestFileStructureFallback(t *testing.T) {
	h := newHarness(t, mixedProject, "api/users.py")
	h.key('o', tea.ModAlt)
	l := labels(h)
	if len(l) != 3 || l[0] != "ƒ get_user_by_id" || l[2] != "m find_all" {
		t.Fatalf("structure: %v", l)
	}
}
