package lsp

import (
	"context"
	"encoding/json"
	"strings"
)

// InlayHint is a name or type the server shows inside a line.
type InlayHint struct {
	Position     Position        `json:"position"`
	RawLabel     json.RawMessage `json:"label"`
	Kind         int             `json:"kind"` // 1 type, 2 parameter
	PaddingLeft  bool            `json:"paddingLeft"`
	PaddingRight bool            `json:"paddingRight"`
}

// Label is the text of the hint (a string, or parts to be joined).
func (h InlayHint) Label() string {
	var s string
	if json.Unmarshal(h.RawLabel, &s) == nil {
		return s
	}
	var parts []struct {
		Value string `json:"value"`
	}
	_ = json.Unmarshal(h.RawLabel, &parts)
	var sb strings.Builder
	for _, p := range parts {
		sb.WriteString(p.Value)
	}
	return sb.String()
}

// InlayHints returns the hints for the first lines of a file.
func (c *Client) InlayHints(ctx context.Context, uri string, r Range) ([]InlayHint, error) {
	var out []InlayHint
	err := c.conn.Call(ctx, "textDocument/inlayHint", map[string]any{
		"textDocument": map[string]any{"uri": uri}, "range": r,
	}, &out)
	return out, err
}

// SemanticToken is a name with what it stands for ("parameter", "class").
type SemanticToken struct {
	Line, Start, Length int
	Type                string
	Modifiers           []string
}

// Is reports whether the token has a modifier.
func (t SemanticToken) Is(modifier string) bool {
	for _, m := range t.Modifiers {
		if m == modifier {
			return true
		}
	}
	return false
}

type semanticLegend struct {
	TokenTypes     []string `json:"tokenTypes"`
	TokenModifiers []string `json:"tokenModifiers"`
}

// SemanticTokens returns the tokens of a whole file; nil when the server
// cannot give them for a whole file.
func (c *Client) SemanticTokens(ctx context.Context, uri string) ([]SemanticToken, error) {
	var opts struct {
		Legend semanticLegend  `json:"legend"`
		Full   json.RawMessage `json:"full"`
	}
	if json.Unmarshal(c.caps["semanticTokensProvider"], &opts) != nil || len(opts.Full) == 0 || string(opts.Full) == "false" {
		return nil, nil
	}
	var res *struct {
		Data []int `json:"data"`
	}
	err := c.conn.Call(ctx, "textDocument/semanticTokens/full", map[string]any{"textDocument": map[string]any{"uri": uri}}, &res)
	if err != nil || res == nil {
		return nil, err
	}
	return decodeTokens(res.Data, opts.Legend), nil
}

// decodeTokens turns the relative numbers of the protocol into tokens.
func decodeTokens(data []int, l semanticLegend) []SemanticToken {
	var out []SemanticToken
	line, start := 0, 0
	for i := 0; i+5 <= len(data); i += 5 {
		if data[i] > 0 {
			line, start = line+data[i], 0
		}
		start += data[i+1]
		t := SemanticToken{Line: line, Start: start, Length: data[i+2]}
		if n := data[i+3]; n >= 0 && n < len(l.TokenTypes) {
			t.Type = l.TokenTypes[n]
		}
		for b, name := range l.TokenModifiers {
			if b < 31 && data[i+4]&(1<<b) != 0 {
				t.Modifiers = append(t.Modifiers, name)
			}
		}
		out = append(out, t)
	}
	return out
}
