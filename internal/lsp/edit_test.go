package lsp

import (
	"encoding/json"
	"errors"
	"testing"
)

func te(l1, c1, l2, c2 int, s string) TextEdit {
	return TextEdit{Range: Range{Start: Position{l1, c1}, End: Position{l2, c2}}, NewText: s}
}

func TestApplyEdits(t *testing.T) {
	text := "foo := 1\nbar(foo, foo)\n"
	got, err := ApplyEdits(text, []TextEdit{te(1, 4, 1, 7, "baz"), te(0, 0, 0, 3, "baz"), te(1, 9, 1, 12, "baz")}, UTF16)
	if err != nil {
		t.Fatal(err)
	}
	if want := "baz := 1\nbar(baz, baz)\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	// UTF-16 columns after a non-BMP character, CRLF kept.
	got, err = ApplyEdits("x😀foo\r\nfoo\r\n", []TextEdit{te(0, 3, 0, 6, "b"), te(1, 0, 1, 3, "b")}, UTF16)
	if err != nil || got != "x😀b\r\nb\r\n" {
		t.Fatalf("got %q, %v", got, err)
	}
	// Multi-line edit.
	got, _ = ApplyEdits("a\nb\nc", []TextEdit{te(0, 1, 2, 0, "-")}, UTF8)
	if got != "a-c" {
		t.Fatalf("got %q", got)
	}
	if _, err := ApplyEdits("abcdef", []TextEdit{te(0, 0, 0, 3, "x"), te(0, 2, 0, 4, "y")}, UTF8); err == nil {
		t.Fatal("overlapping edits accepted")
	}
}

func TestWorkspaceEditFiles(t *testing.T) {
	var we WorkspaceEdit
	raw := `{"documentChanges":[
		{"textDocument":{"uri":"file:///a.go","version":3},"edits":[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":1}},"newText":"x"}]},
		{"textDocument":{"uri":"file:///b.go","version":null},"edits":[]},
		{"textDocument":{"uri":"file:///a.go","version":3},"edits":[{"range":{"start":{"line":1,"character":0},"end":{"line":1,"character":1}},"newText":"y"}]}]}`
	if err := json.Unmarshal([]byte(raw), &we); err != nil {
		t.Fatal(err)
	}
	files, err := we.Files()
	if err != nil || len(files) != 2 || files[0].URI != "file:///a.go" || len(files[0].Edits) != 2 || *files[0].Version != 3 || files[1].Version != nil {
		t.Fatalf("%+v %v", files, err)
	}
	we = WorkspaceEdit{}
	_ = json.Unmarshal([]byte(`{"documentChanges":[{"kind":"rename","oldUri":"file:///a","newUri":"file:///b"}]}`), &we)
	if _, err := we.Files(); !errors.Is(err, ErrResourceOps) {
		t.Fatalf("resource op: %v", err)
	}
	we = WorkspaceEdit{}
	_ = json.Unmarshal([]byte(`{"changes":{"file:///b":[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":0}},"newText":"1"}],"file:///a":[]}}`), &we)
	files, _ = we.Files()
	if len(files) != 2 || files[0].URI != "file:///a" {
		t.Fatalf("%+v", files)
	}
}

func TestDecodePrepareRename(t *testing.T) {
	r, ph, ok := DecodePrepareRename(json.RawMessage(`{"start":{"line":1,"character":2},"end":{"line":1,"character":5}}`))
	if !ok || r == nil || r.End.Character != 5 || ph != "" {
		t.Fatal("plain range")
	}
	r, ph, ok = DecodePrepareRename(json.RawMessage(`{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":3}},"placeholder":"foo"}`))
	if !ok || r == nil || ph != "foo" {
		t.Fatal("range + placeholder")
	}
	if _, _, ok := DecodePrepareRename(json.RawMessage(`{"defaultBehavior":true}`)); !ok {
		t.Fatal("default behaviour")
	}
	if _, _, ok := DecodePrepareRename(json.RawMessage(`null`)); ok {
		t.Fatal("null")
	}
}
