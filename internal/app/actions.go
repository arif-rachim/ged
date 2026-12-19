package app

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/fileio"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/search"
)

// Alt+Enter: fixes and refactorings from the language servers.

type serverAction struct {
	c *lsp.Client
	a lsp.CodeAction
}

type lspActionsMsg struct {
	doc     *Document
	version int
	cursor  buffer.Pos
	list    []serverAction
	own     []ownFix
	hint    int // the hint it is for; 0: the menu
	err     error
}

// lspEditMsg is an edit to apply: from an action, or sent by a server that
// is running a command (then reply tells it the outcome).
type lspEditMsg struct {
	c        *lsp.Client
	title    string
	edit     *lsp.WorkspaceEdit
	err      error
	versions map[*Document]int
	reply    chan bool
}

// showActions asks every server of the file what can be done at the cursor
// or with the selection.
func (m *Model) showActions() {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	m.requestActions(0)
}

type sourceActionMsg struct {
	doc     *Document
	version int
	what    string
	action  *serverAction
	err     error
}

// optimizeImports sorts the imports and drops the unused ones, by the
// servers' "organize imports" action (PyCharm's and WebStorm's Ctrl+Alt+O).
// Ruff is asked before the Python server when both run.
func (m *Model) optimizeImports() { m.sourceAction("source.organizeImports", "Optimize imports") }

func (m *Model) sourceAction(kind, what string) {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	var cs []*lsp.Client
	for _, c := range m.clients(d) {
		if c.Has("codeActionProvider") {
			cs = append(cs, c)
		}
	}
	if len(cs) == 0 {
		if m.needPrimary(d, "actions") != nil {
			m.setStatus("The " + d.Lang.Name + " language server cannot " + strings.ToLower(what))
		}
		return
	}
	if len(cs) > 1 && cs[1].Name == "ruff" {
		cs[0], cs[1] = cs[1], cs[0]
	}
	m.flushDoc(d)
	b := d.Buf
	last := b.LineCount() - 1
	ends := make([]lsp.Position, len(cs))
	for i, c := range cs {
		ends[i] = lsp.Position{Line: last, Character: lsp.ToLSPChar(b.Line(last), len(b.Line(last)), c.Encoding)}
	}
	u, version := uri(d), b.Version()
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		msg := sourceActionMsg{doc: d, version: version, what: what}
		for i, c := range cs {
			as, err := c.SourceActions(ctx, u, lsp.Range{End: ends[i]}, kind)
			if err != nil {
				msg.err = err
				continue
			}
			if len(as) > 0 {
				msg.action = &serverAction{c, as[0]}
				return msg
			}
		}
		return msg
	})
}

func (m *Model) onSourceAction(msg sourceActionMsg) {
	switch {
	case msg.doc != m.doc() || msg.version != msg.doc.Buf.Version():
		return
	case msg.action != nil:
		m.runAction(*msg.action)
	case msg.err != nil:
		m.setError(msg.what + ": " + msg.err.Error())
	default:
		m.setStatus(msg.what + ": nothing to change")
	}
}

