package app

import (
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/symbols"
	"github.com/arif-rachim/ged/internal/ui"
	"github.com/arif-rachim/ged/internal/view"
)

const (
	tabAll = iota
	tabFiles
	tabClasses
	tabSymbols
	tabActions
)

var everywhereTabs = []string{"All", "Files", "Classes", "Symbols", "Actions"}

// maxShown is the number of rows Search Everywhere shows.
const maxShown = 100

type docSymCache struct {
	version int
	syms    []symbols.Symbol
	depth   []int
}

type symbolState struct {
	ix          *symbols.Index
	includeLibs bool
	recentFiles []string
	recentSyms  []symbols.Symbol
	done, total int
	finished    bool
	watchedDirs int
	docSyms     map[*Document]*docSymCache
}

type indexProgressMsg struct {
	done, total int
	finished    bool
}

type everywhereDebounceMsg struct{ seq int }

type wsSymbolsMsg struct {
	seq  int
	hits []symbols.Hit
}

type docSymbolsMsg struct {
	doc     *Document
	version int
	syms    []symbols.Symbol
	depth   []int
	open    bool // open the file structure popup when done
	err     error
}

// everywhereTarget is the Data of a Search Everywhere row.
type everywhereTarget struct {
	path      string
	line, col int
	sym       *symbols.Symbol
	command   string
	gotoLine  bool
}

func (m *Model) initSymbols() {
	cache := filepath.Join(m.root, ".ged", "index")
	if !m.services {
		cache = ""
	}
	m.sym = &symbolState{ix: symbols.NewIndex(m.root, m.cfg.IgnoreDirs, cache), docSyms: map[*Document]*docSymCache{}}
	if !m.services {
		m.sym.ix.Build(nil, nil)
		m.sym.finished = true
	}
}

func (m *Model) startProjectWatch() {}

func (m *Model) startIndexer() {
	ix := m.sym.ix
	w := m.files.watcher
	go ix.Build(func(done, total int) {
		m.send(indexProgressMsg{done: done, total: total, finished: done == total})
	}, func(dir string) {
		if w != nil && m.sym.watchedDirs < 4000 {
			m.sym.watchedDirs++
			_ = w.AddDir(dir)
		}
	})
}

func (m *Model) stopIndexer() {}

func (m *Model) indexFile(p string) {
	rel, err := filepath.Rel(m.root, p)
	if err != nil || strings.HasPrefix(rel, "..") {
		return
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		for _, ig := range m.cfg.IgnoreDirs {
			if part == ig {
				return
			}
		}
	}
	m.sym.ix.Update(p)
}

func (m *Model) indexStatus() string {
	s := m.sym
	if s.finished || s.total == 0 {
		return ""
	}
	return "indexing " + commas(s.done) + "/" + commas(s.total) + " files"
}

