package lsp

import (
	"encoding/json"
	"testing"
)

func TestDecodeTokens(t *testing.T) {
	l := semanticLegend{TokenTypes: []string{"class", "parameter"}, TokenModifiers: []string{"declaration", "deprecated"}}
	got := decodeTokens([]int{0, 2, 3, 0, 1, 0, 5, 1, 1, 2, 2, 4, 6, 9, 0}, l)
	if len(got) != 3 {
		t.Fatalf("%+v", got)
	}
	if a := got[0]; a.Line != 0 || a.Start != 2 || a.Type != "class" || !a.Is("declaration") || a.Is("deprecated") {
		t.Fatalf("%+v", a)
	}
	if b := got[1]; b.Start != 7 || b.Type != "parameter" || !b.Is("deprecated") {
		t.Fatalf("%+v", b)
	}
	if c := got[2]; c.Line != 2 || c.Start != 4 || c.Type != "" { // a type not in the legend
		t.Fatalf("%+v", c)
	}
}

func TestInlayHintLabel(t *testing.T) {
	for raw, want := range map[string]string{`"x:"`: "x:", `[{"value":": "},{"value":"int"}]`: ": int"} {
		if got := (InlayHint{RawLabel: json.RawMessage(raw)}).Label(); got != want {
			t.Errorf("%s = %q", raw, got)
		}
	}
}
