package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Notification is a server-initiated message handed to the editor.
type Notification struct {
	Client *Client
	Method string
	Params json.RawMessage
}

// Client is one running language server.
type Client struct {
	Name    string // spec name ("typescript", "tailwind", ...)
	Root    string
	Command []string

	cmd      *exec.Cmd
	conn     *Conn
	caps     map[string]json.RawMessage
	Encoding Encoding
	settings map[string]any
	notify   func(Notification)
	applyFn  func(c *Client, label string, we WorkspaceEdit) bool

	ServerName    string
	ServerVersion string
	Ready         time.Time // when it was initialized

	mu   sync.Mutex
	open map[string]int // uri -> version
}

// StartOptions configure Start.
type StartOptions struct {
	Name        string
	Command     []string
	Root        string
	InitOptions any
	Settings    map[string]any
	Notify      func(Notification)
	// ApplyEdit makes a change the server asks for and reports success.
	ApplyEdit func(c *Client, label string, we WorkspaceEdit) bool
	Stderr    io.Writer
}

// Start launches the server and performs initialize/initialized.
func Start(ctx context.Context, o StartOptions) (*Client, error) {
	if len(o.Command) == 0 {
		return nil, errors.New("empty server command")
	}
	cmd := exec.Command(o.Command[0], o.Command[1:]...)
	cmd.Dir = o.Root
	cmd.Stderr = o.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := &Client{Name: o.Name, Root: o.Root, Command: o.Command, cmd: cmd, settings: o.Settings, notify: o.Notify, applyFn: o.ApplyEdit, open: map[string]int{}, Encoding: UTF16}
	c.conn = NewConn(stdout, stdin, c.handle)
	go func() { _ = cmd.Wait() }()
	if err := c.initialize(ctx, o.InitOptions); err != nil {
		c.Kill()
		return nil, fmt.Errorf("%s: initialize: %w", o.Command[0], err)
	}
	return c, nil
}

// Done is closed when the server exits.
func (c *Client) Done() <-chan struct{} { return c.conn.Done() }