func commas(n int) string {
	s := itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func (m *Model) toggleLibraries() {
	m.sym.includeLibs = !m.sym.includeLibs
	if m.sym.includeLibs {
		m.setStatus("Including library code (node_modules, vendor, .venv)")
	} else {
		m.setStatus("Hiding library code")
	}
	if p := m.picker; p != nil {
		p.query(p.input.String(), p.tab)
	}
}

func (m *Model) handleSymbolMsg(msg tea.Msg) {
	switch msg := msg.(type) {
	case indexProgressMsg:
		m.sym.done, m.sym.total, m.sym.finished = msg.done, msg.total, msg.finished
	case everywhereDebounceMsg:
		if p := m.picker; p != nil && p.seq == msg.seq {
			m.runEverywhere(p, true)
		}
	case wsSymbolsMsg:
		if p := m.picker; p != nil && p.seq == msg.seq {
			m.mergeLSPHits(p, msg.hits)
		}
	case docSymbolsMsg:
		if msg.err == nil && len(msg.syms) > 0 {
			m.sym.docSyms[msg.doc] = &docSymCache{version: msg.version, syms: msg.syms, depth: msg.depth}
		}
		if msg.open {
			m.openStructure(msg.doc)
		}
	}
}

func (m *Model) onServerReady(*lsp.Client) {}

// noteRecentFile keeps the most recently used files first.
func (m *Model) noteRecentFile(p string) {
	s := m.sym
	out := []string{p}
	for _, x := range s.recentFiles {
		if x != p {
			out = append(out, x)
		}
	}
	if len(out) > 30 {
		out = out[:30]
	}
	s.recentFiles = out
}

func (m *Model) noteRecentSymbol(sym symbols.Symbol) {
	s := m.sym
	out := []symbols.Symbol{sym}
	for _, x := range s.recentSyms {
		if x.Name != sym.Name || x.Path != sym.Path || x.Line != sym.Line {
			out = append(out, x)
		}
	}
	if len(out) > 30 {
		out = out[:30]
	}
	s.recentSyms = out
}

// ---- the popup ----------------------------------------------------------------

func (m *Model) openEverywhere(tab int, prefix string) {
	p := &picker{title: "Search Everywhere", tabs: everywhereTabs, tab: tab}
	p.input.Prompt = "› "
	p.input.Set(prefix)
	p.query = func(q string, tab int) {
		p.seq++
		if q == "" || strings.TrimLeft(q, "#@:>/") == "" && len(q) <= 1 && q != ":" {
			m.runEverywhere(p, false)
			return
		}
		seq := p.seq
		m.cmd(tea.Tick(50*time.Millisecond, func(time.Time) tea.Msg { return everywhereDebounceMsg{seq: seq} }))
	}
	p.accept = func(it *ui.Item, _ bool) { m.acceptEverywhere(it) }
	p.onKey = func(key string) bool {
		// Enter right after typing must not take a result of the text before.
		if key == "enter" && p.listed != p.input.String() {
			m.runEverywhere(p, false)
		}
		return false
	}
	m.openPicker(p)
}

// scope parses the prefix: '#' symbols, '@' current file, ':' line, '>'
// actions, '/' files.
func scopeOf(q string, tab int) (string, int, bool) {
	if q == "" {
		return q, tab, false
	}
	switch q[0] {
	case '#':
		return q[1:], tabSymbols, false
	case '>':
		return q[1:], tabActions, false
	case '/':
		return q[1:], tabFiles, false
	case '@':
		return q[1:], tab, true
	}
	return q, tab, false
}

func (m *Model) boostSymbol(s *symbols.Symbol) int {
	b := 0
	if m.findDoc(s.Path) >= 0 {
		b += 300
	}
	for i, r := range m.sym.recentFiles {
		if r == s.Path {
			b += 200 - i*5
			break
		}
	}
	for _, r := range m.sym.recentSyms {
		if r.Name == s.Name && r.Path == s.Path {
			b += 250
			break
		}
	}
	if symbols.LangOf(s.Path) == m.doc().Lang.ID {
		b += 100
	}
	return b
}

func (m *Model) boostFile(p string) int {
	b := 0
	if m.findDoc(p) >= 0 {
		b += 300
	}
	for i, r := range m.sym.recentFiles {
		if r == p {
			b += 250 - i*5
			break
		}
	}
	return b
}

type scored struct {
	item  ui.Item
	score int
}

func (m *Model) symbolItem(h symbols.Hit) ui.Item {
	label := h.Name
	hits := h.Positions
	if h.Container != "" {
		prefix := h.Container + "."
		label = prefix + h.Name
		off := len([]rune(prefix))
		shifted := make([]int, len(hits))
		for i, x := range hits {
			shifted[i] = x + off
		}
		hits = shifted
	}
	sym := h.Symbol
	return ui.Item{Badge: h.Kind.Badge(), BadgeFG: kindColor(h.Kind), Label: label, Hits: hits, Detail: relPath(m.root, h.Path) + ":" + itoa(h.Line+1),
		Data: everywhereTarget{path: h.Path, line: h.Line, col: h.Col, sym: &sym}}
}

func (m *Model) fileItem(p string, score int, pos []int) scored {
	rel := filepath.ToSlash(relPath(m.root, p))
	return scored{ui.Item{Icon: view.FileIcon(rel), Label: rel, Hits: pos, Data: everywhereTarget{path: p}}, score}
}

// runEverywhere computes local results; with lspToo it also asks the
// running servers (workspace/symbol) and merges their answers later.
func (m *Model) runEverywhere(p *picker, lspToo bool) {
	raw := p.input.String()
	p.listed = raw
	q, tab, current := scopeOf(raw, p.tab)
	p.tab = tab
	var rows []scored
	if strings.HasPrefix(raw, ":") {
		p.list.SetItems([]ui.Item{{Badge: ":", Label: "Go to line " + strings.TrimPrefix(raw, ":"), Data: everywhereTarget{gotoLine: true}}})
		p.more = 0
		return
	}
	if current {
		rows = m.currentFileRows(q)
	} else if q == "" {
		rows = m.recentRows(tab)
	} else {
		if tab == tabAll || tab == tabFiles {
			for _, fh := range m.sym.ix.SearchFiles(q, m.sym.includeLibs, m.boostFile) {
				rows = append(rows, m.fileItem(fh.Path, fh.Score, fh.Positions))
			}
		}
		if tab == tabAll || tab == tabClasses || tab == tabSymbols {
			var kind func(symbols.Kind) bool
			if tab == tabClasses {
				kind = symbols.Kind.IsClassLike
			}
			for _, h := range m.sym.ix.Search(symbols.Query{Text: q, Kind: kind, IncludeLibs: m.sym.includeLibs, Boost: m.boostSymbol}) {
				rows = append(rows, scored{m.symbolItem(h), h.Score})
			}
		}
		if tab == tabAll || tab == tabActions {
			for _, c := range m.cmds.All() {
				mt := symbols.Match(q, c.Title)
				if mt.Tier == symbols.TierNone {
					mt = symbols.Match(q, c.Name)
					mt.Positions = nil
				}
				if mt.Tier == symbols.TierNone {
					continue
				}
				score := mt.Score
				if tab == tabAll {
					score -= 2000 // actions rank below code in "All"
				}
				rows = append(rows, scored{ui.Item{Badge: ">", Label: c.Title, Hits: mt.Positions, Right: m.keyHint(c.Name), Data: everywhereTarget{command: c.Name}}, score})
			}
		}
	}
	m.setEverywhereRows(p, rows)
	if lspToo && q != "" && !current && (tab == tabAll || tab == tabClasses || tab == tabSymbols) {
		m.queryWorkspaceSymbols(p, q, tab)
	}
}

func (m *Model) setEverywhereRows(p *picker, rows []scored) {
	sortScored(rows)
	seen := map[string]bool{}
	var items []ui.Item
	for _, r := range rows {
		if t, ok := r.item.Data.(everywhereTarget); ok && t.sym != nil {
			k := t.path + ":" + itoa(t.line) + ":" + t.sym.Name
			if seen[k] {
				continue
			}
			seen[k] = true
		}
		items = append(items, r.item)
	}
	p.more = 0
	if len(items) > maxShown {
		p.more = len(items) - maxShown
		items = items[:maxShown]
	}
	p.list.SetItems(items)
	p.status = ""
	if !m.sym.finished && m.sym.total > 0 {
		p.status = m.indexStatus()
	}
	p.lastRows = rows
}

func sortScored(rows []scored) {
	// Insertion into a stable sort by score.
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0 && rows[j].score > rows[j-1].score; j-- {
			rows[j], rows[j-1] = rows[j-1], rows[j]
		}
	}
}

