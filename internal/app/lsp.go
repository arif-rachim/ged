package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/config"
	"github.com/arif-rachim/ged/internal/langs"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/ui"
	"github.com/arif-rachim/ged/internal/view"
)

// lspTimeout bounds every request.
const lspTimeout = 10 * time.Second

type diagLine struct {
	line     int
	severity int
	source   string
	message  string
	rng      lsp.Range
	raw      json.RawMessage
}

type lspState struct {
	diagGen int // counts new lists of problems
	mgr     *lsp.Manager
	specs   map[string]*lsp.Spec
	pending map[*Document]map[lsp.Encoding][]lsp.ContentChange
	full    map[*Document]bool
	flushQ  bool
	// diags: absolute path -> server name -> diagnostics
	diags     map[string]map[string][]diagLine
	failures  map[string]string // server name -> message
	progress  string
	hinted    map[string]bool
	twRoots   map[string]string // server + dir -> secondary server root ("" = none)
	secondary []string          // names of the secondary servers, sorted
	hover     []string
	comp      *completion
	compSeq   int
	twMu      sync.Mutex
	install   installState
	sig       *signature
	sigSeq    int
	gen       int // changes sent to servers so far
	pulled    pullKey
	pullSeq   int
}

type lspReadyMsg struct{ c *lsp.Client }
type lspFailedMsg struct{ name, root, msg string }
type lspNotifyMsg struct{ n lsp.Notification }
type lspFlushMsg struct{}

func (m *Model) initLSP() {
	specs := langs.Specs(m.cfg)
	m.lsp = &lspState{
		specs:    specs,
		pending:  map[*Document]map[lsp.Encoding][]lsp.ContentChange{},
		full:     map[*Document]bool{},
		diags:    map[string]map[string][]diagLine{},
		failures: map[string]string{},
		hinted:   map[string]bool{},
		twRoots:  map[string]string{},
		install:  newInstallState(),
	}
}

func (m *Model) startLSP() {
	mgr := lsp.NewManager(m.lsp.specs)
	mgr.Notify = func(n lsp.Notification) { m.send(lspNotifyMsg{n}) }
	mgr.Ready = func(c *lsp.Client) { m.send(lspReadyMsg{c}) }
	mgr.Failed = func(name, root, msg string) { m.send(lspFailedMsg{name, root, msg}) }
	mgr.ApplyEdit = m.serverEdit
	m.lsp.mgr = mgr
	for _, d := range m.docs {
		m.lspDidOpen(d)
	}
}

func (m *Model) stopLSP() {
	m.lsp.install.cancel()
	if m.lsp.mgr != nil {
		m.lsp.mgr.Shutdown()
	}
}

type attachment struct {
	name, root string
	primary    bool
}

// attachments lists the servers a document belongs to: its primary
// server plus Tailwind when a Tailwind root is found.
func (m *Model) attachments(d *Document) []attachment {
	if d.Untitled() {
		return nil
	}
	var out []attachment
	own := m.lsp.specs[d.Lang.Server]
	if own != nil && d.Lang.Server != "" {
		out = append(out, attachment{name: own.Name, root: own.FindRoot(d.Abs, m.root), primary: true})
	}
	for _, name := range m.secondaryNames() {
		if s := m.lsp.specs[name]; s.Serves(d.Lang.LSPID) && s.RootFor != nil {
			if root := m.secondaryRoot(s, own, d.Abs); root != "" {
				out = append(out, attachment{name: name, root: root})
			}
		}
	}
	return out
}

// canJoin reports whether a secondary server with CanRun is installed,
// will work in root, and is not the program the file's own server runs
// already (typescript-language-server serving TypeScript itself).
func canJoin(s, own *lsp.Spec, root string) bool {
	cmd, ok := s.Resolve()
	if !ok || !s.CanRun(root, cmd) {
		return false
	}
	if own != nil {
		if oc, ok := own.Resolve(); ok && filepath.Base(oc[0]) == filepath.Base(cmd[0]) {
			return false
		}
	}
	return true
}