func (c *Client) initialize(ctx context.Context, initOpts any) error {
	rootURI := PathToURI(c.Root)
	params := map[string]any{
		"processId":  os.Getpid(),
		"clientInfo": map[string]any{"name": "ged", "version": "0.1"},
		"rootUri":    rootURI,
		"rootPath":   c.Root,
		"workspaceFolders": []map[string]any{
			{"uri": rootURI, "name": filepath.Base(c.Root)},
		},
		"capabilities": clientCapabilities(),
	}
	if initOpts != nil {
		params["initializationOptions"] = initOpts
	}
	var res struct {
		Capabilities map[string]json.RawMessage `json:"capabilities"`
		ServerInfo   *struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := c.conn.Call(ctx, "initialize", params, &res); err != nil {
		return err
	}
	c.caps = res.Capabilities
	if res.ServerInfo != nil {
		c.ServerName, c.ServerVersion = res.ServerInfo.Name, res.ServerInfo.Version
	}
	var enc string
	if raw, ok := c.caps["positionEncoding"]; ok && json.Unmarshal(raw, &enc) == nil && enc != "" {
		c.Encoding = Encoding(enc)
	}
	if err := c.conn.Notify("initialized", map[string]any{}); err != nil {
		return err
	}
	if len(c.settings) > 0 {
		_ = c.conn.Notify("workspace/didChangeConfiguration", map[string]any{"settings": c.settings})
	}
	c.Ready = time.Now()
	return nil
}

// clientCapabilities declares only what ged really supports.
func clientCapabilities() map[string]any {
	return map[string]any{
		"general": map[string]any{"positionEncodings": []string{"utf-8", "utf-16"}},
		"workspace": map[string]any{
			"configuration":          true,
			"workspaceFolders":       true,
			"workspaceEdit":          map[string]any{"documentChanges": true},
			"applyEdit":              true,
			"fileOperations":         map[string]any{"willRename": true, "didRename": false},
			"diagnostics":            map[string]any{"refreshSupport": true},
			"inlayHint":              map[string]any{"refreshSupport": true},
			"semanticTokens":         map[string]any{"refreshSupport": true},
			"executeCommand":         map[string]any{},
			"didChangeConfiguration": map[string]any{"dynamicRegistration": false},
			"didChangeWatchedFiles":  map[string]any{"dynamicRegistration": false},
			"symbol": map[string]any{
				"symbolKind":     map[string]any{"valueSet": seq(1, 26)},
				"resolveSupport": map[string]any{"properties": []string{"location.range"}},
			},
		},
		"textDocument": map[string]any{
			"synchronization": map[string]any{"didSave": true, "dynamicRegistration": false},
			"definition":      map[string]any{"linkSupport": true},
			"diagnostic":      map[string]any{"tagSupport": map[string]any{"valueSet": []int{TagUnnecessary, TagDeprecated}}},
			"implementation":  map[string]any{"linkSupport": true},
			"typeDefinition":  map[string]any{"linkSupport": true},
			"formatting":      map[string]any{},
			"rangeFormatting": map[string]any{},
			"signatureHelp": map[string]any{
				"signatureInformation": map[string]any{
					"parameterInformation":   map[string]any{"labelOffsetSupport": true},
					"activeParameterSupport": true,
				},
			},
			"codeAction": map[string]any{
				"codeActionLiteralSupport": map[string]any{"codeActionKind": map[string]any{"valueSet": []string{
					"", "quickfix", "refactor", "refactor.extract", "refactor.inline", "refactor.rewrite", "source", "source.organizeImports", "source.fixAll",
				}}},
				"isPreferredSupport": true, "disabledSupport": true, "dataSupport": true,
				"resolveSupport": map[string]any{"properties": []string{"edit"}},
			},
			"references":        map[string]any{},
			"documentHighlight": map[string]any{},
			"hover":             map[string]any{"contentFormat": []string{"markdown", "plaintext"}},
			"completion": map[string]any{
				"completionItem": map[string]any{
					"snippetSupport": true, "insertReplaceSupport": false, "labelDetailsSupport": true,
					// Imports are fetched only for the suggestion that is accepted.
					"resolveSupport": map[string]any{"properties": []string{"additionalTextEdits"}},
				},
				"contextSupport": true,
			},
			"documentSymbol":     map[string]any{"hierarchicalDocumentSymbolSupport": true, "symbolKind": map[string]any{"valueSet": seq(1, 26)}},
			"callHierarchy":      map[string]any{"dynamicRegistration": false},
			"rename":             map[string]any{"prepareSupport": true},
			"publishDiagnostics": map[string]any{"relatedInformation": false, "versionSupport": true, "tagSupport": map[string]any{"valueSet": []int{TagUnnecessary, TagDeprecated}}},
			"inlayHint":          map[string]any{"dynamicRegistration": false},
			"semanticTokens": map[string]any{
				"dynamicRegistration": false,
				"requests":            map[string]any{"full": true},
				"formats":             []string{"relative"},
				"tokenTypes": []string{"namespace", "type", "class", "enum", "interface", "struct", "typeParameter", "parameter", "variable",
					"property", "enumMember", "event", "function", "method", "macro", "keyword", "modifier", "comment", "string", "number", "regexp", "operator", "decorator"},
				"tokenModifiers": []string{"declaration", "definition", "readonly", "static", "deprecated", "abstract", "async", "modification", "documentation", "defaultLibrary"},
			},
		},
		"window": map[string]any{"workDoneProgress": true},
	}
}

func seq(a, b int) []int {
	var out []int
	for i := a; i <= b; i++ {
		out = append(out, i)
	}
	return out
}

// handle answers server requests and forwards notifications.
func (c *Client) handle(method string, params json.RawMessage, isRequest bool) (any, error) {
	switch method {
	case "workspace/configuration":
		var p struct {
			Items []struct {
				Section string `json:"section"`
			} `json:"items"`
		}
		_ = json.Unmarshal(params, &p)
		out := make([]any, len(p.Items))
		for i, it := range p.Items {
			out[i] = lookupSection(c.settings, it.Section)
		}
		return out, nil
	case "workspace/workspaceFolders":
		return []map[string]any{{"uri": PathToURI(c.Root), "name": filepath.Base(c.Root)}}, nil
	case "client/registerCapability", "client/unregisterCapability", "window/workDoneProgress/create":
		return nil, nil
	case "workspace/diagnostic/refresh", "workspace/inlayHint/refresh", "workspace/semanticTokens/refresh":
		if c.notify != nil {
			c.notify(Notification{Client: c, Method: method})
		}
		return nil, nil
	case "window/showMessageRequest":
		if c.notify != nil {
			c.notify(Notification{Client: c, Method: "window/showMessage", Params: params})
		}
		return nil, nil
	case "workspace/applyEdit":
		var p struct {
			Label string        `json:"label"`
			Edit  WorkspaceEdit `json:"edit"`
		}
		ok := c.applyFn != nil && json.Unmarshal(params, &p) == nil && c.applyFn(c, p.Label, p.Edit)
		return map[string]any{"applied": ok}, nil
	}
	if !isRequest {
		if c.notify != nil {
			c.notify(Notification{Client: c, Method: method, Params: params})
		}
		return nil, nil
	}
	return nil, &RPCError{Code: ErrMethodNotFound, Message: "unsupported: " + method}
}

// lookupSection returns settings["a"]["b"] for section "a.b" (nil if absent;
// the whole map for "").
func lookupSection(settings map[string]any, section string) any {
	if section == "" {
		return settings
	}
	var cur any = settings
	for _, part := range strings.Split(section, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[part]
	}
	return cur
}

// Has reports whether a server capability is present and not false.
func (c *Client) Has(cap string) bool {
	raw, ok := c.caps[cap]
	if !ok {
		return false
	}
	s := strings.TrimSpace(string(raw))
	return s != "false" && s != "null"
}

// SyncKind returns 0 (none), 1 (full) or 2 (incremental).
func (c *Client) SyncKind() int {
	raw, ok := c.caps["textDocumentSync"]
	if !ok {
		return 0
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n
	}
	var o struct {
		Change *int `json:"change"`
	}
	if json.Unmarshal(raw, &o) == nil && o.Change != nil {
		return *o.Change
	}
	return 1
}

// SaveIncludesText reports whether didSave should carry the text.
func (c *Client) SaveIncludesText() bool {
	var o struct {
		Save json.RawMessage `json:"save"`
	}
	if json.Unmarshal(c.caps["textDocumentSync"], &o) != nil || len(o.Save) == 0 {
		return false
	}
	var s struct {
		IncludeText bool `json:"includeText"`
	}
	return json.Unmarshal(o.Save, &s) == nil && s.IncludeText
}

// ---- document sync --------------------------------------------------------

// IsOpen reports whether uri was opened on this server.
func (c *Client) IsOpen(uri string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.open[uri]
	return ok
}

// DidOpen sends textDocument/didOpen.
func (c *Client) DidOpen(uri, languageID string, version int, text string) error {
	c.mu.Lock()
	c.open[uri] = version
	c.mu.Unlock()
	return c.conn.Notify("textDocument/didOpen", map[string]any{
		"textDocument": map[string]any{"uri": uri, "languageId": languageID, "version": version, "text": text},
	})
}

// ContentChange is one textDocument/didChange content change event.
type ContentChange struct {
	Range *Range `json:"range,omitempty"`
	Text  string `json:"text"`
}

// DidChange sends textDocument/didChange.
func (c *Client) DidChange(uri string, version int, changes []ContentChange) error {
	c.mu.Lock()
	if _, ok := c.open[uri]; !ok {
		c.mu.Unlock()
		return nil
	}
	c.open[uri] = version
	c.mu.Unlock()
	return c.conn.Notify("textDocument/didChange", map[string]any{
		"textDocument":   map[string]any{"uri": uri, "version": version},
		"contentChanges": changes,
	})
}

// DidSave sends textDocument/didSave.
func (c *Client) DidSave(uri, text string) error {
	if !c.IsOpen(uri) {
		return nil
	}
	p := map[string]any{"textDocument": map[string]any{"uri": uri}}
	if c.SaveIncludesText() {
		p["text"] = text
	}
	return c.conn.Notify("textDocument/didSave", p)
}

// DidClose sends textDocument/didClose.
func (c *Client) DidClose(uri string) error {
	c.mu.Lock()
	_, ok := c.open[uri]
	delete(c.open, uri)
	c.mu.Unlock()
	if !ok {
		return nil
	}
	return c.conn.Notify("textDocument/didClose", map[string]any{"textDocument": map[string]any{"uri": uri}})
}

// FileEvent types for didChangeWatchedFiles.
const (
	FileCreated = 1
	FileChanged = 2
	FileDeleted = 3
)

// DidChangeWatchedFiles forwards changes to files that are not open.
func (c *Client) DidChangeWatchedFiles(events map[string]int) error {
	var list []map[string]any
	for uri, t := range events {
		list = append(list, map[string]any{"uri": uri, "type": t})
	}
	return c.conn.Notify("workspace/didChangeWatchedFiles", map[string]any{"changes": list})
}

// ---- requests -------------------------------------------------------------

func tdp(uri string, pos Position) map[string]any {
	return map[string]any{"textDocument": map[string]any{"uri": uri}, "position": pos}
}

// References asks for references (declaration excluded).
func (c *Client) References(ctx context.Context, uri string, pos Position) ([]Location, error) {
	p := tdp(uri, pos)
	p["context"] = map[string]any{"includeDeclaration": false}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/references", p, &raw); err != nil {
		return nil, err
	}
	return DecodeLocations(raw), nil
}

