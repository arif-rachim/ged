package app

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/search"
	"github.com/arif-rachim/ged/internal/ui"
)

// Lists for the whole project: problems and TODO comments.

const (
	maxPullFiles = 2000
	pullAllTime  = 60 * time.Second
)

type projectDiagsMsg struct {
	c     *lsp.Client
	found map[string][]lsp.Diagnostic
	cut   bool
	err   error
}

// showProjectProblems lists what the language servers know. Servers that
// only answer when asked are asked about every file.
func (m *Model) showProjectProblems() {
	d := m.doc()
	c := m.primary(d)
	if c == nil || !c.Has("diagnosticProvider") {
		if c == nil && len(m.lsp.diags) == 0 {
			m.needPrimary(d, "problems")
			return
		}
		m.listProblems(false)
		return
	}
	m.flushAll()
	var files []string
	for _, f := range m.sym.ix.Files() {
		if l := lang.Detect(f, ""); l.Server == d.Lang.Server && l.Server != "" && within(c.Root, f) && isCode(l) {
			files = append(files, f)
		}
	}
	cut := len(files) > maxPullFiles
	if cut {
		files = files[:maxPullFiles]
	}
	m.setStatus("Checking " + plural(len(files), "file") + "…")
	m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), pullAllTime)
		defer cancel()
		msg := projectDiagsMsg{c: c, found: map[string][]lsp.Diagnostic{}, cut: cut}
		var mu sync.Mutex
		var wg sync.WaitGroup
		next := make(chan string)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for f := range next {
					ds, full, err := c.Diagnostics(ctx, lsp.PathToURI(f))
					mu.Lock()
					if err != nil {
						msg.err = err
					} else if full {
						msg.found[f] = ds
					}
					mu.Unlock()
				}
			}()
		}
		for _, f := range files {
			next <- f
		}
		close(next)
		wg.Wait()
		return msg
	})
}

func (m *Model) onProjectDiags(msg projectDiagsMsg) {
	for f, ds := range msg.found {
		m.setDiags(f, msg.c.Name, ds)
	}
	if msg.err != nil && len(msg.found) == 0 {
		m.setError("problems: " + msg.err.Error())
		return
	}
	m.listProblems(msg.cut || msg.err != nil)
}

func (m *Model) listProblems(partly bool) {
	var paths []string
	for p := range m.lsp.diags {
		if within(m.root, p) {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	var items []ui.Item
	total, files := 0, 0
	for _, p := range paths {
		var rows []ui.Item
		var ds []diagLine
		for _, list := range m.lsp.diags[p] {
			ds = append(ds, list...)
		}
		sort.SliceStable(ds, func(i, j int) bool { return ds[i].line < ds[j].line })
		for _, dg := range ds {
			if dg.severity > lsp.SevWarning {
				continue // hints would bury the rest
			}
			badge := map[int]string{1: "E", 2: "W"}[dg.severity]
			rows = append(rows, ui.Item{Badge: badge, BadgeFG: m.severityColor(dg.severity), Indent: 1, Label: itoa(dg.line+1) + ": " + strings.ReplaceAll(dg.message, "\n", " "),
				Detail: dg.source, Data: resultTarget{abs: p, line: dg.line}})
		}
		if len(rows) > 0 {
			files++
			total += len(rows)
			items = append(items, ui.Item{Header: true, Label: relPath(m.root, p), Detail: plural(len(rows), "problem")})
			items = append(items, rows...)
		}
	}
	if total == 0 && !partly {
		m.setStatus("No problems found")
		return
	}
	info := plural(total, "problem") + " in " + plural(files, "file")
	if partly {
		info += " (not every file was checked)"
	}
	m.showResults("Problems in project", info, items)
	m.setStatus(info)
}

type todosMsg struct {
	list []search.Result
	err  error
}

func (m *Model) showTodos() {
	root := m.root
	o := search.ProjectOptions{Options: search.Options{CaseSensitive: true, Regex: true}, IgnoreDirs: m.cfg.IgnoreDirs}
	m.setStatus("Looking for TODO and FIXME…")
	m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := search.Project(ctx, root, `\b(TODO|FIXME)\b.*`, o)
		if errors.Is(err, search.ErrTooMany) {
			err = nil
		}
		return todosMsg{res, err}
	})
}

func (m *Model) onTodos(msg todosMsg) {
	if msg.err != nil {
		m.setError(msg.err.Error())
		return
	}
	if len(msg.list) == 0 {
		m.setStatus("No TODO or FIXME found")
		return
	}
	items, files := m.resultItems(msg.list)
	info := plural(len(msg.list), "note") + " in " + plural(files, "file")
	m.showResults("TODO", info, items)
	m.setStatus(info)
}

// severityColor is the colour of a problem's badge.
func (m *Model) severityColor(sev int) int {
	switch sev {
	case lsp.SevError:
		return m.theme.Error.FG
	case lsp.SevWarning:
		return m.theme.Warning.FG
	}
	return m.theme.Info.FG
}