// secondaryNames are the servers that join a file's own (Tailwind, Ruff),
// sorted.
func (m *Model) secondaryNames() []string {
	if m.lsp.secondary == nil {
		m.lsp.secondary = []string{}
		for name, s := range m.lsp.specs {
			if s.Secondary {
				m.lsp.secondary = append(m.lsp.secondary, name)
			}
		}
		sort.Strings(m.lsp.secondary)
	}
	return m.lsp.secondary
}

// secondaryRoot is the root of a secondary server for a file, remembered
// per folder: finding a Tailwind root can walk the project.
func (m *Model) secondaryRoot(s, own *lsp.Spec, abs string) string {
	key := s.Name + "\x00" + filepath.Dir(abs)
	m.lsp.twMu.Lock()
	r, ok := m.lsp.twRoots[key]
	m.lsp.twMu.Unlock()
	if ok {
		return r
	}
	r = s.RootFor(abs, m.root, m.cfg.IgnoreDirs)
	if r != "" && s.CanRun != nil && !canJoin(s, own, r) {
		r = ""
	}
	m.lsp.twMu.Lock()
	m.lsp.twRoots[key] = r
	m.lsp.twMu.Unlock()
	return r
}

// clients returns the running clients of d (primary first).
func (m *Model) clients(d *Document) []*lsp.Client {
	if m.lsp.mgr == nil {
		return nil
	}
	var out []*lsp.Client
	for _, a := range m.attachments(d) {
		if c := m.lsp.mgr.Get(a.name, a.root); c != nil {
			out = append(out, c)
		}
	}
	return out
}

func (m *Model) primary(d *Document) *lsp.Client {
	if m.lsp.mgr == nil {
		return nil
	}
	for _, a := range m.attachments(d) {
		if a.primary {
			return m.lsp.mgr.Get(a.name, a.root)
		}
	}
	return nil
}

func uri(d *Document) string { return lsp.PathToURI(d.Abs) }

func (m *Model) lspDidOpen(d *Document) {
	if m.lsp.mgr == nil || d.Untitled() {
		return
	}
	m.flushDoc(d)
	for _, a := range m.attachments(d) {
		if a.name == "bash" && !m.lsp.hinted["shellcheck"] {
			if _, err := exec.LookPath("shellcheck"); err != nil {
				m.lsp.hinted["shellcheck"] = true
				m.setStatus("Bash diagnostics need shellcheck (apt install shellcheck / brew install shellcheck)")
			}
		}
		if c := m.lsp.mgr.Ensure(a.name, a.root); c != nil && !c.IsOpen(uri(d)) {
			_ = c.DidOpen(uri(d), d.Lang.LSPID, d.lspVersion, d.Buf.Text())
		}
	}
}

func (m *Model) lspDidClose(d *Document) {
	for _, c := range m.clients(d) {
		_ = c.DidClose(uri(d))
	}
	delete(m.lsp.pending, d)
	delete(m.lsp.full, d)
	delete(m.lsp.diags, d.Abs)
}

func (m *Model) lspDidSave(d *Document) {
	m.flushDoc(d)
	for _, c := range m.clients(d) {
		_ = c.DidSave(uri(d), d.Buf.Text())
	}
}

// lspOnChange converts a buffer change into LSP content changes right
// away, while the text before the change start is still known, for each
// position encoding.
func (m *Model) lspOnChange(d *Document, ch buffer.Change) {
	if m.lsp.mgr == nil || d.Untitled() {
		return
	}
	p := m.lsp.pending[d]
	if p == nil {
		p = map[lsp.Encoding][]lsp.ContentChange{}
		m.lsp.pending[d] = p
	}
	prefix := d.Buf.Line(ch.Start.Line)[:ch.Start.Col]
	for _, enc := range []lsp.Encoding{lsp.UTF8, lsp.UTF16, lsp.UTF32} {
		r := changeRange(prefix, ch, enc)
		p[enc] = append(p[enc], lsp.ContentChange{Range: &r, Text: ch.NewText})
	}
	if !m.lsp.flushQ {
		m.lsp.flushQ = true
		m.cmd(tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return lspFlushMsg{} }))
	}
}

