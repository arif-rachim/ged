package app

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/search"
	"github.com/arif-rachim/ged/internal/ui"
)

const (
	liveSearchDelay = 150 * time.Millisecond
	liveSearchMax   = 1000
)

type liveSearchMsg struct {
	picker  *picker
	seq     int
	query   string
	results []search.Result
	err     error
}

// openLiveSearch is find in files: a popup that searches while typing.
// Enter opens the selected match, Alt+Enter lists them all in the panel.
func (m *Model) openLiveSearch() {
	ps := m.project
	p := &picker{title: "Find in " + m.searchScope()}
	p.input.Prompt = "› "
	p.input.Set(ps.query)
	p.input.SelectAll() // typing or pasting replaces it
	p.footer = func() string { return m.projectInfo() + "  Alt+Enter=list all" }
	p.query = func(q string, _ int) {
		ps.query = q
		p.seq++
		p.waiting, p.enterQueued = q != "", false
		if ps.cancel != nil {
			ps.cancel()
		}
		if q == "" {
			p.list.SetItems(nil)
			p.status = ""
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		ps.cancel = cancel
		seq, root := p.seq, m.root
		if ps.dir != "" {
			root = ps.dir
		}
		o := search.ProjectOptions{Options: ps.opts, Mask: ps.mask, IgnoreDirs: m.cfg.IgnoreDirs, MaxResults: liveSearchMax}
		p.status = "searching…"
		m.cmd(func() tea.Msg {
			select {
			case <-ctx.Done(): // more was typed
				return nil
			case <-time.After(liveSearchDelay):
			}
			res, err := search.Project(ctx, root, q, o)
			return liveSearchMsg{picker: p, seq: seq, query: q, results: res, err: err}
		})
	}
	p.accept = func(it *ui.Item, _ bool) {
		if t, ok := it.Data.(resultTarget); ok {
			m.jumpTo(t)
		}
	}
	p.onKey = func(key string) bool {
		switch key {
		case "enter":
			// The list still shows an older query: open the first match of
			// this one when it arrives.
			p.enterQueued = p.waiting
			return p.waiting
		case "alt+enter", "ctrl+enter":
			m.closePicker()
			if ps.query != "" {
				m.runProjectSearch(false)
			}
			return true
		}
		if !m.projectToggleKey(key, ps.query, func() { m.projectSearchPrompt(false) }) {
			return false
		}
		if m.picker == p {
			p.query(ps.query, 0)
		}
		return true
	}
	m.openPicker(p)
}

func (m *Model) onLiveSearch(msg liveSearchMsg) {
	p := msg.picker
	if m.picker != p || p.seq != msg.seq {
		return
	}
	p.waiting = false
	if msg.err != nil && !errors.Is(msg.err, search.ErrTooMany) {
		p.list.SetItems(nil)
		p.status = "bad search"
		m.setError(msg.err.Error())
		return
	}
	results := m.overlayOpenBuffers(msg.results, msg.query)
	items, files := m.resultItems(results)
	p.list.SetItems(items)
	p.status = plural(len(results), "match") + " in " + plural(files, "file")
	if errors.Is(msg.err, search.ErrTooMany) {
		p.status = "first " + p.status
	}
	if it := p.list.Selected(); p.enterQueued && it != nil {
		m.closePicker()
		p.accept(it, false)
	}
	p.enterQueued = false
}
