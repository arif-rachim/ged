package app

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lsp"
)

// How often functions and classes are used, behind their first line. The
// language server counts; only what is on the screen is asked for, when
// typing and scrolling pause.

const (
	useCountDelay = 700 * time.Millisecond
	useCountBatch = 40 // names asked for at once
	// A server that is asked for references while it still looks for the
	// files of the project can miss some for good: basedpyright then no
	// longer updates imports when a file is renamed.
	useCountWarmup = 3 * time.Second
)

// useCount is the number of uses of the name at a column.
type useCount struct{ col, n int }

type useCounts struct {
	key    useKey
	seq    int
	syms   []useSymbol // of this version, nil when not known
	asked  map[int]bool
	counts [][]useCount // by line, moved along with edits
}

type useKey struct {
	c            *lsp.Client
	version, gen int
	on           bool
	top, h       int
}

// useSymbol is a name worth counting.
type useSymbol struct {
	name string
	pos  lsp.Position
}

type (
	useTickMsg struct {
		d   *Document
		seq int
	}
	useCountMsg struct {
		d       *Document
		seq     int
		version int
		syms    []useSymbol
		asked   []useSymbol
		counts  []int // -1: failed
		enc     lsp.Encoding
		err     error
	}
)

func (m *Model) updateUseCounts(d *Document) {
	u := &d.uses
	c := m.primary(d)
	key := useKey{c: c, version: d.Buf.Version(), gen: m.lsp.gen, on: m.cfg.UsageCounts, top: d.View.Top, h: m.editorHeight()}
	if key == u.key {
		return
	}
	wait := time.Duration(0)
	if c != nil {
		wait = useCountWarmup - time.Since(c.Ready)
	}
	if m.syncCmds && wait > 0 {
		return // a later update asks
	}
	if old := u.key; old.version != key.version || old.gen != key.gen || old.c != c || old.on != key.on {
		u.syms, u.asked = nil, map[int]bool{}
	}
	u.key = key
	u.seq++
	if !key.on || c == nil || !c.Has("referencesProvider") || !c.Has("documentSymbolProvider") || d.Buf.LineCount() > insightMaxLines {
		u.counts = nil
		return
	}
	seq, delay := u.seq, max(useCountDelay, wait)
	if m.syncCmds {
		delay = 0
	}
	m.cmd(tea.Tick(delay, func(time.Time) tea.Msg { return useTickMsg{d, seq} }))
}

func (m *Model) onUseTick(msg useTickMsg) {
	d := msg.d
	u := &d.uses
	c := m.primary(d)
	if msg.seq != u.seq || c == nil {
		return
	}
	m.flushDoc(d)
	u.key.gen = m.lsp.gen // what is sent by flushDoc is not news
	out := useCountMsg{d: d, seq: msg.seq, version: d.Buf.Version(), enc: c.Encoding, syms: u.syms}
	known := u.syms != nil
	top, last := u.key.top, d.step(u.key.top, u.key.h)
	asked := make(map[int]bool, len(u.asked))
	for l := range u.asked {
		asked[l] = true
	}
	file := uri(d)
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		if !known {
			list, err := c.DocumentSymbols(ctx, file)
			if err != nil {
				out.err = err
				return out
			}
			out.syms = countedSymbols(list, []useSymbol{})
		}
		for _, s := range out.syms {
			if s.pos.Line < top || s.pos.Line > last || asked[s.pos.Line] || len(out.asked) == useCountBatch {
				continue
			}
			n := -1
			if locs, err := c.References(ctx, file, s.pos); err == nil {
				n = len(locs)
			}
			out.asked, out.counts = append(out.asked, s), append(out.counts, n)
		}
		return out
	})
}

func (m *Model) onUseCount(msg useCountMsg) {
	d := msg.d
	u := &d.uses
	if msg.err != nil || msg.version != d.Buf.Version() || msg.seq != u.seq {
		return
	}
	u.syms = msg.syms
	if len(u.counts) != d.Buf.LineCount() {
		u.counts = make([][]useCount, d.Buf.LineCount())
	}
	for i, s := range msg.asked {
		l := s.pos.Line
		if l >= len(u.counts) || msg.counts[i] < 0 {
			continue
		}
		u.asked[l] = true
		u.counts[l] = []useCount{{lsp.FromLSPChar(d.Buf.Line(l), s.pos.Character, msg.enc), msg.counts[i]}}
	}
}

// LSP symbol kinds.
const (
	symClass, symMethod, symEnum, symInterface, symFunction, symStruct = 5, 6, 10, 11, 12, 23
	symModule, symNamespace                                            = 2, 3
)

// countedSymbols are the functions and classes of a file and the methods in
// them, without functions inside functions.
func countedSymbols(list []lsp.DocumentSymbol, out []useSymbol) []useSymbol {
	for _, s := range list {
		name := s.Name[strings.LastIndexByte(s.Name, '.')+1:] // (*T).Method
		switch s.Kind {
		case symClass, symMethod, symEnum, symInterface, symFunction, symStruct:
			if s.Location == nil && calledByName(name) {
				out = append(out, useSymbol{name, s.SelectionRange.Start})
			}
		}
		switch s.Kind {
		case symClass, symInterface, symModule, symNamespace:
			out = countedSymbols(s.Children, out)
		}
	}
	return out
}

// calledByName is false for what the language or a test runner calls, and
// for functions without a name.
func calledByName(name string) bool {
	switch name {
	case "main", "init", "constructor", "":
		return false
	}
	for _, p := range []string{"Test", "Benchmark", "Example", "Fuzz", "test_", "__"} {
		if strings.HasPrefix(name, p) {
			return false
		}
	}
	for _, r := range name {
		if !isWordRune(r) && r != '$' && r != '#' {
			return false
		}
	}
	return true
}

func (u *useCounts) shift(c buffer.Change) {
	u.counts = shiftItems(u.counts, c, func(n *useCount) (*int, *int) { return &n.col, nil })
}

// useText is the note behind a line: "3 usages".
func (d *Document) useText(line int) string {
	if line >= len(d.uses.counts) || len(d.uses.counts[line]) == 0 {
		return ""
	}
	if n := d.uses.counts[line][0].n; n > 0 {
		return plural(n, "usage")
	}
	return "no usages"
}

// clickUses lists the uses counted behind a line.
func (m *Model) clickUses(line int) {
	d := m.doc()
	m.recordJump()
	d.Buf.SetCursor(buffer.Pos{Line: line, Col: d.uses.counts[line][0].col}, false)
	d.WantCol = -1
	m.runCommand("find-usages")
}

func (m *Model) toggleUsageCounts() {
	m.cfg.UsageCounts = !m.cfg.UsageCounts
	m.setStatus("Usage counts " + onOff(m.cfg.UsageCounts))
}