// changeRange computes the LSP range of the replaced text. prefix is the
// start line up to the change start (unchanged by the edit).
func changeRange(prefix []rune, ch buffer.Change, enc lsp.Encoding) lsp.Range {
	start := lsp.Position{Line: ch.Start.Line, Character: lsp.UnitLen(string(prefix), enc)}
	end := start
	if i := strings.LastIndexByte(ch.OldText, '\n'); i >= 0 {
		end.Line += strings.Count(ch.OldText, "\n")
		end.Character = lsp.UnitLen(ch.OldText[i+1:], enc)
	} else {
		end.Character += lsp.UnitLen(ch.OldText, enc)
	}
	return lsp.Range{Start: start, End: end}
}

// flushDoc sends pending changes of d to every attached server.
func (m *Model) flushDoc(d *Document) {
	p := m.lsp.pending[d]
	if len(p) == 0 {
		return
	}
	delete(m.lsp.pending, d)
	d.lspVersion++
	m.lsp.gen++
	var text string
	for _, c := range m.clients(d) {
		if !c.IsOpen(uri(d)) {
			continue
		}
		if c.SyncKind() == 2 {
			_ = c.DidChange(uri(d), d.lspVersion, p[c.Encoding])
			continue
		}
		if text == "" {
			text = d.Buf.Text()
		}
		_ = c.DidChange(uri(d), d.lspVersion, []lsp.ContentChange{{Text: text}})
	}
}

func (m *Model) flushAll() {
	m.lsp.flushQ = false
	for d := range m.lsp.pending {
		m.flushDoc(d)
	}
}

func (m *Model) tickLSP(time.Time) {}

// externalChanges forwards changes to files that are not open to the
// servers (workspace/didChangeWatchedFiles) and the symbol index.
func (m *Model) externalChanges(paths []string) {
	if len(paths) == 0 {
		return
	}
	for _, p := range paths {
		m.indexFile(p)
	}
	m.refreshGit()
	if m.lsp.mgr == nil {
		return
	}
	events := map[string]int{}
	for _, p := range paths {
		if m.findDoc(p) >= 0 {
			continue
		}
		t := lsp.FileChanged
		if _, err := os.Stat(p); err != nil {
			t = lsp.FileDeleted
		}
		events[lsp.PathToURI(p)] = t
	}
	if len(events) == 0 {
		return
	}
	for _, c := range m.lsp.mgr.Clients() {
		_ = c.DidChangeWatchedFiles(events)
		m.lsp.gen++
	}
}

func (m *Model) handleLSPMsg(msg tea.Msg) {
	switch msg := msg.(type) {
	case lspFlushMsg:
		m.flushAll()
	case lspReadyMsg:
		delete(m.lsp.failures, msg.c.Name)
		for _, d := range m.docs {
			for _, a := range m.attachments(d) {
				if a.name == msg.c.Name && a.root == msg.c.Root && !msg.c.IsOpen(uri(d)) {
					m.flushDoc(d)
					_ = msg.c.DidOpen(uri(d), d.Lang.LSPID, d.lspVersion, d.Buf.Text())
				}
			}
		}
		m.onServerReady(msg.c)
	case lspFailedMsg:
		m.lsp.failures[msg.name] = msg.msg
		if !m.lsp.hinted["fail:"+msg.name] {
			m.lsp.hinted["fail:"+msg.name] = true
			m.setError(msg.name + " language server: " + msg.msg)
		}
	case installedMsg:
		m.onInstalled(msg)
	case lspNotifyMsg:
		m.onNotification(msg.n)
	case lspLocationsMsg:
		m.onLocations(msg)
	case lspHoverMsg:
		m.onHover(msg)
	case compTickMsg:
		m.onCompTick(msg)
	case lspCompletionMsg:
		m.onCompletion(msg)
	case pullTickMsg:
		m.onPullTick(msg)
	case pullMsg:
		m.onPull(msg)
	case lspActionsMsg:
		m.onActions(msg)
	case sourceActionMsg:
		m.onSourceAction(msg)
	case lspEditMsg:
		m.onEdit(msg)
	case lspSignatureMsg:
		m.onSignature(msg)
	case formattedMsg:
		m.onFormatted(msg)
	case lspImportMsg:
		m.onImport(msg)
	case lspCallsMsg:
		m.onCalls(msg)
	case lspPrepareRenameMsg:
		m.onPrepareRename(msg)
	case lspRenameMsg:
		m.onRename(msg)
	default:
		m.handleSymbolMsg(msg)
	}
}