// requestActions gathers what can be done: for the menu, or only to show
// the best repair behind the line (hint is then not 0).
func (m *Model) requestActions(hint int) {
	d := m.doc()
	problems := m.cursorProblems(d)
	own, names := m.ownFixes(d, problems), m.nameRequest(d, problems)
	var cs []*lsp.Client
	for _, c := range m.clients(d) {
		if c.Has("codeActionProvider") {
			cs = append(cs, c)
		}
	}
	if len(cs) == 0 && len(own) == 0 && names == nil {
		if hint != 0 {
			return
		}
		if m.needPrimary(d, "actions") != nil {
			m.setStatus("The " + d.Lang.Name + " language server offers no actions")
		}
		return
	}
	m.flushDoc(d)
	b := d.Buf
	sel := buffer.Range{Start: b.Cursor, End: b.Cursor}
	if b.HasSelection() {
		sel = b.Selection()
	}
	type request struct {
		c     *lsp.Client
		r     lsp.Range
		diags []json.RawMessage
	}
	var reqs []request
	for _, c := range cs {
		toLSP := func(p buffer.Pos) lsp.Position {
			return lsp.Position{Line: p.Line, Character: lsp.ToLSPChar(b.Line(p.Line), p.Col, c.Encoding)}
		}
		q := request{c: c, r: lsp.Range{Start: toLSP(sel.Start), End: toLSP(sel.End)}}
		// Problems under the cursor, or else the first one on its line: the
		// cursor need not be exactly on the underlined word.
		var onLine *diagLine
		for i, dg := range m.lsp.diags[d.Abs][c.Name] {
			if !dg.rng.End.Before(q.r.Start) && !q.r.End.Before(dg.rng.Start) {
				q.diags = append(q.diags, dg.raw)
			} else if onLine == nil && dg.line == sel.Start.Line {
				onLine = &m.lsp.diags[d.Abs][c.Name][i]
			}
		}
		if len(q.diags) == 0 && onLine != nil && !b.HasSelection() {
			q.r, q.diags = onLine.rng, []json.RawMessage{onLine.raw}
		}
		reqs = append(reqs, q)
	}
	u, version, cursor := uri(d), b.Version(), b.Cursor
	if len(reqs) == 0 && (names == nil || names.c == nil) {
		// Nobody to wait for: an Enter right after must reach the menu.
		m.onActions(lspActionsMsg{doc: d, version: version, cursor: cursor, own: own, hint: hint})
		return
	}
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		msg := lspActionsMsg{doc: d, version: version, cursor: cursor, own: own, hint: hint}
		if names != nil {
			msg.own = mergeFixes(names.find(m, u), own)
		}
		for _, q := range reqs {
			as, err := q.c.CodeActions(ctx, u, q.r, q.diags)
			if err != nil {
				msg.err = err
			}
			for _, a := range as {
				if opensBrowser(a) {
					continue
				}
				msg.list = append(msg.list, serverAction{q.c, a})
			}
		}
		return msg
	})
}

// opensBrowser reports gopls actions that show a web page, which ged cannot.
func opensBrowser(a lsp.CodeAction) bool {
	switch a.Kind {
	case "source.doc", "source.assembly", "source.freesymbols", "source.splitPackage", "source.toggleCompilerOptDetails", "gopls.doc.features":
		return true
	}
	return false
}

// actionGroup orders actions: fixes, then refactorings, then the rest.
func actionGroup(a lsp.CodeAction) int {
	if a.Kind == "" && repairRank(a.Title) < 2 {
		return 0 // the CSS server names no kind
	}
	switch {
	case a.IsPreferred || strings.HasPrefix(a.Kind, "quickfix"):
		return 0
	case strings.HasPrefix(a.Kind, "refactor"):
		return 1
	}
	return 2
}

// mergeFixes puts the fixes of a first, without saying anything twice, and
// keeps the ones that only silence a problem last.
func mergeFixes(a, b []ownFix) []ownFix {
	var out, last []ownFix
	seen := map[string]bool{}
	// What the message itself suggests comes before guesses.
	for _, f := range b {
		if strings.HasPrefix(f.Title, "Change to '") {
			seen[f.Title] = true
			out = append(out, f)
		}
	}
	for _, f := range append(a, b...) {
		if seen[f.Title] {
			continue
		}
		seen[f.Title] = true
		if f.Last {
			last = append(last, f)
		} else {
			out = append(out, f)
		}
	}
	return append(out, last...)
}

