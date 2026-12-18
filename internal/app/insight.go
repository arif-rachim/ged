package app

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/highlight"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/view"
)

// What a language server knows about the text on screen: names of
// parameters and inferred types shown inside the lines, colours by meaning,
// and code that is unused or deprecated.

const (
	insightDelay    = 200 * time.Millisecond
	insightMaxLines = 10000
	hintMaxWidth    = 32
)

// insight is the server's last answer for a document, moved along with
// later edits until the next one.
type insight struct {
	key    insightKey
	seq    int
	colors [][]highlight.Span
	struck [][]highlight.Span // deprecated names
	hints  [][]view.Inlay
}

// insightKey is everything the answer depends on.
type insightKey struct {
	c               *lsp.Client
	version         int
	gen, diags      int
	hints, semantic bool
}

type (
	insightTickMsg struct {
		d   *Document
		seq int
	}
	insightMsg struct {
		d       *Document
		seq     int
		version int
		enc     lsp.Encoding
		tokens  []lsp.SemanticToken
		hints   []lsp.InlayHint
		// failed: keep what there was.
		tokensFailed, hintsFailed bool
	}
)

// updateInsight runs after every message; it asks again when the text or
// what the server knows has changed.
func (m *Model) updateInsight(d *Document) {
	in := &d.insight
	c := m.primary(d)
	key := insightKey{c: c, version: d.Buf.Version(), gen: m.lsp.gen, diags: m.lsp.diagGen, hints: m.cfg.InlayHints, semantic: m.cfg.SemanticColors}
	if key == in.key {
		return
	}
	in.key = key
	in.seq++
	if !key.hints || c == nil {
		in.hints = nil
	}
	if !key.semantic || c == nil {
		in.colors, in.struck = nil, nil
	}
	if c == nil || d.Buf.LineCount() > insightMaxLines || !(key.hints && c.Has("inlayHintProvider") || key.semantic && c.Has("semanticTokensProvider")) {
		return
	}
	seq, delay := in.seq, insightDelay
	if m.syncCmds {
		delay = 0
	}
	m.cmd(tea.Tick(delay, func(time.Time) tea.Msg { return insightTickMsg{d, seq} }))
}

func (m *Model) onInsightTick(msg insightTickMsg) {
	d := msg.d
	c := m.primary(d)
	if msg.seq != d.insight.seq || c == nil {
		return
	}
	m.flushDoc(d)
	// What is sent by flushDoc is not news.
	d.insight.key.gen = m.lsp.gen
	out := insightMsg{d: d, seq: msg.seq, version: d.Buf.Version(), enc: c.Encoding}
	u := uri(d)
	hints := m.cfg.InlayHints && c.Has("inlayHintProvider")
	semantic := m.cfg.SemanticColors && c.Has("semanticTokensProvider")
	last := d.Buf.LineCount() - 1
	all := lsp.Range{End: lsp.Position{Line: last, Character: lsp.ToLSPChar(d.Buf.Line(last), d.Buf.LineLen(last), c.Encoding)}}
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		var err error
		if semantic {
			out.tokens, err = c.SemanticTokens(ctx, u)
			out.tokensFailed = err != nil
		}
		if hints {
			out.hints, err = c.InlayHints(ctx, u, all)
			out.hintsFailed = err != nil
		}
		return out
	})
}

func (m *Model) onInsight(msg insightMsg) {
	d := msg.d
	in := &d.insight
	if msg.seq != in.seq || msg.version != d.Buf.Version() {
		return // a newer one is on its way
	}
	n := d.Buf.LineCount()
	if !msg.tokensFailed && m.cfg.SemanticColors {
		in.colors, in.struck = make([][]highlight.Span, n), make([][]highlight.Span, n)
		for _, t := range msg.tokens {
			if t.Line >= n {
				continue
			}
			line := d.Buf.Line(t.Line)
			s := highlight.Span{Start: lsp.FromLSPChar(line, t.Start, msg.enc), End: lsp.FromLSPChar(line, t.Start+t.Length, msg.enc)}
			if t.Is("deprecated") {
				in.struck[t.Line] = append(in.struck[t.Line], s)
			}
			if cl, ok := semanticClass(t); ok {
				s.Class = cl
				in.colors[t.Line] = append(in.colors[t.Line], s)
			}
		}
	}
	if !msg.hintsFailed && m.cfg.InlayHints {
		in.hints = make([][]view.Inlay, n)
		for _, h := range msg.hints {
			l := h.Position.Line
			text := h.Label()
			if l >= n || text == "" {
				continue
			}
			if view.StringWidth(text) > hintMaxWidth {
				text = view.Fit(text, hintMaxWidth-1) + "…"
			}
			col := lsp.FromLSPChar(d.Buf.Line(l), h.Position.Character, msg.enc)
			if h.Kind == hintParameter && !literalAt(d.Buf.Line(l), col) {
				continue // add(count) says it already
			}
			if h.PaddingLeft && !strings.HasPrefix(text, ":") {
				text = " " + text
			}
			if h.PaddingRight {
				text += " "
			}
			in.hints[l] = append(in.hints[l], view.Inlay{Col: col, Text: text, Style: m.theme.Hint})
		}
		for _, l := range in.hints {
			slices.SortStableFunc(l, func(a, b view.Inlay) int { return a.Col - b.Col })
		}
	}
}

