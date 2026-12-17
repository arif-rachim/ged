package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func tabBar(h *harness) string { return ansi.Strip(h.m.Render()[1]) }

func activeName(h *harness) string { return h.m.Active().Name() }

func TestTabBarShowsOpenFilesActiveAndDirty(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "a\n", "b.go": "b\n", "c.go": "c\n"}, "a.go", "b.go", "c.go")
	bar := tabBar(h)
	for _, n := range []string{"a.go", "b.go", "c.go", "3/3"} {
		if !strings.Contains(bar, n) {
			t.Fatalf("tab bar %q lacks %q", bar, n)
		}
	}
	if strings.Contains(bar, "●") {
		t.Fatalf("clean files show a dirty dot: %q", bar)
	}
	h.typeText("x")
	if bar := tabBar(h); !strings.Contains(bar, "c.go ●") {
		t.Fatalf("dirty tab not marked: %q", bar)
	}
	// The active tab uses the active style.
	if !strings.Contains(h.m.Render()[1], h.m.theme.TabActive.SGR()+" c.go ") {
		t.Fatal("active tab not highlighted")
	}
}

func TestNewlyOpenedFileAddsTab(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "a\n", "b.go": "b\n"}, "a.go")
	if n := len(h.m.Docs()); n != 1 {
		t.Fatalf("docs %d", n)
	}
	h.m.openAt(h.path("b.go"), 0, 0, true)
	if n := len(h.m.Docs()); n != 2 || activeName(h) != "b.go" {
		t.Fatalf("docs %d active %s", n, activeName(h))
	}
	// Opening an already open file switches to it instead of adding a tab.
	h.m.openAt(h.path("a.go"), 0, 0, true)
	if n := len(h.m.Docs()); n != 2 || activeName(h) != "a.go" {
		t.Fatalf("docs %d active %s", n, activeName(h))
	}
}

func TestSwitchAndMoveTabs(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "", "b.go": "", "c.go": ""}, "a.go", "b.go", "c.go")
	h.key(tea.KeyPgDown, tea.ModCtrl)
	if activeName(h) != "a.go" {
		t.Fatalf("next tab should wrap to a.go, got %s", activeName(h))
	}
	h.key(tea.KeyPgUp, tea.ModCtrl)
	if activeName(h) != "c.go" {
		t.Fatalf("prev tab: %s", activeName(h))
	}
	h.key(tea.KeyTab, tea.ModCtrl)
	if activeName(h) != "a.go" {
		t.Fatalf("ctrl+tab: %s", activeName(h))
	}
	h.key(tea.KeyRight, tea.ModAlt|tea.ModShift)
	var order []string
	for _, d := range h.m.Docs() {
		order = append(order, d.Name())
	}
	if strings.Join(order, ",") != "b.go,a.go,c.go" || activeName(h) != "a.go" {
		t.Fatalf("move tab: %v active %s", order, activeName(h))
	}
}

func TestSwitchTabPickerPreselectsPreviousTab(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "", "b.go": "", "c.go": ""}, "a.go", "b.go", "c.go")
	h.m.switchTo(0) // c.go -> a.go; previous is c.go
	h.ctrl('e')
	if h.m.picker == nil {
		t.Fatal("no picker")
	}
	h.key(tea.KeyEnter, 0)
	if activeName(h) != "c.go" {
		t.Fatalf("enter should go back to c.go, got %s", activeName(h))
	}
	h.ctrl('e')
	h.typeText("b.g")
	h.key(tea.KeyEnter, 0)
	if activeName(h) != "b.go" {
		t.Fatalf("filtered pick: %s", activeName(h))
	}
}

func TestDuplicateNamesShowParentDir(t *testing.T) {
	h := newHarness(t, map[string]string{"x/a/index.ts": "", "x/b/index.ts": "", "main.go": ""},
		"x/a/index.ts", "x/b/index.ts", "main.go")
	got := strings.Join(h.m.tabLabels(), ",")
	if got != "a/index.ts,b/index.ts,main.go" {
		t.Fatalf("labels %s", got)
	}
}

func TestTabOverflowKeepsActiveVisible(t *testing.T) {
	files := map[string]string{}
	var open []string
	for _, n := range []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel", "india", "juliet", "kilo", "lima"} {
		files[n+"_component.tsx"] = ""
		open = append(open, n+"_component.tsx")
	}
	h := newHarness(t, files, open...)
	h.m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	h.m.switchTo(0)
	bar := tabBar(h)
	if !strings.Contains(bar, "alpha_component.tsx") || !strings.Contains(bar, "›") || strings.Contains(bar, "‹") {
		t.Fatalf("first tab: %q", bar)
	}
	h.m.switchTo(11)
	bar = tabBar(h)
	if !strings.Contains(bar, "lima_component.tsx") || !strings.Contains(bar, "‹") || !strings.Contains(bar, "12/12") {
		t.Fatalf("last tab: %q", bar)
	}
	if w := ansi.StringWidth(h.m.Render()[1]); w != 80 {
		t.Fatalf("bar width %d", w)
	}
}

func TestCloseOtherTabsKeepsUnsaved(t *testing.T) {
	h := newHarness(t, map[string]string{"a.go": "", "b.go": "", "c.go": ""}, "a.go", "b.go", "c.go")
	h.m.cfg.Autosave.OnSwitch = false
	h.m.switchTo(0)
	h.typeText("x") // a.go dirty
	h.m.switchTo(1)
	h.m.RunCommand("close-other-tabs")
	var names []string
	for _, d := range h.m.Docs() {
		names = append(names, d.Name())
	}
	if strings.Join(names, ",") != "a.go,b.go" || activeName(h) != "b.go" {
		t.Fatalf("tabs %v active %s", names, activeName(h))
	}
	if !strings.Contains(h.m.Status(), "unsaved") {
		t.Fatalf("status %q", h.m.Status())
	}
}