// setDiags replaces the problems one server reports for a file.
func (m *Model) setDiags(path, server string, diags []lsp.Diagnostic) {
	m.lsp.diagGen++
	var list []diagLine
	for _, dg := range diags {
		src := dg.Source
		if src == "" {
			src = server
		}
		sev := dg.Severity
		if sev == 0 {
			sev = lsp.SevError
		}
		list = append(list, diagLine{line: dg.Range.Start.Line, severity: sev, source: src, message: dg.Message, rng: dg.Range, raw: dg.Raw})
	}
	if m.lsp.diags[path] == nil {
		m.lsp.diags[path] = map[string][]diagLine{}
	}
	m.lsp.diags[path][server] = list
}

func (m *Model) onNotification(n lsp.Notification) {
	switch n.Method {
	case "textDocument/publishDiagnostics":
		var p lsp.PublishDiagnosticsParams
		if jsonUnmarshal(n.Params, &p) != nil {
			return
		}
		path := lsp.URIToPath(p.URI)
		m.setDiags(path, n.Client.Name, p.Diagnostics)
	case "workspace/diagnostic/refresh":
		m.lsp.gen++
	case "window/showMessage":
		var p struct {
			Type    int    `json:"type"`
			Message string `json:"message"`
		}
		if jsonUnmarshal(n.Params, &p) == nil && p.Type <= 2 {
			m.setError(n.Client.Name + ": " + p.Message)
		}
	case "$/progress":
		var p struct {
			Value struct {
				Kind    string `json:"kind"`
				Title   string `json:"title"`
				Message string `json:"message"`
			} `json:"value"`
		}
		if jsonUnmarshal(n.Params, &p) == nil {
			if p.Value.Kind == "end" {
				m.lsp.progress = ""
			} else if p.Value.Title != "" {
				m.lsp.progress = p.Value.Title
			}
		}
	}
}

// ---- status, gutter, diagnostics ------------------------------------------

func (m *Model) lspStatus(d *Document) string {
	if m.lsp.mgr == nil || d.Untitled() {
		return ""
	}
	atts := m.attachments(d)
	if len(atts) == 0 {
		return ""
	}
	var names []string
	starting := false
	for _, a := range atts {
		c := m.lsp.mgr.Get(a.name, a.root)
		switch {
		case c != nil:
			n := filepath.Base(c.Command[0])
			names = append(names, n)
		case m.lsp.install.running[a.name]:
			names = append(names, a.name+" installing…")
		case m.lsp.failures[a.name] != "":
			names = append(names, a.name+"✗")
		default:
			starting = true
		}
	}
	s := "LSP: " + strings.Join(names, "+")
	if starting {
		s += " (starting…)"
	}
	if m.lsp.progress != "" {
		s += " " + m.lsp.progress
	}
	return s
}

func (m *Model) docDiags(d *Document) []diagLine {
	var out []diagLine
	for _, list := range m.lsp.diags[d.Abs] {
		out = append(out, list...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].line != out[j].line {
			return out[i].line < out[j].line
		}
		return out[i].severity < out[j].severity
	})
	return out
}

func (m *Model) gutterFor(d *Document) map[int]view.GutterMark {
	ds := m.docDiags(d)
	out := map[int]view.GutterMark{}
	for _, b := range m.bookmarks {
		if b.Path == d.Abs {
			out[b.Line] = view.GutterMark{Char: '⚑', Style: m.theme.Info}
		}
	}
	for _, dg := range ds {
		if g, ok := out[dg.line]; ok && g.Char == '●' {
			continue // an error already marks the line
		}
		switch dg.severity {
		case lsp.SevError:
			out[dg.line] = view.GutterMark{Char: '●', Style: m.theme.Error}
		case lsp.SevWarning:
			out[dg.line] = view.GutterMark{Char: '▲', Style: m.theme.Warning}
		default:
			if _, ok := out[dg.line]; !ok {
				out[dg.line] = view.GutterMark{Char: '·', Style: m.theme.Info}
			}
		}
	}
	return out
}