const hintParameter = 2 // lsp's InlayHintKind

// literalAt reports an argument at col that does not name what it is: not a
// variable or a call.
func literalAt(line []rune, col int) bool {
	end := col
	for end < len(line) && isWordRune(line[end]) {
		end++
	}
	if end == col {
		return true // a string, bracket or sign
	}
	switch w := string(line[col:end]); w {
	case "true", "false", "nil", "null", "undefined", "None", "True", "False", "function", "func", "lambda", "async":
		return true
	default:
		return w[0] >= '0' && w[0] <= '9' || end < len(line) && (line[end] == '\'' || line[end] == '"') // b"..."
	}
}

// semanticClass is the colour class of a token; false leaves the colour the
// highlighter gave it.
func semanticClass(t lsp.SemanticToken) (highlight.Class, bool) {
	if t.Is("defaultLibrary") && t.Type != "property" && t.Type != "method" && t.Type != "function" {
		return 0, false
	}
	switch t.Type {
	case "class", "struct", "enum", "interface", "type":
		return highlight.Type, true
	case "typeParameter":
		return highlight.TypeParam, true
	case "parameter":
		return highlight.Parameter, true
	case "property", "event":
		return highlight.Property, true
	case "enumMember":
		return highlight.Constant, true
	case "function", "method":
		return highlight.Function, true
	case "namespace":
		return highlight.Namespace, true
	case "variable":
		return highlight.Plain, true
	}
	return 0, false
}

// shift moves the answer along with an edit. What the edit touches goes.
func (in *insight) shift(c buffer.Change) {
	span := func(s *highlight.Span) (*int, *int) { return &s.Start, &s.End }
	in.colors = shiftItems(in.colors, c, span)
	in.struck = shiftItems(in.struck, c, span)
	in.hints = shiftItems(in.hints, c, func(n *view.Inlay) (*int, *int) { return &n.Col, nil })
}

// shiftItems moves items kept per line, each from *start to *end (or only
// at *start), along with an edit.
func shiftItems[T any](lines [][]T, c buffer.Change, span func(*T) (start, end *int)) [][]T {
	if c.Start.Line >= len(lines) || c.OldEnd.Line >= len(lines) {
		return lines
	}
	var first, last []T
	for _, it := range lines[c.Start.Line] {
		s, e := span(&it)
		if e == nil {
			e = s
		}
		if *e < c.Start.Col || *e == c.Start.Col && c.NewText != "" && s == e {
			first = append(first, it)
		} else if *e == c.Start.Col && s != e {
			first = append(first, it)
		}
	}
	for _, it := range lines[c.OldEnd.Line] {
		s, e := span(&it)
		if *s < c.OldEnd.Col || c.Start == c.OldEnd && *s == c.Start.Col && e == nil {
			continue
		}
		d := c.NewEnd.Col - c.OldEnd.Col
		*s += d
		if e != nil {
			*e += d
		}
		last = append(last, it)
	}
	mid := make([][]T, c.NewEnd.Line-c.Start.Line+1)
	mid[0] = first
	mid[len(mid)-1] = append(mid[len(mid)-1], last...)
	return slices.Concat(lines[:c.Start.Line], mid, lines[c.OldEnd.Line+1:])
}

