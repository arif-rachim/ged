package lsp

import (
	"encoding/json"
	"regexp"
	"strings"
)

// CompletionItem is one completion suggestion.
type CompletionItem struct {
	Label            string          `json:"label"`
	Kind             int             `json:"kind"`
	Detail           string          `json:"detail"`
	SortText         string          `json:"sortText"`
	FilterText       string          `json:"filterText"`
	InsertText       string          `json:"insertText"`
	InsertTextFormat int             `json:"insertTextFormat"`
	TextEdit         json.RawMessage `json:"textEdit,omitempty"`
	// AdditionalTextEdits change other places, such as adding an import.
	AdditionalTextEdits []TextEdit `json:"additionalTextEdits,omitempty"`
	LabelDetails        struct {
		Description string `json:"description"`
	} `json:"labelDetails"`
	// Raw is the item as the server sent it, to send back to resolve.
	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON also keeps the raw item.
func (it *CompletionItem) UnmarshalJSON(b []byte) error {
	type plain CompletionItem
	if err := json.Unmarshal(b, (*plain)(it)); err != nil {
		return err
	}
	it.Raw = append(json.RawMessage(nil), b...)
	return nil
}

// Info is the text shown next to the label: the module of an import, or the
// type.
func (it CompletionItem) Info() string {
	if d := it.LabelDetails.Description; d != "" && (it.Detail == "" || it.Detail == "Auto-import") {
		return d
	}
	return it.Detail
}

// Edit returns the item's text edit range and text. InsertReplaceEdit
// uses its insert range. ok is false when the item has no text edit.
func (it CompletionItem) Edit() (r Range, text string, ok bool) {
	if len(it.TextEdit) == 0 || string(it.TextEdit) == "null" {
		return r, "", false
	}
	var e struct {
		Range   *Range `json:"range"`
		Insert  *Range `json:"insert"`
		NewText string `json:"newText"`
	}
	if json.Unmarshal(it.TextEdit, &e) != nil {
		return r, "", false
	}
	switch {
	case e.Range != nil:
		r = *e.Range
	case e.Insert != nil:
		r = *e.Insert
	default:
		return r, "", false
	}
	return r, it.plain(e.NewText), true
}

// Text is the text to insert when the item has no text edit.
func (it CompletionItem) Text() string {
	if it.InsertText != "" {
		return it.plain(it.InsertText)
	}
	return it.Label
}

// Filter is the text typed input is matched against.
func (it CompletionItem) Filter() string {
	if it.FilterText != "" {
		return it.FilterText
	}
	return it.Label
}

// Sort is the key items are ordered by.
func (it CompletionItem) Sort() string {
	if it.SortText != "" {
		return it.SortText
	}
	return it.Label
}

func (it CompletionItem) plain(s string) string {
	if it.InsertTextFormat == 2 {
		return StripSnippet(s)
	}
	return s
}

var (
	snipPlaceholder = regexp.MustCompile(`\$\{\d+:([^}]*)\}`)
	snipChoice      = regexp.MustCompile(`\$\{\d+\|([^,|}]*)[^}]*\}`)
	snipTab         = regexp.MustCompile(`\$\{\d+\}|\$\d+`)
)

// StripSnippet turns snippet syntax into plain text: placeholders keep
// their default text, tab stops are removed.
func StripSnippet(s string) string {
	const dollar = "\x00"
	s = strings.ReplaceAll(s, `\$`, dollar)
	s = snipPlaceholder.ReplaceAllString(s, "$1")
	s = snipChoice.ReplaceAllString(s, "$1")
	s = snipTab.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, `\}`, "}")
	return strings.ReplaceAll(s, dollar, "$")
}

// DecodeCompletion accepts CompletionItem[] | CompletionList | null.
// incomplete means typing more can bring new items.
func DecodeCompletion(raw json.RawMessage) (items []CompletionItem, incomplete bool) {
	raw = json.RawMessage(strings.TrimSpace(string(raw)))
	if len(raw) == 0 || string(raw) == "null" {
		return nil, false
	}
	if raw[0] == '[' {
		_ = json.Unmarshal(raw, &items)
		return items, false
	}
	var list struct {
		Items        []CompletionItem `json:"items"`
		IsIncomplete bool             `json:"isIncomplete"`
	}
	_ = json.Unmarshal(raw, &list)
	return list.Items, list.IsIncomplete
}

// CompletionKindName returns a short name for a CompletionItemKind.
func CompletionKindName(k int) string {
	names := map[int]string{
		1: "text", 2: "method", 3: "func", 4: "ctor", 5: "field", 6: "var", 7: "class",
		8: "iface", 9: "module", 10: "prop", 11: "unit", 12: "value", 13: "enum",
		14: "keyword", 15: "snippet", 16: "color", 17: "file", 18: "ref", 19: "folder",
		20: "member", 21: "const", 22: "struct", 23: "event", 24: "op", 25: "type",
	}
	return names[k]
}