func (m *Model) diagnosticAtCursor() string {
	d := m.doc()
	var parts []string
	for _, dg := range m.docDiags(d) {
		if dg.line == d.Buf.Cursor.Line {
			parts = append(parts, "["+dg.source+"] "+strings.ReplaceAll(dg.message, "\n", " "))
		}
	}
	return strings.Join(parts, "  ")
}

func (m *Model) showDiagnostics() {
	d := m.doc()
	ds := m.docDiags(d)
	if len(ds) == 0 {
		m.setStatus("No problems in " + d.Name())
		return
	}
	var items []ui.Item
	for _, dg := range ds {
		badge := map[int]string{1: "E", 2: "W", 3: "I", 4: "H"}[dg.severity]
		items = append(items, ui.Item{Badge: badge, BadgeFG: m.severityColor(dg.severity), Label: itoa(dg.line+1) + ": " + strings.ReplaceAll(dg.message, "\n", " "), Detail: dg.source,
			Data: resultTarget{abs: d.Abs, line: dg.line}})
	}
	m.showResults("Problems: "+d.Name(), plural(len(ds), "problem"), items)
}

func (m *Model) restartServers() {
	if m.lsp.mgr == nil {
		return
	}
	m.lsp.mgr.Restart()
	m.lsp.failures = map[string]string{}
	m.lsp.hinted = map[string]bool{}
	for _, d := range m.docs {
		m.lspDidOpen(d)
	}
	m.setStatus("Restarting language servers…")
}

// ---- position helpers ------------------------------------------------------

// lineText returns line i of abs from an open buffer or the file on disk.
func (m *Model) lineText(abs string, i int, cache map[string][]string) []rune {
	if j := m.findDoc(abs); j >= 0 {
		return m.docs[j].Buf.Line(i)
	}
	lines, ok := cache[abs]
	if !ok {
		data, _ := os.ReadFile(abs)
		lines = strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		cache[abs] = lines
	}
	if i < 0 || i >= len(lines) {
		return nil
	}
	return []rune(lines[i])
}

func (m *Model) cursorPosition(d *Document, c *lsp.Client) lsp.Position {
	cur := d.Buf.Cursor
	return lsp.Position{Line: cur.Line, Character: lsp.ToLSPChar(d.Buf.Line(cur.Line), cur.Col, c.Encoding)}
}

// target converts an LSP location to a jump target.
func (m *Model) target(l lsp.Location, enc lsp.Encoding, cache map[string][]string) resultTarget {
	abs := lsp.URIToPath(l.URI)
	sl := m.lineText(abs, l.Range.Start.Line, cache)
	t := resultTarget{abs: abs, line: l.Range.Start.Line, col: lsp.FromLSPChar(sl, l.Range.Start.Character, enc)}
	if l.Range.End.Line == l.Range.Start.Line {
		t.endCol = lsp.FromLSPChar(sl, l.Range.End.Character, enc)
	}
	return t
}

// ---- requests ----------------------------------------------------------------

type lspLocationsMsg struct {
	kind string // "definition" | "references"
	locs []lsp.Location
	enc  lsp.Encoding
	err  error
	word string
}

type lspHoverMsg struct {
	parts []string
	err   error
}

func (m *Model) requestCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), lspTimeout)
}

func (m *Model) needPrimary(d *Document, feature string) *lsp.Client {
	c := m.primary(d)
	if c != nil {
		m.flushDoc(d)
		return c
	}
	if len(m.attachments(d)) == 0 {
		m.setStatus("No language server for " + d.Lang.Name)
	} else if msg := m.lsp.failures[d.Lang.Server]; msg != "" {
		m.setError(d.Lang.Server + ": " + msg)
	} else {
		m.setStatus("Language server is starting…")
	}
	return nil
}

func (m *Model) wordAtCursor() string {
	d := m.doc()
	return d.Buf.TextRange(d.Buf.WordAt(d.Buf.Cursor))
}

