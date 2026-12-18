package lsp

import (
	"reflect"
	"testing"
)

func TestParseSnippet(t *testing.T) {
	for _, c := range []struct {
		in, text string
		stops    []SnippetStop
	}{
		{"f($1, ${2:x})$0", "f(, x)", []SnippetStop{{1, 2, 2}, {2, 4, 5}, {0, 6, 6}}},
		{"$0${1:a}", "a", []SnippetStop{{1, 0, 1}, {0, 0, 0}}},
		{"${1:a ${2:é}} $1", "a é ", []SnippetStop{{1, 0, 3}, {2, 2, 3}}},
		{"${1|one,two|}", "one", []SnippetStop{{1, 0, 3}}},
		{`\$x \} $ {a}`, "$x } $ {a}", nil},
		{"${TM_FILENAME:none}$CLIPBOARD!", "none!", nil},
		{"${1", "", []SnippetStop{{1, 0, 0}}},
		{"a$", "a$", nil},
	} {
		text, stops := ParseSnippet(c.in)
		if text != c.text || !reflect.DeepEqual(stops, c.stops) {
			t.Errorf("%q: %q %v", c.in, text, stops)
		}
	}
}
