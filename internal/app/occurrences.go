package app

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/highlight"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/view"
)

// With the cursor on a symbol, every use of it in the file is highlighted.
// A language server knows which ones are really the same symbol; without one
// (or when it has no answer) equal names outside strings and comments count.

// occurDelay keeps the server from being asked on every cursor step.
const occurDelay = 120 * time.Millisecond

type occurState struct {
	key    occurKey
	at     buffer.Range // the symbol under the cursor
	ranges []buffer.Range
	seq    int // drops answers for an older position
}

// occurKey is everything the highlights depend on.
type occurKey struct {
	doc            *Document
	version, spans int
	cursor, anchor buffer.Pos
	server         bool
}

type (
	occurTickMsg struct{ seq int }
	occurMsg     struct {
		seq    int
		ranges []lsp.Range
		enc    lsp.Encoding
		err    error
	}
)

// updateOccurrences runs after every message and is cheap when nothing moved.
func (m *Model) updateOccurrences() {
	d, o := m.doc(), &m.occur
	b := d.Buf
	c := m.primary(d)
	server := c != nil && c.Has("documentHighlightProvider")
	key := occurKey{doc: d, version: b.Version(), spans: d.spanVersion, cursor: b.Cursor, anchor: b.Anchor, server: server}
	if key == o.key {
		return
	}
	old := o.key
	o.key = key

	at := b.WordAt(b.Cursor)
	// A selection hides them, unless it is the symbol itself (double click).
	if m.symbolAt(d, b.Cursor) == "" || (b.HasSelection() && b.Selection() != at) || d.blockSel() != nil || len(d.carets()) > 0 {
		o.at, o.ranges = buffer.Range{}, nil
		o.seq++
		return
	}
	if at == o.at && old.doc == d && old.version == key.version && old.spans == key.spans && old.server == server {
		return // moved inside the same word
	}
	o.at, o.ranges = at, nil
	o.seq++
	if !server {
		o.ranges = sameNames(d, at)
		return
	}
	seq := o.seq
	m.cmd(tea.Tick(occurDelay, func(time.Time) tea.Msg { return occurTickMsg{seq} }))
}

func (m *Model) onOccurTick(msg occurTickMsg) {
	d := m.doc()
	c := m.primary(d)
	if msg.seq != m.occur.seq || c == nil {
		return
	}
	m.flushDoc(d)
	pos, u := m.cursorPosition(d, c), uri(d)
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		rs, err := c.DocumentHighlight(ctx, u, pos)
		return occurMsg{seq: msg.seq, ranges: rs, enc: c.Encoding, err: err}
	})
}

func (m *Model) onOccurrences(msg occurMsg) {
	o := &m.occur
	if msg.seq != o.seq || o.key.doc != m.doc() || o.key.version != m.doc().Buf.Version() {
		return
	}
	d := m.doc()
	if msg.err != nil || len(msg.ranges) == 0 {
		o.ranges = sameNames(d, o.at)
		return
	}
	o.ranges = nil
	for _, r := range msg.ranges {
		if r.Start.Line != r.End.Line {
			continue // gopls also marks whole blocks for some keywords
		}
		line := d.Buf.Line(r.Start.Line)
		o.ranges = append(o.ranges, buffer.Range{
			Start: buffer.Pos{Line: r.Start.Line, Col: lsp.FromLSPChar(line, r.Start.Character, msg.enc)},
			End:   buffer.Pos{Line: r.End.Line, Col: lsp.FromLSPChar(line, r.End.Character, msg.enc)},
		})
	}
}

// sameNames finds the word at r everywhere in the code of the document.
func sameNames(d *Document, r buffer.Range) []buffer.Range {
	word := d.Buf.Line(r.Start.Line)[r.Start.Col:r.End.Col]
	var out []buffer.Range
	for l := 0; l < d.Buf.LineCount(); l++ {
		line := d.Buf.Line(l)
		for i := 0; i < len(line); i++ {
			if !isWordRune(line[i]) {
				continue
			}
			s := i
			for i < len(line) && isWordRune(line[i]) {
				i++
			}
			if string(line[s:i]) != string(word) {
				continue
			}
			if l < len(d.spans) {
				if c := classAt(d.spans[l], s); c == highlight.Comment || c == highlight.String {
					continue
				}
			}
			out = append(out, buffer.Range{Start: buffer.Pos{Line: l, Col: s}, End: buffer.Pos{Line: l, Col: i}})
		}
	}
	return out
}

// occurrenceMarks adds the visible highlights to marks. A symbol that occurs
// only once is left alone.
func (m *Model) occurrenceMarks(d *Document, top, h int, marks map[int][]view.Mark) {
	o := &m.occur
	if o.key.doc != d || o.key.version != d.Buf.Version() || len(o.ranges) < 2 {
		return
	}
	for _, r := range o.ranges {
		if l := r.Start.Line; l >= top && l < top+h {
			marks[l] = append(marks[l], view.Mark{Start: r.Start.Col, End: r.End.Col, BG: m.theme.Occur})
		}
	}
}