// mergeSpans puts the spans of over on top of those of base.
func mergeSpans(base, over []highlight.Span) []highlight.Span {
	if len(over) == 0 {
		return base
	}
	var out []highlight.Span
	for _, b := range base {
		at := b.Start
		for _, o := range over {
			if o.End <= at || o.Start >= b.End {
				continue
			}
			if o.Start > at {
				out = append(out, highlight.Span{Start: at, End: o.Start, Class: b.Class})
			}
			at = max(at, o.End)
		}
		if at < b.End {
			out = append(out, highlight.Span{Start: at, End: b.End, Class: b.Class})
		}
	}
	out = append(out, over...)
	slices.SortFunc(out, func(a, b highlight.Span) int { return a.Start - b.Start })
	return out
}

// coloredSpans are the highlighter's spans of lines top to last with the
// server's colours on top.
func (d *Document) coloredSpans(top, last int) [][]highlight.Span {
	if len(d.insight.colors) == 0 {
		return d.spans
	}
	out := slices.Clone(d.spans)
	for l := max(0, top); l <= last && l < len(out) && l < len(d.insight.colors); l++ {
		out[l] = mergeSpans(out[l], d.insight.colors[l])
	}
	return out
}

// usageMarks fades code nothing uses and strikes out what is deprecated.
func (m *Model) usageMarks(d *Document, top, h int, out map[int][]view.Mark) {
	for l := top; l < top+h && l < len(d.insight.struck); l++ {
		for _, s := range d.insight.struck[l] {
			out[l] = append(out[l], view.Mark{Start: s.Start, End: s.End, BG: -1, Strike: true})
		}
	}
	for name, list := range m.lsp.diags[d.Abs] {
		enc := m.encodingOf(d, name)
		for _, dg := range list {
			if !dg.unused && !dg.deprecated || dg.rng.End.Line < top || dg.line >= top+h || dg.line >= d.Buf.LineCount() {
				continue
			}
			r := m.diagRange(d, dg, enc)
			for l := max(top, r.Start.Line); l <= r.End.Line && l < top+h; l++ {
				k := view.Mark{End: d.Buf.LineLen(l), BG: -1, Unused: dg.unused, Strike: dg.deprecated}
				if l == r.Start.Line {
					k.Start = r.Start.Col
				}
				if l == r.End.Line {
					k.End = r.End.Col
				}
				out[l] = append(out[l], k)
			}
		}
	}
}

// ---- texts inside lines ----------------------------------------------------

// inlays are the texts shown inside a line.
func (d *Document) inlays(line int) []view.Inlay {
	if n := d.renaming.inlays(d, line); n != nil {
		return n
	}
	var out []view.Inlay
	if line < len(d.insight.hints) {
		out = d.insight.hints[line]
	}
	if d.colors {
		out = mergeInlays(out, d.colorSamples(line))
	}
	return out
}

// visualCol is the screen column of column col of a line, colAt the
// opposite, and lineWidth the width of the line.
func (d *Document) visualCol(line, col int) int {
	return view.VisualColIn(d.Buf.Line(line), col, d.Indent.TabWidth, d.inlays(line))
}

func (d *Document) colAt(line, vc int) int {
	return view.RuneColAtIn(d.Buf.Line(line), vc, d.Indent.TabWidth, d.inlays(line))
}

func (d *Document) lineWidth(line int) int {
	return view.LineWidthIn(d.Buf.Line(line), d.Indent.TabWidth, d.inlays(line))
}

func (m *Model) toggleInlayHints() {
	m.cfg.InlayHints = !m.cfg.InlayHints
	m.setStatus("Inlay hints " + onOff(m.cfg.InlayHints))
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// ---- indent guides -----------------------------------------------------------

// guides are the columns of the indent guides on a line: one per level
// between the margin and the text. An empty line has those of the lines
// around it.
func (d *Document) guides(line int) []int {
	if line >= d.Buf.LineCount() {
		return nil
	}
	w := d.indentOf(line)
	if w < 0 {
		around := func(step int) int {
			for l, n := line+step, 0; l >= 0 && l < d.Buf.LineCount() && n < 100; l, n = l+step, n+1 {
				if w := d.indentOf(l); w >= 0 {
					return w
				}
			}
			return 0
		}
		w = min(around(-1), around(1))
	}
	var out []int
	for c := d.Indent.TabWidth; d.Indent.TabWidth > 0 && c < w; c += d.Indent.TabWidth {
		out = append(out, c)
	}
	return out
}
