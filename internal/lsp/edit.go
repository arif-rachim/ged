package lsp

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// TextEdit replaces Range with NewText.
type TextEdit struct {
	Range   Range  `json:"range"`
	NewText string `json:"newText"`
}

// WorkspaceEdit is the result of textDocument/rename (and
// workspace/applyEdit). Either Changes or DocumentChanges is set.
type WorkspaceEdit struct {
	Changes         map[string][]TextEdit `json:"changes"`
	DocumentChanges []json.RawMessage     `json:"documentChanges"`
}

// FileEdits are the edits of one document. Version is the document version
// the server computed them for (nil = any).
type FileEdits struct {
	URI     string
	Version *int
	Edits   []TextEdit
}

// ErrResourceOps is returned when a workspace edit creates, renames or
// deletes files, which ged does not apply.
var ErrResourceOps = errors.New("the edit creates, renames or deletes files, which ged does not support")

// Files flattens the edit into per-document edit lists, merging entries
// for the same URI and keeping a stable order.
func (we WorkspaceEdit) Files() ([]FileEdits, error) {
	var out []FileEdits
	idx := map[string]int{}
	add := func(uri string, version *int, edits []TextEdit) {
		if i, ok := idx[uri]; ok {
			out[i].Edits = append(out[i].Edits, edits...)
			return
		}
		idx[uri] = len(out)
		out = append(out, FileEdits{URI: uri, Version: version, Edits: edits})
	}
	if len(we.DocumentChanges) > 0 {
		for _, raw := range we.DocumentChanges {
			var dc struct {
				Kind         string `json:"kind"`
				TextDocument struct {
					URI     string `json:"uri"`
					Version *int   `json:"version"`
				} `json:"textDocument"`
				Edits []TextEdit `json:"edits"`
			}
			if err := json.Unmarshal(raw, &dc); err != nil {
				return nil, err
			}
			if dc.Kind != "" {
				return nil, ErrResourceOps
			}
			add(dc.TextDocument.URI, dc.TextDocument.Version, dc.Edits)
		}
		return out, nil
	}
	uris := make([]string, 0, len(we.Changes))
	for u := range we.Changes {
		uris = append(uris, u)
	}
	sort.Strings(uris)
	for _, u := range uris {
		add(u, nil, we.Changes[u])
	}
	return out, nil
}

// DecodePrepareRename accepts Range | {range, placeholder} |
// {defaultBehavior} | null.
func DecodePrepareRename(raw json.RawMessage) (*Range, string, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil, "", false
	}
	var p struct {
		Range           *Range    `json:"range"`
		Placeholder     string    `json:"placeholder"`
		DefaultBehavior *bool     `json:"defaultBehavior"`
		Start           *Position `json:"start"`
		End             *Position `json:"end"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return nil, "", false
	}
	switch {
	case p.Range != nil:
		return p.Range, p.Placeholder, true
	case p.Start != nil && p.End != nil:
		return &Range{Start: *p.Start, End: *p.End}, "", true
	case p.DefaultBehavior != nil:
		return nil, "", *p.DefaultBehavior
	}
	return nil, "", false
}

// RuneEdit is a TextEdit converted to zero-based line / rune columns.
type RuneEdit struct {
	StartLine, StartCol int
	EndLine, EndCol     int
	NewText             string
}

// ToRuneEdits converts edits with line(i) giving the text of line i, sorted
// from the last to the first so they can be applied in order without
// shifting each other. Overlapping edits are an error.
func ToRuneEdits(edits []TextEdit, enc Encoding, line func(i int) []rune) ([]RuneEdit, error) {
	out := make([]RuneEdit, 0, len(edits))
	for _, e := range edits {
		out = append(out, RuneEdit{
			StartLine: e.Range.Start.Line, StartCol: FromLSPChar(line(e.Range.Start.Line), e.Range.Start.Character, enc),
			EndLine: e.Range.End.Line, EndCol: FromLSPChar(line(e.Range.End.Line), e.Range.End.Character, enc),
			NewText: strings.ReplaceAll(e.NewText, "\r\n", "\n"),
		})
	}
	before := func(a, b RuneEdit) bool { // a starts before b
		if a.StartLine != b.StartLine {
			return a.StartLine < b.StartLine
		}
		return a.StartCol < b.StartCol
	}
	sort.SliceStable(out, func(i, j int) bool { return before(out[j], out[i]) })
	for i := 1; i < len(out); i++ {
		// out[i] comes before out[i-1]: it must end at or before its start.
		a, b := out[i], out[i-1]
		if a.EndLine > b.StartLine || (a.EndLine == b.StartLine && a.EndCol > b.StartCol) {
			return nil, fmt.Errorf("overlapping edits at line %d", b.StartLine+1)
		}
	}
	return out, nil
}

// ApplyEdits applies edits to text (lines split on "\n"; a "\r\n" file is
// kept as "\r\n").
func ApplyEdits(text string, edits []TextEdit, enc Encoding) (string, error) {
	crlf := strings.Contains(text, "\r\n")
	if crlf {
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	lines := strings.Split(text, "\n")
	rl := make([][]rune, len(lines))
	for i, l := range lines {
		rl[i] = []rune(l)
	}
	get := func(i int) []rune {
		if i < 0 || i >= len(rl) {
			return nil
		}
		return rl[i]
	}
	res, err := ToRuneEdits(edits, enc, get)
	if err != nil {
		return "", err
	}
	for _, e := range res {
		if e.StartLine >= len(rl) {
			return "", fmt.Errorf("edit past the end of the file (line %d)", e.StartLine+1)
		}
		endLine, endCol := e.EndLine, e.EndCol
		if endLine >= len(rl) {
			endLine, endCol = len(rl)-1, len(rl[len(rl)-1])
		}
		head := string(rl[e.StartLine][:e.StartCol])
		tail := string(rl[endLine][endCol:])
		parts := strings.Split(head+e.NewText+tail, "\n")
		nl := make([][]rune, len(parts))
		for i, p := range parts {
			nl[i] = []rune(p)
		}
		rest := append([][]rune(nil), rl[endLine+1:]...)
		rl = append(append(rl[:e.StartLine], nl...), rest...)
	}
	var sb strings.Builder
	sep := "\n"
	if crlf {
		sep = "\r\n"
	}
	for i, l := range rl {
		if i > 0 {
			sb.WriteString(sep)
		}
		sb.WriteString(string(l))
	}
	return sb.String(), nil
}