func (m *Model) gotoDefinition() {
	d := m.doc()
	word := m.wordAtCursor()
	c := m.primary(d)
	if c == nil || !c.Has("definitionProvider") {
		// No server: use the symbol index.
		if m.fallbackDefinition(word) {
			return
		}
		m.needPrimary(d, "definition")
		return
	}
	m.flushDoc(d)
	pos, u := m.cursorPosition(d, c), uri(d)
	m.setStatus("Finding definition…")
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		locs, err := c.Locations(ctx, "definition", u, pos)
		return lspLocationsMsg{kind: "definition", locs: locs, enc: c.Encoding, err: err, word: word}
	})
}

// gotoRelated jumps to the implementations or the type of the symbol at the
// cursor, which only a language server knows.
func (m *Model) gotoRelated(what, title string) {
	d := m.doc()
	c := m.needPrimary(d, title)
	if c == nil {
		return
	}
	if !c.Has(what + "Provider") {
		m.setStatus("The " + d.Lang.Name + " language server cannot find the " + title)
		return
	}
	pos, u, word := m.cursorPosition(d, c), uri(d), m.wordAtCursor()
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		locs, err := c.Locations(ctx, what, u, pos)
		return lspLocationsMsg{kind: title, locs: locs, enc: c.Encoding, err: err, word: word}
	})
}

func (m *Model) findUsages() {
	d := m.doc()
	c := m.primary(d)
	if c == nil || !c.Has("referencesProvider") {
		m.textUsages(m.wordAtCursor())
		return
	}
	m.flushDoc(d)
	pos, u, word := m.cursorPosition(d, c), uri(d), m.wordAtCursor()
	m.setStatus("Finding usages of " + word + "…")
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		locs, err := c.References(ctx, u, pos)
		return lspLocationsMsg{kind: "references", locs: locs, enc: c.Encoding, err: err, word: word}
	})
}

func (m *Model) onLocations(msg lspLocationsMsg) {
	if msg.err != nil {
		m.setError(msg.kind + ": " + msg.err.Error())
		return
	}
	cache := map[string][]string{}
	var targets []resultTarget
	for _, l := range msg.locs {
		targets = append(targets, m.target(l, msg.enc, cache))
	}
	switch msg.kind {
	case "definition":
		switch len(targets) {
		case 0:
			if !m.fallbackDefinition(msg.word) {
				m.setStatus("No definition found for " + msg.word)
			}
		case 1:
			m.setStatus("")
			m.jumpTo(targets[0])
		default:
			m.pickTargets("Definitions of "+msg.word, targets, cache)
		}
	case "references":
		m.serverUsages(msg.word, targets)
	default:
		switch len(targets) {
		case 0:
			m.setStatus("No " + msg.kind + " found for " + msg.word)
		case 1:
			m.setStatus("")
			m.jumpTo(targets[0])
		default:
			m.pickTargets(strings.ToUpper(msg.kind[:1])+msg.kind[1:]+" of "+msg.word, targets, cache)
		}
	}
}

// pickTargets shows several jump targets in a picker.
func (m *Model) pickTargets(title string, targets []resultTarget, cache map[string][]string) {
	var items []ui.Item
	for _, t := range targets {
		text := strings.TrimSpace(string(m.lineText(t.abs, t.line, cache)))
		items = append(items, ui.Item{Label: relPath(m.root, t.abs) + ":" + itoa(t.line+1), Detail: text, Data: t})
	}
	p := &picker{title: title}
	p.query = func(q string, _ int) {
		var out []ui.Item
		for _, it := range items {
			if q == "" || strings.Contains(strings.ToLower(it.Label+it.Detail), strings.ToLower(q)) {
				out = append(out, it)
			}
		}
		p.list.SetItems(out)
	}
	p.accept = func(it *ui.Item, _ bool) {
		if t, ok := it.Data.(resultTarget); ok {
			m.jumpTo(t)
		}
	}
	m.openPicker(p)
}

func (m *Model) hover() {
	d := m.doc()
	cs := m.clients(d)
	if len(cs) == 0 {
		m.needPrimary(d, "hover")
		return
	}
	m.flushDoc(d)
	type req struct {
		c   *lsp.Client
		pos lsp.Position
	}
	var reqs []req
	for _, c := range cs {
		if c.Has("hoverProvider") {
			reqs = append(reqs, req{c, m.cursorPosition(d, c)})
		}
	}
	u := uri(d)
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		var parts []string
		var firstErr error
		for _, r := range reqs {
			t, err := r.c.Hover(ctx, u, r.pos)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			if t = strings.TrimSpace(t); t != "" {
				if len(reqs) > 1 {
					t = "── " + r.c.Name + " ──\n" + t
				}
				parts = append(parts, t)
			}
		}
		return lspHoverMsg{parts: parts, err: firstErr}
	})
}