func (m *Model) onActions(msg lspActionsMsg) {
	d := m.doc()
	if msg.doc != d || msg.version != d.Buf.Version() {
		return // the user moved on
	}
	sort.SliceStable(msg.list, func(i, j int) bool {
		a, b := msg.list[i].a, msg.list[j].a
		if ga, gb := actionGroup(a), actionGroup(b); ga != gb {
			return ga < gb
		}
		return a.IsPreferred && !b.IsPreferred
	})
	type entry struct {
		rank int
		item menuItem
	}
	groups := make([][]entry, 4) // repairs, refactorings, others, silence
	seen := map[string]bool{}
	add := func(g int, title string, run func()) {
		title = strings.Join(strings.Fields(title), " ")
		if k := strings.ToLower(title); !seen[k] {
			seen[k] = true
			groups[g] = append(groups[g], entry{repairRank(title), menuItem{label: shorten(title, 70), run: run}})
		}
	}
	imports := false
	for _, x := range msg.list {
		imports = imports || actionGroup(x.a) == 0 && repairRank(x.a.Title) == 0
	}
	for _, f := range msg.own {
		g := 0
		if f.Last {
			g = 3
		}
		if f.imp != nil && imports {
			continue // the server's own are the same
		}
		add(g, f.Title, func() { m.runFix(d, f) })
	}
	for _, x := range msg.list {
		g := actionGroup(x.a)
		if silences(x.a) {
			g = 3
		}
		add(g, x.a.Title, func() { m.runAction(x) })
	}
	sort.SliceStable(groups[0], func(i, j int) bool { return groups[0][i].rank < groups[0][j].rank })
	menu := make([][]menuItem, len(groups))
	for g, es := range groups {
		for _, e := range es {
			menu[g] = append(menu[g], e.item)
		}
	}
	if msg.hint != 0 {
		if msg.hint == m.hint.seq {
			m.hint.title = ""
			if len(menu[0]) > 0 {
				m.hint.title = menu[0][0].label
			}
		}
		return
	}
	if msg.cursor != d.Buf.Cursor || m.prompt != nil || m.picker != nil || m.menu.open {
		return // the user moved on
	}
	if len(msg.list) == 0 && len(msg.own) == 0 {
		if msg.err != nil {
			m.setError("actions: " + msg.err.Error())
		} else {
			m.setStatus("No actions here")
		}
		return
	}
	x, y := m.cursorCell()
	m.openContextMenu(x, y, menu...)
}

// repairRank orders repairs: a missing import, then a misspelt name, then
// the rest, and writing something new last.
func repairRank(title string) int {
	t := strings.ToLower(title)
	switch {
	case strings.HasPrefix(t, "import "), strings.HasPrefix(t, "add import"), strings.HasPrefix(t, "update import"),
		strings.HasPrefix(t, "from ") && strings.Contains(t, " import "): // Python
		return 0
	case strings.HasPrefix(t, "change to "), strings.HasPrefix(t, "rename to "):
		return 1
	case strings.HasPrefix(t, "create "):
		return 3
	}
	return 2
}

// cursorCell is where the text cursor is on screen.
func (m *Model) cursorCell() (int, int) {
	_, x, y := m.render()
	if x < 0 {
		return m.treeWidth() + 4, m.menuHeight() + 2
	}
	return x, y
}

func (m *Model) bufferVersions() map[*Document]int {
	out := map[*Document]int{}
	for _, d := range m.docs {
		out[d] = d.Buf.Version()
	}
	return out
}

func (m *Model) runAction(x serverAction) {
	m.flushAll()
	versions := m.bufferVersions()
	m.setStatus(x.a.Title + "…")
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		a, err := x.c.ResolveCodeAction(ctx, x.a)
		msg := lspEditMsg{c: x.c, title: x.a.Title, edit: a.Edit, err: err, versions: versions}
		if err != nil || a.Command == nil {
			return msg
		}
		if e := a.Command.ClientEdit(); e != nil {
			msg.edit = e
			return msg
		}
		if a.Edit == nil {
			msg.err = x.c.ExecuteCommand(ctx, *a.Command)
			return msg
		}
		// The edit comes first, then the command.
		reply := make(chan bool, 1)
		first := msg
		first.reply = reply
		m.send(first)
		select {
		case <-reply:
		case <-ctx.Done():
		}
		return lspEditMsg{c: x.c, title: x.a.Title, err: x.c.ExecuteCommand(ctx, *a.Command)}
	})
}

func (m *Model) onEdit(msg lspEditMsg) {
	ok := false
	switch {
	case msg.err != nil:
		m.setError(msg.title + ": " + msg.err.Error())
	case msg.edit == nil:
		ok = true
		if m.status == msg.title+"…" {
			m.setStatus("")
		}
	default:
		_, _, ok = m.applyWorkspaceEdit(msg.title, *msg.edit, msg.c.Encoding, msg.versions)
		if ok {
			b := m.doc().Buf
			b.Anchor = b.Cursor // the selection was for the old text
			m.setStatus(msg.title)
		}
	}
	if msg.reply != nil {
		msg.reply <- ok
	}
}

