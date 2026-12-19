package lsp

import (
	"context"
	"encoding/json"
	"strings"
)

// CodeAction is a fix or refactoring offered for a place in a file. Servers
// may also send a bare command, which is turned into one.
type CodeAction struct {
	Title       string         `json:"title"`
	Kind        string         `json:"kind"`
	IsPreferred bool           `json:"isPreferred"`
	Edit        *WorkspaceEdit `json:"edit"`
	Command     *Command       `json:"command"`
	Disabled    *struct {
		Reason string `json:"reason"`
	} `json:"disabled"`
	// Raw is the action as sent, to send back to resolve.
	Raw json.RawMessage `json:"-"`
}

// Command is something the server runs itself.
type Command struct {
	Title     string            `json:"title"`
	Command   string            `json:"command"`
	Arguments []json.RawMessage `json:"arguments,omitempty"`
}

// DecodeCodeActions accepts (Command | CodeAction)[] | null.
func DecodeCodeActions(raw json.RawMessage) []CodeAction {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	var out []CodeAction
	for _, r := range list {
		// In a Command "command" is a string, in a CodeAction an object.
		var c Command
		if json.Unmarshal(r, &c) == nil && c.Command != "" {
			out = append(out, CodeAction{Title: c.Title, Command: &c})
			continue
		}
		var a CodeAction
		if json.Unmarshal(r, &a) == nil && a.Title != "" && a.Disabled == nil {
			a.Raw = r
			out = append(out, a)
		}
	}
	return out
}

// ClientEdit is the edit of a command that the editor must carry out: the
// CSS server sends its repairs that way.
func (c Command) ClientEdit() *WorkspaceEdit {
	var uri string
	var edits []TextEdit
	if c.Command != "_css.applyCodeAction" || len(c.Arguments) != 3 || json.Unmarshal(c.Arguments[0], &uri) != nil || json.Unmarshal(c.Arguments[2], &edits) != nil {
		return nil
	}
	return &WorkspaceEdit{Changes: map[string][]TextEdit{uri: edits}}
}

// CodeActions asks for what can be done at r. diags are the problems there,
// as the server sent them.
func (c *Client) CodeActions(ctx context.Context, uri string, r Range, diags []json.RawMessage) ([]CodeAction, error) {
	if diags == nil {
		diags = []json.RawMessage{}
	}
	cx := map[string]any{"diagnostics": diags, "triggerKind": 1}
	if len(c.OnlyActions) > 0 {
		cx["diagnostics"], cx["only"] = []json.RawMessage{}, c.OnlyActions
	}
	var raw json.RawMessage
	err := c.conn.Call(ctx, "textDocument/codeAction", map[string]any{
		"textDocument": map[string]any{"uri": uri}, "range": r, "context": cx,
	}, &raw)
	as := DecodeCodeActions(raw)
	if len(c.OnlyActions) == 0 {
		return as, err
	}
	var out []CodeAction
	for _, a := range as {
		for _, k := range c.OnlyActions {
			if a.Kind == k || strings.HasPrefix(a.Kind, k+".") {
				out = append(out, a)
				break
			}
		}
	}
	return out, err
}

// SourceActions asks for the actions of a kind ("source.organizeImports")
// for the whole file.
func (c *Client) SourceActions(ctx context.Context, uri string, r Range, kind string) ([]CodeAction, error) {
	var raw json.RawMessage
	err := c.conn.Call(ctx, "textDocument/codeAction", map[string]any{
		"textDocument": map[string]any{"uri": uri}, "range": r,
		"context": map[string]any{"diagnostics": []json.RawMessage{}, "only": []string{kind}, "triggerKind": 1},
	}, &raw)
	var out []CodeAction
	for _, a := range DecodeCodeActions(raw) {
		if a.Kind == kind || strings.HasPrefix(a.Kind, kind+".") {
			out = append(out, a)
		}
	}
	return out, err
}

// ResolveCodeAction fetches the edit of an action that came without one.
func (c *Client) ResolveCodeAction(ctx context.Context, a CodeAction) (CodeAction, error) {
	var p struct {
		ResolveProvider bool `json:"resolveProvider"`
	}
	_ = json.Unmarshal(c.caps["codeActionProvider"], &p)
	if a.Edit != nil || !p.ResolveProvider || len(a.Raw) == 0 {
		return a, nil
	}
	out := a
	err := c.conn.Call(ctx, "codeAction/resolve", a.Raw, &out)
	return out, err
}

// ExecuteCommand runs a server command. Its changes arrive through
// workspace/applyEdit.
func (c *Client) ExecuteCommand(ctx context.Context, cmd Command) error {
	return c.conn.Call(ctx, "workspace/executeCommand", map[string]any{"command": cmd.Command, "arguments": cmd.Arguments}, nil)
}

// SignatureHelp describes the call around the cursor.
type SignatureHelp struct {
	Signatures []struct {
		Label      string `json:"label"`
		Parameters []struct {
			Label json.RawMessage `json:"label"` // string | [start, end]
		} `json:"parameters"`
		ActiveParameter *int `json:"activeParameter"`
	} `json:"signatures"`
	ActiveSignature int  `json:"activeSignature"`
	ActiveParameter *int `json:"activeParameter"`
}

