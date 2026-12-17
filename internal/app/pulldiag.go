package app

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/lsp"
)

// Some servers (tsgo) only report problems when asked. ged asks for the
// active file after it or any other file changed.

const pullDelay = 250 * time.Millisecond

type pullKey struct {
	doc *Document
	c   *lsp.Client
	gen int // m.lsp.gen: counts changes sent to servers
}

type (
	pullTickMsg struct{ seq int }
	pullMsg     struct {
		c       *lsp.Client
		path    string
		version int
		doc     *Document
		diags   []lsp.Diagnostic
		full    bool // false: nothing changed since the last answer
		err     error
	}
)

// updatePull runs after every message and is cheap when nothing changed.
func (m *Model) updatePull() {
	d := m.doc()
	c := m.primary(d)
	if c == nil || !c.Has("diagnosticProvider") {
		return
	}
	key := pullKey{d, c, m.lsp.gen}
	if key == m.lsp.pulled {
		return
	}
	m.lsp.pulled = key
	m.lsp.pullSeq++
	seq := m.lsp.pullSeq
	m.cmd(tea.Tick(pullDelay, func(time.Time) tea.Msg { return pullTickMsg{seq} }))
}

func (m *Model) onPullTick(msg pullTickMsg) {
	d := m.doc()
	c := m.primary(d)
	if msg.seq != m.lsp.pullSeq || c == nil || !c.Has("diagnosticProvider") {
		return
	}
	m.flushDoc(d)
	u, version, path := uri(d), d.Buf.Version(), d.Abs
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		ds, full, err := c.Diagnostics(ctx, u)
		return pullMsg{c: c, path: path, version: version, doc: d, diags: ds, full: full, err: err}
	})
}

func (m *Model) onPull(msg pullMsg) {
	// An answer for an older text would mark the wrong lines; a newer
	// request is on its way then.
	if msg.err == nil && msg.full && msg.doc.Buf.Version() == msg.version {
		m.setDiags(msg.path, msg.c.Name, msg.diags)
	}
}