func (m *Model) recentRows(tab int) []scored {
	var rows []scored
	if tab == tabAll || tab == tabFiles {
		for i, p := range m.sym.recentFiles {
			rows = append(rows, m.fileItem(p, 1000-i, nil))
		}
		for i, d := range m.docs {
			if !d.Untitled() {
				rows = append(rows, m.fileItem(d.Abs, 500-i, nil))
			}
		}
	}
	if tab == tabAll || tab == tabSymbols || tab == tabClasses {
		for i, s := range m.sym.recentSyms {
			if tab == tabClasses && !s.Kind.IsClassLike() {
				continue
			}
			rows = append(rows, scored{m.symbolItem(symbols.Hit{Symbol: s}), 900 - i})
		}
	}
	if tab == tabActions {
		for _, c := range m.cmds.All() {
			rows = append(rows, scored{ui.Item{Badge: ">", Label: c.Title, Right: m.keyHint(c.Name), Data: everywhereTarget{command: c.Name}}, 0})
		}
	}
	// Recent files may also be open: drop duplicates.
	seen := map[string]bool{}
	var out []scored
	for _, r := range rows {
		t := r.item.Data.(everywhereTarget)
		k := t.path + "|" + t.command
		if t.sym != nil {
			k += "|" + t.sym.Name + itoa(t.line)
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, r)
	}
	return out
}

// currentFileSymbols returns the symbols of the active document: the
// server's documentSymbol answer when cached for this version, otherwise the
// tag scanner.
func (m *Model) currentFileSymbols(d *Document) ([]symbols.Symbol, []int) {
	if c := m.sym.docSyms[d]; c != nil && c.version == d.Buf.Version() {
		return c.syms, c.depth
	}
	syms := symbols.Scan(d.Abs, d.Lang.ID, d.Buf.Text())
	depth := make([]int, len(syms))
	for i, s := range syms {
		if s.Container != "" {
			depth[i] = 1
		}
	}
	return syms, depth
}