func (m *Model) onHover(msg lspHoverMsg) {
	if len(msg.parts) == 0 {
		if msg.err != nil {
			m.setError("hover: " + msg.err.Error())
		} else {
			m.setStatus("No hover information")
		}
		return
	}
	text := strings.Join(msg.parts, "\n\n")
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			continue
		}
		lines = append(lines, l)
	}
	m.lsp.hover = lines
}

// renderHover draws the hover popup under (or above) the cursor.
func (m *Model) renderHover(lines []string, cx, cy int) {
	h := m.lsp.hover
	if len(h) == 0 || cx < 0 {
		return
	}
	w := 0
	for _, l := range h {
		w = max(w, view.StringWidth(l))
	}
	w = min(w+2, m.width-2, 100)
	rows := min(len(h), 15)
	x := min(max(0, cx-2), m.width-w)
	y := cy + 1
	if y+rows >= len(lines)-1 {
		y = max(1, cy-rows)
	}
	st := m.theme.Panel
	for i := 0; i < rows && y+i < len(lines); i++ {
		lines[y+i] = overlayLine(lines[y+i], st.SGR()+view.Fit(" "+h[i], w)+view.Reset, x, w, m.width)
	}
}

// ---- call hierarchy -------------------------------------------

type callNode struct {
	c        *lsp.Client
	item     lsp.CallHierarchyItem
	site     *lsp.Location // the call site for jumping (nil for the root)
	depth    int
	expanded bool
}

type lspCallsMsg struct {
	parent *callNode // nil: roots from prepareCallHierarchy
	c      *lsp.Client
	roots  []lsp.CallHierarchyItem
	calls  []lsp.CallHierarchyIncomingCall
	err    error
	word   string
}

// showCallers is the call hierarchy: who calls this function, who calls
// them, and so on. Only a language server can tell.
func (m *Model) showCallers() {
	d := m.doc()
	c := m.needPrimary(d, "call hierarchy")
	if c == nil {
		return
	}
	if !c.Has("callHierarchyProvider") {
		m.setStatus(d.Lang.Name + " language server has no call hierarchy; use " + m.keyHint("find-usages") + " (find usages)")
		return
	}
	pos, u, word := m.cursorPosition(d, c), uri(d), m.wordAtCursor()
	m.setStatus("Finding callers of " + word + "…")
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		items, err := c.PrepareCallHierarchy(ctx, u, pos)
		return lspCallsMsg{c: c, roots: items, err: err, word: word}
	})
}

func (m *Model) fetchCallers(n *callNode) {
	c, item := n.c, n.item
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		calls, err := c.IncomingCalls(ctx, item)
		return lspCallsMsg{parent: n, c: c, calls: calls, err: err}
	})
}

func (m *Model) callItem(n *callNode) ui.Item {
	arrow := "▸"
	if n.expanded {
		arrow = "▾"
	}
	path := lsp.URIToPath(n.item.URI)
	line := n.item.SelectionRange.Start.Line
	if n.site != nil {
		line = n.site.Range.Start.Line
	}
	return ui.Item{Badge: arrow, Label: n.item.Name, Detail: relPath(m.root, path) + ":" + itoa(line+1), Indent: n.depth, Data: n}
}

