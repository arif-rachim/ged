package langs

import (
	"slices"
	"testing"

	"github.com/arif-rachim/ged/internal/lang"
)

func TestEveryLanguageHasOneFamily(t *testing.T) {
	for _, l := range lang.All {
		n := 0
		for _, s := range All {
			if s.Has(l) {
				n++
			}
		}
		if n > 1 {
			t.Errorf("%s is in %d families", l.ID, n)
		}
	}
	if For(lang.Text).Formatter != nil {
		t.Error("Text should have no support")
	}
}

func TestServersMatchLanguages(t *testing.T) {
	names := map[string]bool{}
	for _, s := range Servers() {
		if names[s.Name] {
			t.Errorf("server %s defined twice", s.Name)
		}
		names[s.Name] = true
		if s.Title == "" || s.Short == "" {
			t.Errorf("server %s has no title", s.Name)
		}
	}
	for _, l := range lang.All {
		if l.Server != "" && !names[l.Server] {
			t.Errorf("%s uses server %q, which no family defines", l.ID, l.Server)
		}
	}
	if Title("python") != "Python" || Title("nope") != "nope" {
		t.Errorf("Title: %q %q", Title("python"), Title("nope"))
	}
}

func TestTemplateKeys(t *testing.T) {
	for _, c := range []struct {
		l    *lang.Language
		want []string
	}{
		{lang.JavaScript, []string{"javascript"}},
		{lang.TypeScript, []string{"typescript", "javascript"}},
		{lang.TSX, []string{"typescriptreact", "jsx", "javascript"}},
		{lang.Python, []string{"python"}},
		{lang.Markdown, []string{"markdown"}},
	} {
		keys, sets := Templates(c.l)
		if !slices.Equal(keys, c.want) || len(sets) != len(keys) {
			t.Errorf("%s: keys %v, want %v", c.l.ID, keys, c.want)
		}
	}
	_, sets := Templates(lang.TSX)
	if sets[1]["rfc"] == "" || sets[2]["log"] == "" {
		t.Error("TSX should get the JSX and JavaScript templates")
	}
}

func TestFormatHint(t *testing.T) {
	if FormatHint(lang.Python) != ": install ruff or black" || FormatHint(lang.Text) != "" ||
		FormatHint(lang.Go) != ": install Prettier in the project or a language server" {
		t.Errorf("hints: %q %q %q", FormatHint(lang.Python), FormatHint(lang.Text), FormatHint(lang.Go))
	}
}