func (m *Model) currentFileRows(q string) []scored {
	d := m.doc()
	syms, depth := m.currentFileSymbols(d)
	var rows []scored
	for i, s := range syms {
		mt := symbols.MatchQualified(q, s.Name, s.Container)
		if q != "" && mt.Tier == symbols.TierNone {
			continue
		}
		it := m.symbolItem(symbols.Hit{Symbol: s, Positions: mt.Positions})
		if q == "" {
			it.Label, it.Hits = s.Name, nil
			it.Indent = depth[i]
		}
		it.Detail = ":" + itoa(s.Line+1)
		score := mt.Score
		if q == "" {
			score = -i // keep file order
		}
		rows = append(rows, scored{it, score})
	}
	return rows
}

func (m *Model) queryWorkspaceSymbols(p *picker, q string, tab int) {
	if m.lsp.mgr == nil {
		return
	}
	seen := map[*lsp.Client]bool{}
	var cs []*lsp.Client
	for _, c := range m.lsp.mgr.Clients() {
		spec := m.lsp.specs[c.Name]
		if spec == nil || spec.Secondary || seen[c] || !c.Has("workspaceSymbolProvider") {
			continue
		}
		seen[c] = true
		cs = append(cs, c)
	}
	if len(cs) == 0 {
		return
	}
	seq := p.seq
	includeLibs := m.sym.includeLibs
	root := m.root
	classOnly := tab == tabClasses
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		var hits []symbols.Hit
		cache := map[string][]string{}
		for _, c := range cs {
			res, err := c.WorkspaceSymbols(ctx, q)
			if err != nil {
				continue
			}
			for i, s := range res {
				if i >= 300 {
					break
				}
				loc, _ := lsp.SymbolLocation(s)
				path := lsp.URIToPath(loc.URI)
				if !includeLibs && (symbols.IsLibrary(path) || !inside(root, path)) {
					continue
				}
				name, container := splitQualified(s.Name, s.ContainerName)
				k := symbols.FromLSP(s.Kind)
				if classOnly && !k.IsClassLike() {
					continue
				}
				mt := symbols.MatchQualified(q, name, container)
				if mt.Tier == symbols.TierNone {
					continue
				}
				col := 0
				if line := fileLine(path, loc.Range.Start.Line, cache); line != nil {
					col = lsp.FromLSPChar(line, loc.Range.Start.Character, c.Encoding)
				}
				hits = append(hits, symbols.Hit{Symbol: symbols.Symbol{Name: name, Kind: k, Container: container, Path: path, Line: loc.Range.Start.Line, Col: col}, Score: mt.Score + 50, Positions: mt.Positions})
			}
		}
		return wsSymbolsMsg{seq: seq, hits: hits}
	})
}

// fileLine reads one line of a file (no editor state; used off the UI
// goroutine).
func fileLine(path string, i int, cache map[string][]string) []rune {
	lines, ok := cache[path]
	if !ok {
		data, err := readFileLimited(path)
		if err != nil {
			cache[path] = nil
			return nil
		}
		lines = strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		cache[path] = lines
	}
	if i < 0 || i >= len(lines) {
		return nil
	}
	return []rune(lines[i])
}

func (m *Model) mergeLSPHits(p *picker, hits []symbols.Hit) {
	if len(hits) == 0 {
		return
	}
	rows := append([]scored(nil), p.lastRows...)
	for _, h := range hits {
		h.Score += m.boostSymbol(&h.Symbol)
		rows = append(rows, scored{m.symbolItem(h), h.Score})
	}
	sel := p.list.Sel
	m.setEverywhereRows(p, rows)
	if sel < len(p.list.Items) {
		p.list.Sel = sel
	}
}

func (m *Model) acceptEverywhere(it *ui.Item) {
	t, ok := it.Data.(everywhereTarget)
	if !ok {
		return
	}
	switch {
	case t.gotoLine:
		line, col, err := parseLineCol(strings.TrimPrefix(it.Label, "Go to line "))
		if err != nil {
			m.setError(err.Error())
			return
		}
		m.recordJump()
		d := m.doc()
		d.Buf.Checkpoint()
		d.Buf.SetCursor(posOf2(line-1, col-1), false)
		m.centerCursor(d)
	case t.command != "":
		m.runCommand(t.command)
	case t.sym != nil:
		m.noteRecentSymbol(*t.sym)
		m.noteRecentFile(t.path)
		m.jumpTo(resultTarget{abs: t.path, line: t.line, col: t.col, endCol: t.col + len([]rune(t.sym.Name))})
	default:
		m.noteRecentFile(t.path)
		m.openAt(t.path, 0, 0, true)
	}
}

// ---- file structure (Ctrl+F12) ----------------------------------------------

