package app

import "testing"

// The hint about the terminal comes half a second after the start and must
// not replace the answer to something the user did by then.
func TestKittyHintKeepsStatus(t *testing.T) {
	h := newHarness(t, map[string]string{"a.txt": ""}, "a.txt")
	h.m.setStatus("Replaced in 4 files")
	h.update(kittyTimeoutMsg{})
	if h.m.status != "Replaced in 4 files" {
		t.Fatalf("overwritten by %q", h.m.status)
	}
	h2 := newHarness(t, map[string]string{"a.txt": ""}, "a.txt")
	h2.update(kittyTimeoutMsg{})
	if h2.m.status == "" {
		t.Fatal("no hint")
	}
}