func (m *Model) onCalls(msg lspCallsMsg) {
	if msg.err != nil && msg.parent != nil {
		m.setError("call hierarchy: " + msg.err.Error())
		return
	}
	if msg.parent == nil {
		if len(msg.roots) == 0 {
			// Some servers answer with an error for a variable, not a list.
			s := "Call hierarchy works on functions and methods; for others use " + m.keyHint("find-usages") + " (find usages)"
			if msg.err != nil {
				s += ". Server: " + msg.err.Error()
			}
			m.setStatus(s)
			return
		}
		var items []ui.Item
		var roots []*callNode
		for _, it := range msg.roots {
			n := &callNode{c: msg.c, item: it, expanded: true}
			roots = append(roots, n)
			items = append(items, m.callItem(n))
		}
		p := &panel{title: "Callers of " + msg.word, info: "→ expand  ← collapse  Enter: go to call site", focused: true}
		p.list.SetItems(items)
		p.accept = func(it *ui.Item) {
			n := it.Data.(*callNode)
			cache := map[string][]string{}
			loc := lsp.Location{URI: n.item.URI, Range: n.item.SelectionRange}
			if n.site != nil {
				loc = *n.site
			}
			m.jumpTo(m.target(loc, n.c.Encoding, cache))
		}
		p.expand = func(it *ui.Item, open bool) {
			n := it.Data.(*callNode)
			if open && !n.expanded {
				n.expanded = true
				m.fetchCallers(n)
			} else if !open && n.expanded {
				n.expanded = false
				m.removeChildren(p, n)
			}
			m.refreshCallItem(p, n)
		}
		m.panel = p
		for _, n := range roots {
			m.fetchCallers(n)
		}
		return
	}
	p := m.panel
	if p == nil || p.expand == nil {
		return
	}
	idx := -1
	for i, it := range p.list.Items {
		if it.Data == msg.parent {
			idx = i
		}
	}
	if idx < 0 || !msg.parent.expanded {
		return
	}
	var kids []ui.Item
	for _, call := range msg.calls {
		site := lsp.Location{URI: call.From.URI, Range: call.From.SelectionRange}
		if len(call.FromRanges) > 0 {
			site.Range = call.FromRanges[0]
		}
		n := &callNode{c: msg.c, item: call.From, site: &site, depth: msg.parent.depth + 1}
		kids = append(kids, m.callItem(n))
	}
	if len(kids) == 0 {
		kids = append(kids, ui.Item{Label: "(no callers)", Indent: msg.parent.depth + 1, Header: true})
	}
	items := append([]ui.Item{}, p.list.Items[:idx+1]...)
	items = append(items, kids...)
	items = append(items, p.list.Items[idx+1:]...)
	sel := p.list.Sel
	p.list.Items = items
	p.list.Sel = sel
	if msg.parent.depth == 0 {
		p.info = plural(len(msg.calls), "caller") + "   → expand  ← collapse  Enter: go to call site"
	}
}

func (m *Model) removeChildren(p *panel, n *callNode) {
	idx := -1
	for i, it := range p.list.Items {
		if it.Data == n {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	end := idx + 1
	for end < len(p.list.Items) && p.list.Items[end].Indent > n.depth {
		end++
	}
	p.list.Items = append(p.list.Items[:idx+1], p.list.Items[end:]...)
}

func (m *Model) refreshCallItem(p *panel, n *callNode) {
	for i, it := range p.list.Items {
		if it.Data == n {
			p.list.Items[i] = m.callItem(n)
		}
	}
}

// ---- --check-servers ---------------------------------------------------------

// CheckServers prints, per language, the server binary found (or how to
// install one) and its version.
func CheckServers(w io.Writer, cfg *config.Config) {
	specs := langs.Specs(cfg)
	for _, def := range langs.Servers() {
		o := struct{ langs string }{def.Short}
		s := specs[def.Name]
		if s == nil {
			fmt.Fprintf(w, "%-14s disabled in config\n", o.langs)
			continue
		}
		cmd, ok := s.Resolve()
		if !ok {
			fmt.Fprintf(w, "%-14s MISSING   install: %s\n", o.langs, s.Install)
			continue
		}
		fmt.Fprintf(w, "%-14s %-40s %s\n", o.langs, strings.Join(cmd, " "), s.Version(cmd[0]))
	}
	if p, err := exec.LookPath("rg"); err == nil {
		fmt.Fprintf(w, "%-14s %s\n", "Search", p)
	} else {
		fmt.Fprintf(w, "%-14s rg not found (using the built-in search; install ripgrep for speed)\n", "Search")
	}
	if _, err := exec.LookPath("shellcheck"); err != nil {
		fmt.Fprintf(w, "%-14s shellcheck not found (Bash diagnostics need it)\n", "Bash lint")
	}
}