// DocumentHighlight returns the uses of the symbol at pos in the same file.
func (c *Client) DocumentHighlight(ctx context.Context, uri string, pos Position) ([]Range, error) {
	var list []struct {
		Range Range `json:"range"`
	}
	if err := c.conn.Call(ctx, "textDocument/documentHighlight", tdp(uri, pos), &list); err != nil {
		return nil, err
	}
	out := make([]Range, len(list))
	for i, h := range list {
		out[i] = h.Range
	}
	return out, nil
}

// Hover returns hover text at pos.
func (c *Client) Hover(ctx context.Context, uri string, pos Position) (string, error) {
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/hover", tdp(uri, pos), &raw); err != nil {
		return "", err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	return HoverText(raw), nil
}

// PrepareCallHierarchy returns the items at pos.
func (c *Client) PrepareCallHierarchy(ctx context.Context, uri string, pos Position) ([]CallHierarchyItem, error) {
	var items []CallHierarchyItem
	err := c.conn.Call(ctx, "textDocument/prepareCallHierarchy", tdp(uri, pos), &items)
	return items, err
}

// IncomingCalls returns the callers of item.
func (c *Client) IncomingCalls(ctx context.Context, item CallHierarchyItem) ([]CallHierarchyIncomingCall, error) {
	var calls []CallHierarchyIncomingCall
	err := c.conn.Call(ctx, "callHierarchy/incomingCalls", map[string]any{"item": item}, &calls)
	return calls, err
}

