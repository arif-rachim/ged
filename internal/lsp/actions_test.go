package lsp

import (
	"encoding/json"
	"testing"
)

func TestDecodeCodeActions(t *testing.T) {
	got := DecodeCodeActions([]byte(`[
		{"title":"Run","command":"do.it","arguments":[1]},
		{"title":"Fix","kind":"quickfix","isPreferred":true,"command":{"title":"x","command":"after"},"data":7},
		{"title":"No","disabled":{"reason":"because"}}]`))
	if len(got) != 2 || got[0].Command.Command != "do.it" || got[1].Command.Command != "after" || !got[1].IsPreferred || len(got[1].Raw) == 0 {
		t.Fatalf("%+v", got)
	}
	if DecodeCodeActions([]byte("null")) != nil {
		t.Fatal("null")
	}
}

func TestActiveSignature(t *testing.T) {
	for _, c := range []struct{ json, want string }{
		// The second "a" is the parameter, not the one in the name.
		{`{"signatures":[{"label":"a(a: string, b: int)","parameters":[{"label":"a: string"},{"label":"b: int"}]}],"activeParameter":0}`, "a: string"},
		{`{"signatures":[{"label":"f(x, x)","parameters":[{"label":"x"},{"label":"x"}]}],"activeParameter":1}`, "x"},
		{`{"signatures":[{"label":"é😀(b, c)","parameters":[{"label":[4,5]},{"label":[7,8]}]}],"activeParameter":1}`, "c"},
		{`{"signatures":[{"label":"f()","parameters":[]}],"activeParameter":0}`, ""},
		{`{"signatures":[{"label":"f(x)","parameters":[{"label":"x"}],"activeParameter":5}],"activeSignature":9}`, ""},
	} {
		var h *SignatureHelp
		if err := json.Unmarshal([]byte(c.json), &h); err != nil {
			t.Fatal(err)
		}
		label, s, e := h.Active()
		if label[s:e] != c.want {
			t.Errorf("%s: %q", label, label[s:e])
		}
		if label == "f(x, x)" && s != 5 {
			t.Errorf("second x at %d", s)
		}
	}
	var none *SignatureHelp
	if l, _, _ := none.Active(); l != "" {
		t.Fatal("nil")
	}
}