// serverEdit hands an edit a server asks for to the editor and waits for
// the outcome. It runs on the connection's own goroutine.
func (m *Model) serverEdit(c *lsp.Client, title string, we lsp.WorkspaceEdit) bool {
	if title == "" {
		title = "Edit from " + c.Name
	}
	reply := make(chan bool, 1)
	m.send(lspEditMsg{c: c, title: title, edit: &we, reply: reply})
	select {
	case ok := <-reply:
		return ok
	case <-time.After(lspTimeout):
		return false
	}
}

// applyWorkspaceEdit changes open buffers (one undo step each) and writes
// files that are not open. It checks everything first, so an edit is applied
// completely or not at all. versions are the buffers the edit was made for;
// nil accepts them as they are.
func (m *Model) applyWorkspaceEdit(what string, we lsp.WorkspaceEdit, enc lsp.Encoding, versions map[*Document]int) (total, nfiles int, ok bool) {
	files, err := we.Files()
	if err != nil {
		m.setError(what + ": " + err.Error())
		return 0, 0, false
	}
	type planned struct {
		doc   *Document // open buffer, or nil
		edits []lsp.RuneEdit
		fc    search.FileChange // files that are not open
	}
	var plan []planned
	for _, f := range files {
		if len(f.Edits) == 0 {
			continue
		}
		abs := lsp.URIToPath(f.URI)
		if i := m.findDoc(abs); i >= 0 {
			d := m.docs[i]
			stale := f.Version != nil && len(m.lsp.pending[d]) > 0
			if v, known := versions[d]; versions != nil {
				stale = !known || v != d.Buf.Version()
			}
			if stale {
				m.setError(what + " cancelled: " + d.Name() + " changed meanwhile. Try again.")
				return 0, 0, false
			}
			if d.ReadOnly {
				m.setError(what + " cancelled: " + d.Name() + " is read-only")
				return 0, 0, false
			}
			re, err := lsp.ToRuneEdits(f.Edits, enc, d.Buf.Line)
			if err != nil {
				m.setError(what + ": " + d.Name() + ": " + err.Error())
				return 0, 0, false
			}
			plan = append(plan, planned{doc: d, edits: re})
			total += len(re)
			continue
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			m.setError(what + ": " + err.Error())
			return 0, 0, false
		}
		if fileio.IsReadOnly(abs) {
			m.setError(what + " cancelled: " + relPath(m.root, abs) + " is read-only")
			return 0, 0, false
		}
		nt, err := lsp.ApplyEdits(string(data), f.Edits, enc)
		if err != nil {
			m.setError(what + ": " + relPath(m.root, abs) + ": " + err.Error())
			return 0, 0, false
		}
		plan = append(plan, planned{fc: search.FileChange{Path: abs, Old: string(data), New: nt, Count: len(f.Edits)}})
		total += len(f.Edits)
	}

	rec := &replaceRecord{buffers: map[*Document]int{}}
	var failed []string
	for _, p := range plan {
		if p.doc != nil {
			applyRuneEdits(p.doc.Buf, p.edits)
			p.doc.WantCol = -1
			rec.buffers[p.doc] = p.doc.Buf.Version()
			continue
		}
		if err := fileio.Write(p.fc.Path, []byte(p.fc.New)); err != nil {
			failed = append(failed, relPath(m.root, p.fc.Path)+": "+err.Error())
			continue
		}
		rec.disk = append(rec.disk, p.fc)
		m.indexFile(p.fc.Path)
	}
	m.externalChanges(diskPaths(rec.disk))
	m.project.lastReplace = rec
	if len(failed) > 0 {
		m.setError(what + " partly failed (" + strings.Join(failed, "; ") + "). Undo with " + m.keyHint("undo-replace-in-files"))
		return total, len(plan), false
	}
	return total, len(plan), true
}
