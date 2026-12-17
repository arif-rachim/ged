package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func shortcutRows(h *harness) map[string]string {
	out := map[string]string{}
	for _, it := range h.m.picker.list.Items {
		if !it.Header {
			out[it.Label] = it.Right
		}
	}
	return out
}

func shortcutHeaders(h *harness) []string {
	var out []string
	for _, it := range h.m.picker.list.Items {
		if it.Header {
			out = append(out, it.Label)
		}
	}
	return out
}

func TestShortcutHelpListsAllKeys(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "one\ntwo\n"}, "a.txt")
	h.key(tea.KeyF1, 0)
	if h.m.picker == nil || h.m.picker.title != "Keyboard shortcuts" {
		t.Fatal("F1 did not open the shortcut help")
	}
	rows := shortcutRows(h)
	if got := rows["Find in files"]; got != "Alt+F, Ctrl+Shift+F" {
		t.Fatalf("find in files keys = %q", got)
	}
	if got := rows["Search Everywhere"]; !strings.Contains(got, "Shift Shift") {
		t.Fatalf("search everywhere keys = %q", got)
	}
	if _, ok := rows["Match case (find prompts)"]; !ok {
		t.Fatal("prompt keys missing")
	}
	heads := strings.Join(shortcutHeaders(h), "|")
	if heads != "File and tabs|Editing|Cursor and selection|Search|Navigation|Code intelligence|Run|Git|Tool windows|Help|Inside prompts and popups" {
		t.Fatalf("sections = %s", heads)
	}
	// Every bound command is listed somewhere.
	for _, cmd := range h.m.keys.Bindings() {
		c, _ := h.m.cmds.Get(cmd)
		if _, ok := rows[c.Title]; !ok {
			t.Fatalf("bound command %s (%s) not listed", cmd, c.Title)
		}
	}
	h.escape()
	if h.m.picker != nil {
		t.Fatal("Esc did not close")
	}
}

func TestShortcutHelpFilterAndRun(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "one\ntwo\n"}, "a.txt")
	h.key('k', tea.ModAlt)
	if h.m.picker == nil {
		t.Fatal("Alt+K did not open the shortcut help")
	}
	// Search by key.
	h.typeText("ctrl+g")
	rows := shortcutRows(h)
	if _, ok := rows["Go to line[:column]"]; !ok || len(rows) != 1 {
		t.Fatalf("filter by key: %v", rows)
	}
	// Enter runs the command.
	h.enter()
	if h.m.picker != nil || h.m.prompt == nil {
		t.Fatal("Enter did not run go to line")
	}
}

func TestShortcutHelpFollowsConfig(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": "x\n"})
	h.cfg.Keys = map[string]string{"alt+g": "goto-line", "ctrl+g": "", "alt+z": "save-all"}
	h.m = h.newModel("a.txt")
	h.key(tea.KeyF1, 0)
	rows := shortcutRows(h)
	if got := rows["Go to line[:column]"]; got != "Alt+G" {
		t.Fatalf("rebound key = %q", got)
	}
	if got := rows["Save all"]; got != "Alt+Z" {
		t.Fatalf("save all = %q", got)
	}
	h.typeText("zzzqqq")
	if len(h.m.picker.list.Items) != 0 || h.m.picker.status != "No matches" {
		t.Fatal("expected no matches")
	}
}