func (m *Model) fileStructure() {
	d := m.doc()
	c := m.primary(d)
	if c == nil || !c.Has("documentSymbolProvider") {
		m.openStructure(d)
		return
	}
	m.flushDoc(d)
	u, v, enc := uri(d), d.Buf.Version(), c.Encoding
	lines := make([][]rune, d.Buf.LineCount())
	for i := range lines {
		lines[i] = d.Buf.Line(i)
	}
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		ds, err := c.DocumentSymbols(ctx, u)
		var syms []symbols.Symbol
		var depth []int
		var walkSyms func(list []lsp.DocumentSymbol, container string, dep int)
		walkSyms = func(list []lsp.DocumentSymbol, container string, dep int) {
			for _, s := range list {
				r := s.SelectionRange
				if s.Location != nil { // flat SymbolInformation
					r = s.Location.Range
					container = s.ContainerName
				}
				col := 0
				if r.Start.Line < len(lines) {
					col = lsp.FromLSPChar(lines[r.Start.Line], r.Start.Character, enc)
				}
				syms = append(syms, symbols.Symbol{Name: s.Name, Kind: symbols.FromLSP(s.Kind), Container: container, Path: d.Abs, Line: r.Start.Line, Col: col})
				depth = append(depth, dep)
				walkSyms(s.Children, s.Name, dep+1)
			}
		}
		walkSyms(ds, "", 0)
		return docSymbolsMsg{doc: d, version: v, syms: syms, depth: depth, open: true, err: err}
	})
}

func (m *Model) openStructure(d *Document) {
	if d != m.doc() {
		return
	}
	p := &picker{title: "File structure: " + d.Name()}
	p.input.Prompt = "› "
	p.query = func(q string, _ int) {
		rows := m.currentFileRows(q)
		sortScored(rows)
		items := make([]ui.Item, 0, len(rows))
		for _, r := range rows {
			items = append(items, r.item)
		}
		p.list.SetItems(items)
	}
	p.accept = func(it *ui.Item, _ bool) { m.acceptEverywhere(it) }
	m.openPicker(p)
}

// fallbackDefinition jumps to a definition from the symbol index (used when
// no server answers).
func (m *Model) fallbackDefinition(word string) bool {
	if word == "" {
		return false
	}
	syms := m.sym.ix.Lookup(word)
	cur := m.doc()
	if len(syms) == 0 && !cur.Untitled() {
		for _, s := range symbols.Scan(cur.Abs, cur.Lang.ID, cur.Buf.Text()) {
			if s.Name == word {
				syms = append(syms, s)
			}
		}
	}
	if len(syms) == 0 {
		return false
	}
	// Prefer the same language.
	var same []symbols.Symbol
	for _, s := range syms {
		if symbols.LangOf(s.Path) == cur.Lang.ID {
			same = append(same, s)
		}
	}
	if len(same) > 0 {
		syms = same
	}
	var targets []resultTarget
	for _, s := range syms {
		targets = append(targets, resultTarget{abs: s.Path, line: s.Line, col: s.Col, endCol: s.Col + len([]rune(s.Name))})
	}
	if len(targets) == 1 {
		m.jumpTo(targets[0])
	} else {
		m.pickTargets("Definitions of "+word+" (index)", targets, map[string][]string{})
	}
	m.setStatus("Definition from the symbol index (no language server answer)")
	return true
}

func inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && !strings.HasPrefix(rel, "..")
}

// splitQualified turns server names like "pkg.Type.Method" into name
// "Method" and container "Type".
func splitQualified(name, container string) (string, string) {
	i := strings.LastIndex(name, ".")
	if i <= 0 || i == len(name)-1 {
		return name, container
	}
	n := name[i+1:]
	c := name[:i]
	if j := strings.LastIndexAny(c, "./"); j >= 0 {
		c = c[j+1:]
	}
	return n, c
}

// kindColor is the colour of a symbol kind's badge, after WebStorm's icons.
func kindColor(k symbols.Kind) int {
	switch k {
	case symbols.KClass, symbols.KEnum:
		return view.RGB(0x548AF7)
	case symbols.KInterface, symbols.KType:
		return view.RGB(0x6AAB73)
	case symbols.KFunction:
		return view.RGB(0xC77DBB)
	case symbols.KMethod:
		return view.RGB(0xE0855A)
	case symbols.KVariable, symbols.KKey:
		return view.RGB(0xF2C55C)
	case symbols.KConstant:
		return view.RGB(0xC77DBB)
	case symbols.KHeading:
		return view.RGB(0x70AEFF)
	}
	return 0
}
