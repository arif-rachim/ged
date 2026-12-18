package lsp

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

// Position is an LSP position (character in the negotiated encoding).
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// Range is an LSP range.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// Location is a range in a document.
type Location struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

// locationOrLink decodes Location and LocationLink.
type locationOrLink struct {
	URI                  string `json:"uri"`
	Range                *Range `json:"range"`
	TargetURI            string `json:"targetUri"`
	TargetSelectionRange *Range `json:"targetSelectionRange"`
	TargetRange          *Range `json:"targetRange"`
}

// DecodeLocations accepts Location | Location[] | LocationLink[] | null.
func DecodeLocations(raw json.RawMessage) []Location {
	raw = json.RawMessage(strings.TrimSpace(string(raw)))
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var list []locationOrLink
	if raw[0] == '{' {
		var one locationOrLink
		if json.Unmarshal(raw, &one) != nil {
			return nil
		}
		list = []locationOrLink{one}
	} else if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	var out []Location
	for _, l := range list {
		switch {
		case l.TargetURI != "" && l.TargetSelectionRange != nil:
			out = append(out, Location{URI: l.TargetURI, Range: *l.TargetSelectionRange})
		case l.TargetURI != "" && l.TargetRange != nil:
			out = append(out, Location{URI: l.TargetURI, Range: *l.TargetRange})
		case l.URI != "" && l.Range != nil:
			out = append(out, Location{URI: l.URI, Range: *l.Range})
		}
	}
	return out
}

// Diagnostic is one problem report.
type Diagnostic struct {
	Range    Range           `json:"range"`
	Severity int             `json:"severity"`
	Source   string          `json:"source"`
	Message  string          `json:"message"`
	Code     json.RawMessage `json:"code,omitempty"`
	Tags     []int           `json:"tags,omitempty"` // TagUnnecessary, TagDeprecated
	// Raw is the diagnostic as sent; code actions need all of it.
	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON also keeps the raw diagnostic.
func (d *Diagnostic) UnmarshalJSON(b []byte) error {
	type plain Diagnostic
	if err := json.Unmarshal(b, (*plain)(d)); err != nil {
		return err
	}
	d.Raw = append(json.RawMessage(nil), b...)
	return nil
}

// Before reports whether p comes before q.
func (p Position) Before(q Position) bool {
	return p.Line < q.Line || (p.Line == q.Line && p.Character < q.Character)
}

// Severity levels.
const (
	TagUnnecessary = 1
	TagDeprecated  = 2

	SevError   = 1
	SevWarning = 2
	SevInfo    = 3
	SevHint    = 4
)

// PublishDiagnosticsParams is textDocument/publishDiagnostics.
type PublishDiagnosticsParams struct {
	URI         string       `json:"uri"`
	Version     *int         `json:"version"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

// SymbolKind values (subset used for badges).
const (
	SKFile          = 1
	SKModule        = 2
	SKNamespace     = 3
	SKPackage       = 4
	SKClass         = 5
	SKMethod        = 6
	SKProperty      = 7
	SKField         = 8
	SKConstructor   = 9
	SKEnum          = 10
	SKInterface     = 11
	SKFunction      = 12
	SKVariable      = 13
	SKConstant      = 14
	SKString        = 15
	SKObject        = 19
	SKKey           = 20
	SKEnumMember    = 22
	SKStruct        = 23
	SKTypeParameter = 26
)

// SymbolInformation / WorkspaceSymbol.
type SymbolInformation struct {
	Name          string          `json:"name"`
	Kind          int             `json:"kind"`
	ContainerName string          `json:"containerName"`
	Location      json.RawMessage `json:"location"`
	Data          json.RawMessage `json:"data,omitempty"`
}

// DocumentSymbol is the hierarchical form.
type DocumentSymbol struct {
	Name           string           `json:"name"`
	Detail         string           `json:"detail"`
	Kind           int              `json:"kind"`
	Range          Range            `json:"range"`
	SelectionRange Range            `json:"selectionRange"`
	Children       []DocumentSymbol `json:"children"`
	// Flat SymbolInformation results put the position here.
	Location      *Location `json:"location"`
	ContainerName string    `json:"containerName"`
}

// CallHierarchyItem is an item of the call tree.
type CallHierarchyItem struct {
	Name           string          `json:"name"`
	Kind           int             `json:"kind"`
	Detail         string          `json:"detail,omitempty"`
	URI            string          `json:"uri"`
	Range          Range           `json:"range"`
	SelectionRange Range           `json:"selectionRange"`
	Data           json.RawMessage `json:"data,omitempty"`
}

// CallHierarchyIncomingCall is one caller.
type CallHierarchyIncomingCall struct {
	From       CallHierarchyItem `json:"from"`
	FromRanges []Range           `json:"fromRanges"`
}

// HoverText extracts plain text from a hover result (MarkupContent,
// MarkedString or MarkedString[]).
func HoverText(raw json.RawMessage) string {
	var h struct {
		Contents json.RawMessage `json:"contents"`
	}
	if json.Unmarshal(raw, &h) != nil || len(h.Contents) == 0 {
		return ""
	}
	return markedText(h.Contents)
}

func markedText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var mc struct {
		Kind     string `json:"kind"`
		Value    string `json:"value"`
		Language string `json:"language"`
	}
	if json.Unmarshal(raw, &mc) == nil && mc.Value != "" {
		return mc.Value
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) == nil {
		var parts []string
		for _, x := range list {
			if t := markedText(x); t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, "\n\n")
	}
	return ""
}

// PathToURI converts an absolute path to a file:// URI.
func PathToURI(path string) string {
	p := filepath.ToSlash(path)
	if runtime.GOOS == "windows" && !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p}
	return u.String()
}

// URIToPath converts a file:// URI to a path.
func URIToPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return uri
	}
	p := u.Path
	if runtime.GOOS == "windows" {
		p = strings.TrimPrefix(p, "/")
	}
	return filepath.FromSlash(p)
}