// PrepareRename asks whether the symbol at pos can be renamed. ok=false
// means the server refused (nothing renamable there); r is nil when the
// server wants the client to pick the word itself.
func (c *Client) PrepareRename(ctx context.Context, uri string, pos Position) (r *Range, placeholder string, ok bool, err error) {
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/prepareRename", tdp(uri, pos), &raw); err != nil {
		return nil, "", false, err
	}
	r, placeholder, ok = DecodePrepareRename(raw)
	return r, placeholder, ok, nil
}

// CanPrepareRename reports whether the server supports prepareRename.
func (c *Client) CanPrepareRename() bool {
	var o struct {
		PrepareProvider bool `json:"prepareProvider"`
	}
	return json.Unmarshal(c.caps["renameProvider"], &o) == nil && o.PrepareProvider
}

// Rename asks for the edits that rename the symbol at pos to newName.
func (c *Client) Rename(ctx context.Context, uri string, pos Position, newName string) (WorkspaceEdit, error) {
	p := tdp(uri, pos)
	p["newName"] = newName
	var we WorkspaceEdit
	err := c.conn.Call(ctx, "textDocument/rename", p, &we)
	return we, err
}

// DocumentSymbols returns the symbols of a document (hierarchical or flat).
func (c *Client) DocumentSymbols(ctx context.Context, uri string) ([]DocumentSymbol, error) {
	var syms []DocumentSymbol
	err := c.conn.Call(ctx, "textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": uri}}, &syms)
	return syms, err
}

