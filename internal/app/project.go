package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/diff"
	"github.com/arif-rachim/ged/internal/fileio"
	"github.com/arif-rachim/ged/internal/search"
	"github.com/arif-rachim/ged/internal/ui"
	"github.com/arif-rachim/ged/internal/walk"
)

type projectState struct {
	query  string
	repl   string
	opts   search.Options
	mask   string
	dir    string // folder to search ("" = the whole project)
	cancel context.CancelFunc
	seq    int
	// lastReplace makes the latest replace-in-files undoable.
	lastReplace *replaceRecord
}

type replaceRecord struct {
	disk    []search.FileChange // written to disk: Old is restored on undo
	buffers map[*Document]int   // buffer -> version right after the replace
}

type projectResultsMsg struct {
	seq     int
	query   string
	results []search.Result
	err     error
	replace bool
}

// resultTarget is the Data of a result row.
type resultTarget struct {
	abs       string
	line, col int // zero-based
	endCol    int
}

func (m *Model) initProject() { m.project = &projectState{} }

func (m *Model) projectInfo() string {
	p := m.project
	toggle := func(on bool, label string) string {
		if on {
			return "[" + label + "]"
		}
		return " " + label + " "
	}
	mask := p.mask
	if mask == "" {
		mask = "all files"
	}
	return toggle(p.opts.CaseSensitive, "Aa") + toggle(p.opts.WholeWord, "W") + toggle(p.opts.Regex, ".*") + " mask: " + mask + "  Alt+C/W/X/M"
}

// projectToggleKey handles the search option keys. cur is the text typed so
// far; reopen brings the search back after asking for a file mask.
func (m *Model) projectToggleKey(key, cur string, reopen func()) bool {
	p := m.project
	switch key {
	case "alt+c":
		p.opts.CaseSensitive = !p.opts.CaseSensitive
	case "alt+w":
		p.opts.WholeWord = !p.opts.WholeWord
	case "alt+x":
		p.opts.Regex = !p.opts.Regex
	case "alt+m":
		m.closePrompt()
		m.closePicker()
		in := ui.Input{Prompt: "File mask (e.g. *.ts,*.tsx; empty = all): "}
		in.Set(p.mask)
		m.openPrompt(&prompt{input: in, onSubmit: func(s string) {
			p.mask = strings.TrimSpace(s)
			p.query = cur
			m.closePrompt()
			reopen()
		}, onCancel: func() { p.query = cur; reopen() }})
	default:
		return false
	}
	return true
}

// openProjectSearch asks what to find in the whole project.
func (m *Model) openProjectSearch(replace bool) { m.openFolderSearch(m.root, replace) }

// openFolderSearch asks what to find in dir and the folders below it.
func (m *Model) openFolderSearch(dir string, replace bool) {
	m.project.dir = dir
	if dir == m.root {
		m.project.dir = ""
	}
	m.projectSearchPrompt(replace)
}

// searchScope names where the search looks: "files" or "src/".
func (m *Model) searchScope() string {
	if m.project.dir == "" {
		return "files"
	}
	return filepath.ToSlash(relPath(m.root, m.project.dir)) + "/"
}

func (m *Model) projectSearchPrompt(replace bool) {
	p := m.project
	d := m.doc()
	if d.Buf.HasSelection() {
		if sel := d.Buf.Selection(); sel.Start.Line == sel.End.Line {
			p.query = d.Buf.TextRange(sel)
		}
	}
	if !replace {
		m.openLiveSearch()
		return
	}
	in := ui.Input{Prompt: "Replace in " + m.searchScope() + ": "}
	in.Set(p.query)
	m.openPrompt(&prompt{
		input: in,
		info:  m.projectInfo,
		onKey: func(key string) bool {
			return m.projectToggleKey(key, p.query, func() { m.projectSearchPrompt(true) })
		},
		onChange: func(s string) { p.query = s },
		onSubmit: func(s string) {
			p.query = s
			m.closePrompt()
			if s == "" {
				return
			}
			m.openReplaceInFilesWith()
		},
	})
}