// Active returns the signature to show and the byte range of the current
// parameter in it (0, 0 when there is none).
func (h *SignatureHelp) Active() (label string, start, end int) {
	if h == nil || len(h.Signatures) == 0 {
		return "", 0, 0
	}
	i := h.ActiveSignature
	if i < 0 || i >= len(h.Signatures) {
		i = 0
	}
	s := h.Signatures[i]
	p := 0
	if s.ActiveParameter != nil {
		p = *s.ActiveParameter
	} else if h.ActiveParameter != nil {
		p = *h.ActiveParameter
	}
	if p < 0 || p >= len(s.Parameters) {
		return s.Label, 0, 0
	}
	raw := s.Parameters[p].Label
	var text string
	if json.Unmarshal(raw, &text) == nil {
		// The name may occur earlier (in the function's own name): skip the
		// parameters before it.
		from := 0
		if k := strings.IndexAny(s.Label, "(<"); k >= 0 {
			from = k
		}
		for _, q := range s.Parameters[:p] {
			var t string
			if json.Unmarshal(q.Label, &t) == nil {
				if k := strings.Index(s.Label[from:], t); k >= 0 {
					from += k + len(t)
				}
			}
		}
		if k := strings.Index(s.Label[from:], text); k >= 0 && text != "" {
			return s.Label, from + k, from + k + len(text)
		}
		return s.Label, 0, 0
	}
	var at [2]int // UTF-16 offsets
	if json.Unmarshal(raw, &at) != nil || at[0] > at[1] {
		return s.Label, 0, 0
	}
	rs := []rune(s.Label)
	a, b := FromLSPChar(rs, at[0], UTF16), FromLSPChar(rs, at[1], UTF16)
	return s.Label, len(string(rs[:a])), len(string(rs[:b]))
}

// SignatureHelp asks for the parameters of the call at pos; nil when the
// cursor is not in a call.
func (c *Client) SignatureHelp(ctx context.Context, uri string, pos Position) (*SignatureHelp, error) {
	var h *SignatureHelp
	err := c.conn.Call(ctx, "textDocument/signatureHelp", tdp(uri, pos), &h)
	if h != nil && len(h.Signatures) == 0 {
		h = nil
	}
	return h, err
}

// SignatureTriggers are the characters that open the parameter info.
func (c *Client) SignatureTriggers() []string {
	var p struct {
		TriggerCharacters []string `json:"triggerCharacters"`
	}
	_ = json.Unmarshal(c.caps["signatureHelpProvider"], &p)
	return p.TriggerCharacters
}

// Locations asks for places related to the symbol at pos. what is the last
// part of the method: "definition", "implementation" or "typeDefinition".
func (c *Client) Locations(ctx context.Context, what, uri string, pos Position) ([]Location, error) {
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/"+what, tdp(uri, pos), &raw); err != nil {
		return nil, err
	}
	return DecodeLocations(raw), nil
}

// Format asks for the edits that reformat a document, or only r.
func (c *Client) Format(ctx context.Context, uri string, r *Range, tabSize int, spaces bool) ([]TextEdit, error) {
	p := map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"options":      map[string]any{"tabSize": tabSize, "insertSpaces": spaces, "trimTrailingWhitespace": true},
	}
	method := "textDocument/formatting"
	if r != nil {
		method, p["range"] = "textDocument/rangeFormatting", *r
	}
	var edits []TextEdit
	err := c.conn.Call(ctx, method, p, &edits)
	return edits, err
}

// Diagnostics asks for the problems of a document. full is false when the
// server says they did not change.
func (c *Client) Diagnostics(ctx context.Context, uri string) (list []Diagnostic, full bool, err error) {
	var rep struct {
		Kind  string       `json:"kind"`
		Items []Diagnostic `json:"items"`
	}
	err = c.conn.Call(ctx, "textDocument/diagnostic", map[string]any{"textDocument": map[string]any{"uri": uri}}, &rep)
	return rep.Items, rep.Kind != "unchanged", err
}

// UpdatesImports reports whether the server wants to know about renames
// before they happen.
func (c *Client) UpdatesImports() bool {
	var p struct {
		FileOperations struct {
			WillRename json.RawMessage `json:"willRename"`
		} `json:"fileOperations"`
	}
	_ = json.Unmarshal(c.caps["workspace"], &p)
	s := string(p.FileOperations.WillRename)
	return s != "" && s != "null"
}

// WillRenameFiles returns the edits (mostly imports) that go with renaming
// files; pairs are old and new paths.
func (c *Client) WillRenameFiles(ctx context.Context, pairs [][2]string) (WorkspaceEdit, error) {
	var files []map[string]string
	for _, p := range pairs {
		files = append(files, map[string]string{"oldUri": PathToURI(p[0]), "newUri": PathToURI(p[1])})
	}
	var we WorkspaceEdit
	if len(files) == 0 {
		return we, nil
	}
	err := c.conn.Call(ctx, "workspace/willRenameFiles", map[string]any{"files": files}, &we)
	return we, err
}
