package highlight

import "testing"

func classAt(spans []Span, col int) Class {
	for _, s := range spans {
		if col >= s.Start && col < s.End {
			return s.Class
		}
	}
	return Plain
}

func TestChromaGo(t *testing.T) {
	h := New("go")
	if h == nil {
		t.Fatal("no go lexer")
	}
	src := "package main\n\n// hi 😀\nfunc main() { s := \"漢字\" }"
	spans := h.Highlight(src)
	if len(spans) != 4 {
		t.Fatalf("lines = %d", len(spans))
	}
	if classAt(spans[0], 0) != Keyword {
		t.Error("package not keyword")
	}
	if classAt(spans[2], 0) != Comment {
		t.Error("comment")
	}
	// "func main() { s := " is 19 runes; the string starts there.
	if classAt(spans[3], 19) != String || classAt(spans[3], 21) != String {
		t.Errorf("string spans %v", spans[3])
	}
}

func TestAllLexersExist(t *testing.T) {
	for _, name := range []string{"javascript", "react", "typescript", "tsx", "json", "python", "yaml", "go", "bash", "markdown", "css", "scss", "html", "makefile"} {
		if New(name) == nil {
			t.Errorf("lexer %s missing", name)
		}
	}
}