func (m *Model) openReplaceInFilesWith() {
	p := m.project
	in := ui.Input{Prompt: "Replace \"" + p.query + "\" in " + m.searchScope() + " with: "}
	in.Set(p.repl)
	m.openPrompt(&prompt{
		input:    in,
		info:     m.projectInfo,
		onChange: func(s string) { p.repl = s },
		onSubmit: func(s string) {
			p.repl = s
			m.closePrompt()
			m.runProjectSearch(true)
		},
	})
}

func (m *Model) runProjectSearch(replace bool) {
	p := m.project
	if p.cancel != nil {
		p.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.seq++
	seq, query, root := p.seq, p.query, m.root
	if p.dir != "" {
		root = p.dir
	}
	o := search.ProjectOptions{Options: p.opts, Mask: p.mask, IgnoreDirs: m.cfg.IgnoreDirs}
	m.setStatus("Searching for " + query + "…")
	m.cmd(func() tea.Msg {
		res, err := search.Project(ctx, root, query, o)
		return projectResultsMsg{seq: seq, query: query, results: res, err: err, replace: replace}
	})
}

func (m *Model) onProjectResults(msg projectResultsMsg) {
	p := m.project
	if msg.seq != p.seq {
		return
	}
	if msg.err != nil && !errors.Is(msg.err, search.ErrTooMany) {
		m.setError(msg.err.Error())
		return
	}
	// Open buffers may differ from disk: search them instead.
	results := m.overlayOpenBuffers(msg.results, msg.query)
	if msg.replace {
		m.previewReplace(results)
		return
	}
	items, files := m.resultItems(results)
	note := ""
	if errors.Is(msg.err, search.ErrTooMany) {
		note = " (stopped at limit)"
	}
	title := "Find in " + m.searchScope() + ": " + msg.query
	info := plural(len(results), "match") + " in " + plural(files, "file") + note
	if len(results) == 0 {
		items = []ui.Item{{Label: "No matches"}}
	}
	m.showResults(title, info, items)
	m.setStatus(info)
}

// resultItems lists results under a header per file, and counts the files.
func (m *Model) resultItems(results []search.Result) (items []ui.Item, files int) {
	last := ""
	count := map[string]int{}
	for _, r := range results {
		count[r.Path]++
	}
	for _, r := range results {
		if r.Path != last {
			files++
			items = append(items, ui.Item{Header: true, Label: relPath(m.root, r.Path), Detail: plural(count[r.Path], "match")})
			last = r.Path
		}
		items = append(items, resultItem(r))
	}
	return items, files
}

func resultItem(r search.Result) ui.Item {
	text := strings.TrimLeft(r.Text, " \t")
	trim := len([]rune(r.Text)) - len([]rune(text))
	var hits []int
	for i := r.Col - trim; i < r.EndCol-trim; i++ {
		if i >= 0 {
			hits = append(hits, i)
		}
	}
	prefix := itoa(r.Line+1) + ":" + itoa(r.Col+1) + "  "
	shifted := make([]int, len(hits))
	for i, h := range hits {
		shifted[i] = h + len([]rune(prefix))
	}
	return ui.Item{Label: prefix + text, Hits: shifted, Indent: 1, Data: resultTarget{abs: r.Path, line: r.Line, col: r.Col, endCol: r.EndCol}}
}

// overlayOpenBuffers replaces disk results for files open in dirty buffers
// with results computed from the buffer text.
func (m *Model) overlayOpenBuffers(results []search.Result, query string) []search.Result {
	dirty := map[string]*Document{}
	for _, d := range m.docs {
		if !d.Untitled() && d.Buf.Dirty() {
			dirty[d.Abs] = d
		}
	}
	if len(dirty) == 0 {
		return results
	}
	var out []search.Result
	for _, r := range results {
		if dirty[r.Path] == nil {
			out = append(out, r)
		}
	}
	for abs, d := range dirty {
		if !m.inProjectScope(abs) {
			continue
		}
		text := d.Buf.Text()
		ms, err := search.FindAll(text, query, m.project.opts)
		if err != nil {
			continue
		}
		li := search.NewLineIndex(text)
		for _, mt := range ms {
			l, c := li.Pos(mt.Start)
			el, ec := li.Pos(mt.End)
			if el != l {
				ec = d.Buf.LineLen(l)
			}
			out = append(out, search.Result{Path: abs, Line: l, Col: c, EndCol: ec, Text: li.Line(l)})
		}
	}
	sortResults(out)
	return out
}

func (m *Model) inProjectScope(abs string) bool {
	root := m.root
	if m.project.dir != "" {
		root = m.project.dir
	}
	rel, err := filepath.Rel(root, abs)
	return err == nil && !strings.HasPrefix(rel, "..") && searchMaskOK(m.project.mask, abs)
}

func (m *Model) showResults(title, info string, items []ui.Item) {
	p := &panel{title: title, info: info, focused: true}
	p.list.SetItems(items)
	p.accept = func(it *ui.Item) {
		if t, ok := it.Data.(resultTarget); ok {
			m.jumpTo(t)
		}
	}
	m.panel = p
}

// jumpTo opens a result and selects the match.
func (m *Model) jumpTo(t resultTarget) {
	d := m.openAt(t.abs, 0, 0, true)
	if d == nil {
		return
	}
	b := d.Buf
	b.Checkpoint()
	b.SetCursor(buffer.Pos{Line: t.line, Col: t.col}, false)
	if t.endCol > t.col {
		b.Cursor = b.Clamp(buffer.Pos{Line: t.line, Col: t.endCol})
	}
	d.WantCol = -1
	m.centerCursor(d)
}

// ---- replace in files -------------------------------------------------------

func (m *Model) readCurrent(abs string) (string, error) {
	if i := m.findDoc(abs); i >= 0 {
		return m.docs[i].Buf.DiskText(), nil
	}
	b, err := os.ReadFile(abs)
	return string(b), err
}

func (m *Model) previewReplace(results []search.Result) {
	p := m.project
	var paths []string
	for _, r := range results {
		paths = append(paths, r.Path)
	}
	plan, err := search.PlanReplace(paths, p.query, p.repl, p.opts, m.readCurrent)
	if err != nil {
		m.setError(err.Error())
		return
	}
	if len(plan) == 0 {
		m.setStatus("No matches for " + p.query)
		return
	}
	var items []ui.Item
	total := 0
	for _, fc := range plan {
		total += fc.Count
		items = append(items, ui.Item{Header: true, Label: relPath(m.root, fc.Path), Detail: plural(fc.Count, "replacement")})
		for _, l := range diff.Hunks(diff.Lines(fc.Old, fc.New), 0) {
			switch l.Op {
			case diff.Delete:
				items = append(items, ui.Item{Badge: "-", Label: itoa(l.A) + ": " + l.Text, Indent: 1, Data: resultTarget{abs: fc.Path, line: l.A - 1}})
			case diff.Insert:
				items = append(items, ui.Item{Badge: "+", Label: itoa(l.B) + ": " + l.Text, Indent: 1, Data: resultTarget{abs: fc.Path, line: l.B - 1}})
			}
		}
	}
	pn := &panel{
		title:   "Replace preview: " + p.query + " → " + p.repl,
		info:    plural(total, "replacement") + " in " + plural(len(plan), "file") + "   Ctrl+Enter / Alt+Enter: apply   Esc: cancel",
		focused: true,
	}
	pn.list.SetItems(items)
	pn.accept = func(it *ui.Item) {
		if t, ok := it.Data.(resultTarget); ok {
			m.openAt(t.abs, t.line+1, 1, true)
		}
	}
	pn.apply = func() {
		m.panel = nil
		m.applyReplace(plan)
	}
	pn.onKey = func(key string) bool {
		if key == "ctrl+enter" || key == "alt+enter" {
			pn.apply()
			return true
		}
		return false
	}
	m.panel = pn
}

// applyReplace writes the planned changes: open dirty buffers get the edit
// in the buffer (one undo step), everything else is written to disk.
func (m *Model) applyReplace(plan []search.FileChange) {
	rec := &replaceRecord{buffers: map[*Document]int{}}
	n := 0
	for _, fc := range plan {
		if i := m.findDoc(fc.Path); i >= 0 {
			d := m.docs[i]
			if d.Buf.DiskText() != fc.Old {
				continue // changed since the preview
			}
			if d.Buf.Dirty() || d.ReadOnly {
				if d.ReadOnly {
					continue
				}
				m.replaceBuffer(d, fc.New)
				rec.buffers[d] = d.Buf.Version()
				n++
				continue
			}
		}
		if err := fileio.Write(fc.Path, []byte(fc.New)); err != nil {
			m.setError(err.Error())
			continue
		}
		rec.disk = append(rec.disk, fc)
		if i := m.findDoc(fc.Path); i >= 0 {
			// Clean open buffer: reload it so the change is one undo step.
			d := m.docs[i]
			d.Buf.Reload(fc.New)
			d.Disk = fileio.Take(fc.Path)
		}
		m.indexFile(fc.Path)
		n++
	}
	m.externalChanges(diskPaths(rec.disk))
	m.project.lastReplace = rec
	m.setStatus("Replaced in " + plural(n, "file") + ". Undo with " + m.keyHint("undo-replace-in-files"))
}

func diskPaths(fcs []search.FileChange) []string {
	var out []string
	for _, f := range fcs {
		out = append(out, f.Path)
	}
	return out
}

func (m *Model) replaceBuffer(d *Document, text string) {
	b := d.Buf
	cur := b.Cursor
	b.Checkpoint()
	b.BeginGroup("")
	b.Replace(buffer.Range{Start: buffer.Pos{}, End: b.End()}, strings.ReplaceAll(text, "\r\n", "\n"))
	b.Checkpoint()
	b.SetCursor(cur, false)
}

func (m *Model) undoReplaceInFiles() {
	rec := m.project.lastReplace
	if rec == nil {
		m.setStatus("No replace in files to undo")
		return
	}
	n, skipped := 0, 0
	for _, fc := range rec.disk {
		cur, err := os.ReadFile(fc.Path)
		if err != nil || string(cur) != fc.New {
			skipped++ // changed since: don't clobber
			continue
		}
		if err := fileio.Write(fc.Path, []byte(fc.Old)); err != nil {
			skipped++
			continue
		}
		if i := m.findDoc(fc.Path); i >= 0 && !m.docs[i].Buf.Dirty() {
			m.docs[i].Buf.Reload(fc.Old)
			m.docs[i].Disk = fileio.Take(fc.Path)
		}
		m.indexFile(fc.Path)
		n++
	}
	for d, v := range rec.buffers {
		if d.Buf.Version() == v && d.Buf.Undo() {
			n++
		} else {
			skipped++
		}
	}
	m.externalChanges(diskPaths(rec.disk))
	m.project.lastReplace = nil
	msg := "Undid replace in " + plural(n, "file")
	if skipped > 0 {
		msg += " (" + itoa(skipped) + " changed since, left alone)"
	}
	m.setStatus(msg)
}

func sortResults(r []search.Result) {
	sort.SliceStable(r, func(i, j int) bool {
		if r[i].Path != r[j].Path {
			return r[i].Path < r[j].Path
		}
		if r[i].Line != r[j].Line {
			return r[i].Line < r[j].Line
		}
		return r[i].Col < r[j].Col
	})
}

func searchMaskOK(mask, path string) bool { return walk.MatchMask(mask, path) }