// WorkspaceSymbols runs workspace/symbol.
func (c *Client) WorkspaceSymbols(ctx context.Context, query string) ([]SymbolInformation, error) {
	var syms []SymbolInformation
	err := c.conn.Call(ctx, "workspace/symbol", map[string]any{"query": query}, &syms)
	return syms, err
}

// ResolveWorkspaceSymbol fills in a missing range.
func (c *Client) ResolveWorkspaceSymbol(ctx context.Context, s SymbolInformation) (SymbolInformation, error) {
	var out SymbolInformation
	err := c.conn.Call(ctx, "workspaceSymbol/resolve", s, &out)
	return out, err
}

// SymbolLocation decodes the location of a workspace symbol; ok=false when
// it only has a URI (needs resolve).
func SymbolLocation(s SymbolInformation) (Location, bool) {
	var l struct {
		URI   string `json:"uri"`
		Range *Range `json:"range"`
	}
	if json.Unmarshal(s.Location, &l) != nil {
		return Location{}, false
	}
	if l.Range == nil {
		return Location{URI: l.URI}, false
	}
	return Location{URI: l.URI, Range: *l.Range}, true
}

// Shutdown performs shutdown/exit and waits briefly for the process.
func (c *Client) Shutdown() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = c.conn.Call(ctx, "shutdown", nil, nil)
	_ = c.conn.Notify("exit", nil)
	select {
	case <-c.conn.Done():
	case <-time.After(time.Second):
	}
	c.Kill()
}

// Kill stops the process.
func (c *Client) Kill() {
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
}

// Completion asks for completion items at pos. trigger is the character
// that triggered the request ("" for an explicit or identifier request).
func (c *Client) Completion(ctx context.Context, uri string, pos Position, trigger string) (items []CompletionItem, incomplete bool, err error) {
	p := tdp(uri, pos)
	if trigger != "" {
		p["context"] = map[string]any{"triggerKind": 2, "triggerCharacter": trigger}
	} else {
		p["context"] = map[string]any{"triggerKind": 1}
	}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/completion", p, &raw); err != nil {
		return nil, false, err
	}
	items, incomplete = DecodeCompletion(raw)
	return items, incomplete, nil
}

// ResolvesCompletion reports whether the server completes items on demand.
func (c *Client) ResolvesCompletion() bool {
	var p struct {
		ResolveProvider bool `json:"resolveProvider"`
	}
	if raw, ok := c.caps["completionProvider"]; ok {
		_ = json.Unmarshal(raw, &p)
	}
	return p.ResolveProvider
}

// ResolveCompletion fills in what the server left out of it (imports).
func (c *Client) ResolveCompletion(ctx context.Context, it CompletionItem) (CompletionItem, error) {
	var out CompletionItem
	err := c.conn.Call(ctx, "completionItem/resolve", it.Raw, &out)
	return out, err
}

// TriggerCharacters returns the server's completion trigger characters.
func (c *Client) TriggerCharacters() []string {
	var p struct {
		TriggerCharacters []string `json:"triggerCharacters"`
	}
	if raw, ok := c.caps["completionProvider"]; ok {
		_ = json.Unmarshal(raw, &p)
	}
	return p.TriggerCharacters
}
