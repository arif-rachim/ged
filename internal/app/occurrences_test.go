package app

import (
	"fmt"
	"github.com/arif-rachim/ged/internal/view"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func (h *harness) occurrences() string {
	var out []string
	for l, ms := range h.m.marksFor(h.m.doc(), 0, 100) {
		for _, m := range ms {
			if m.BG == h.m.theme.Occur {
				out = append(out, fmt.Sprintf("%d:%d-%d", l, m.Start, m.End))
			}
		}
	}
	// Map order is random.
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return strings.Join(out, " ")
}

func TestOccurrencesWithoutServer(t *testing.T) {
	h := newHarness(t, map[string]string{
		"a.ts":  "const user = 1 // user\nlet users = user\nlog(\"user\", user)\nconst once = 2\n",
		"a.txt": "word word\n",
	}, "a.ts")
	const want = "0:6-10 1:12-16 2:12-16"
	h.clickAt(gx+7, ty, 0)
	if got := h.occurrences(); got != want {
		t.Fatalf("click: %q", got)
	}
	if scr := h.m.Render()[ty+1]; !strings.Contains(scr, view.BGParam(h.m.theme.Occur)) {
		t.Fatalf("not drawn: %q", scr)
	}
	h.key(tea.KeyRight, 0) // inside the word, then out of it
	if got := h.occurrences(); got != want {
		t.Fatalf("moved inside: %q", got)
	}
	for _, c := range []struct {
		name    string
		x, line int
	}{{"keyword", 1, 0}, {"comment", 19, 0}, {"string", 6, 2}, {"single use", 7, 3}} {
		h.clickAt(gx+c.x, ty+c.line, 0)
		if got := h.occurrences(); got != "" {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	// Double click selects the word and keeps them; a wider selection does not.
	h.clickAt(gx+7, ty, 0)
	h.clickAt(gx+7, ty, 0)
	if got := h.occurrences(); got != want {
		t.Fatalf("double click: %q", got)
	}
	h.ctrl('a')
	if got := h.occurrences(); got != "" {
		t.Fatalf("select all: %q", got)
	}
	// They follow edits.
	h.clickAt(gx+10, ty, 0)
	h.typeText("s")
	if got := h.occurrences(); got != "0:6-11 1:4-9" {
		t.Fatalf("after typing: %q", got)
	}
	h.m.openAt(h.path("a.txt"), 1, 2, false)
	h.key(tea.KeyRight, 0)
	if got := h.occurrences(); got != "" {
		t.Fatalf("plain text: %q", got)
	}
}
