package lsp

import "testing"

func TestDecodeCompletion(t *testing.T) {
	list, _ := DecodeCompletion([]byte(`{"isIncomplete":false,"items":[{"label":"Println","insertText":"Println(${1:a})","insertTextFormat":2}]}`))
	if len(list) != 1 || list[0].Text() != "Println(a)" {
		t.Fatalf("list: %+v", list)
	}
	arr, _ := DecodeCompletion([]byte(`[{"label":"foo","textEdit":{"range":{"start":{"line":1,"character":2},"end":{"line":1,"character":4}},"newText":"foo$0"},"insertTextFormat":2}]`))
	r, text, ok := arr[0].Edit()
	if !ok || text != "foo" || r.Start.Character != 2 || r.End.Character != 4 {
		t.Fatalf("edit: %v %q %v", r, text, ok)
	}
	ir, _ := DecodeCompletion([]byte(`[{"label":"x","textEdit":{"insert":{"start":{"line":0,"character":0},"end":{"line":0,"character":1}},"replace":{"start":{"line":0,"character":0},"end":{"line":0,"character":3}},"newText":"xy"}}]`))
	if r, text, ok := ir[0].Edit(); !ok || text != "xy" || r.End.Character != 1 {
		t.Fatalf("insert-replace: %v %q", r, text)
	}
	if l, _ := DecodeCompletion([]byte("null")); l != nil {
		t.Fatal("null")
	}
}

func TestStripSnippet(t *testing.T) {
	cases := map[string]string{
		"fmt.Println(${1:args})$0": "fmt.Println(args)",
		"for ${1|i,j|} := $2":      "for i := ",
		`cost \$5`:                 "cost $5",
	}
	for in, want := range cases {
		if got := StripSnippet(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
