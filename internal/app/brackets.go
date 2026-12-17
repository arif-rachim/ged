package app

import (
	"strings"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/highlight"
	"github.com/arif-rachim/ged/internal/view"
)

const bracketLines = 20000 // how far to look for the other bracket

var bracketPair = map[rune]rune{'(': ')', '[': ']', '{': '}', ')': '(', ']': '[', '}': '{'}

func isOpener(r rune) bool { return r == '(' || r == '[' || r == '{' }

// inText reports whether p is inside a string or comment, where brackets do
// not count.
func (d *Document) inText(p buffer.Pos) bool {
	if p.Line >= len(d.spans) {
		return false
	}
	c := classAt(d.spans[p.Line], p.Col)
	return c == highlight.String || c == highlight.Comment
}

func (d *Document) runeAt(p buffer.Pos) rune {
	if l := d.Buf.Line(p.Line); p.Col >= 0 && p.Col < len(l) {
		return l[p.Col]
	}
	return 0
}

// matchBracket finds the partner of the bracket at p.
func (d *Document) matchBracket(p buffer.Pos) (buffer.Pos, bool) {
	r := d.runeAt(p)
	other, ok := bracketPair[r]
	if !ok || d.inText(p) {
		return p, false
	}
	b := d.Buf
	dir := -1
	if isOpener(r) {
		dir = 1
	}
	depth := 0
	for l, n := p.Line, 0; l >= 0 && l < b.LineCount() && n < bracketLines; l, n = l+dir, n+1 {
		line := b.Line(l)
		c := 0
		if dir < 0 {
			c = len(line) - 1
		}
		if l == p.Line {
			c = p.Col
		}
		for ; c >= 0 && c < len(line); c += dir {
			if line[c] != r && line[c] != other {
				continue
			}
			q := buffer.Pos{Line: l, Col: c}
			if d.inText(q) {
				continue
			}
			if line[c] == r {
				depth++
			} else if depth--; depth == 0 {
				return q, true
			}
		}
	}
	return p, false
}

type bracketState struct {
	key  occurKey
	a, b buffer.Pos
	ok   bool
}

// cursorBrackets returns the pair next to the cursor: the bracket it just
// passed, or the one in front of it.
func (d *Document) cursorBrackets() (a, b buffer.Pos, ok bool) {
	s := &d.bracket
	key := occurKey{doc: d, version: d.Buf.Version(), spans: d.spanVersion, cursor: d.Buf.Cursor}
	if key == s.key {
		return s.a, s.b, s.ok
	}
	*s = bracketState{key: key}
	cur := d.Buf.Cursor
	before := buffer.Pos{Line: cur.Line, Col: cur.Col - 1}
	// A closer just passed or an opener ahead fits best.
	tries := []buffer.Pos{before, cur}
	if isOpener(d.runeAt(before)) && isOpener(d.runeAt(cur)) || d.runeAt(before) == 0 {
		tries = []buffer.Pos{cur, before}
	}
	for _, p := range tries {
		if p.Col < 0 {
			continue
		}
		if q, found := d.matchBracket(p); found {
			s.a, s.b, s.ok = p, q, true
			break
		}
	}
	return s.a, s.b, s.ok
}

func (m *Model) bracketMarks(d *Document, top, h int, marks map[int][]view.Mark) {
	a, b, ok := d.cursorBrackets()
	if !ok || d.Buf.HasSelection() {
		return
	}
	for _, p := range []buffer.Pos{a, b} {
		if p.Line >= top && p.Line < top+h {
			marks[p.Line] = append(marks[p.Line], view.Mark{Start: p.Col, End: p.Col + 1, BG: m.theme.Bracket})
		}
	}
}

func (m *Model) gotoBracket() {
	d := m.doc()
	a, p, ok := d.cursorBrackets()
	if !ok {
		// Not next to one: go to the end of the block around the cursor.
		cur := buffer.Range{Start: d.Buf.Cursor, End: d.Buf.Cursor}
		if _, p, ok = d.enclosing(cur); !ok {
			m.setStatus("No bracket here")
			return
		}
	} else if a.Less(d.Buf.Cursor) && !isOpener(d.runeAt(p)) {
		p.Col++ // stay on the outside
	}
	d.Buf.Checkpoint()
	d.Buf.SetCursor(p, false)
	d.WantCol = -1
}

// enclosing finds the innermost brackets around r.
func (d *Document) enclosing(r buffer.Range) (open, end buffer.Pos, ok bool) {
	b := d.Buf
	depth := 0
	for l, n := r.Start.Line, 0; l >= 0 && n < bracketLines; l, n = l-1, n+1 {
		line := b.Line(l)
		c := len(line) - 1
		if l == r.Start.Line {
			c = r.Start.Col - 1
		}
		for ; c >= 0; c-- {
			if _, is := bracketPair[line[c]]; !is {
				continue
			}
			p := buffer.Pos{Line: l, Col: c}
			if d.inText(p) {
				continue
			}
			if !isOpener(line[c]) {
				depth++
				continue
			}
			if depth > 0 {
				depth--
				continue
			}
			if q, found := d.matchBracket(p); found && !q.Less(r.End) {
				return p, q, true
			}
		}
	}
	return open, end, false
}

// ---- extend selection --------------------------------------------------------

type selStep struct {
	before, after buffer.Range // anchor..cursor
}

// extendSelection grows the selection to the next larger piece of code.
func (m *Model) extendSelection() {
	d := m.doc()
	b := d.Buf
	cur := buffer.Range{Start: b.Cursor, End: b.Cursor}
	if b.HasSelection() {
		cur = b.Selection()
	}
	var best buffer.Range
	size := func(r buffer.Range) int { return (r.End.Line-r.Start.Line)<<20 + r.End.Col - r.Start.Col }
	found := false
	for _, r := range d.selectionSteps(cur) {
		if r.Start.Less(cur.Start) && !r.End.Less(cur.End) || r.Start == cur.Start && cur.End.Less(r.End) {
			if !found || size(r) < size(best) {
				best, found = r, true
			}
		}
	}
	if !found {
		return
	}
	if n := len(d.selSteps); n > 0 && d.selSteps[n-1].after != (buffer.Range{Start: b.Anchor, End: b.Cursor}) {
		d.selSteps = nil
	}
	d.selSteps = append(d.selSteps, selStep{buffer.Range{Start: b.Anchor, End: b.Cursor}, best})
	b.Checkpoint()
	b.Anchor, b.Cursor = best.Start, best.End
	d.WantCol = -1
}

// shrinkSelection takes the last step back.
func (m *Model) shrinkSelection() {
	d := m.doc()
	b := d.Buf
	n := len(d.selSteps)
	if n == 0 || d.selSteps[n-1].after != (buffer.Range{Start: b.Anchor, End: b.Cursor}) {
		d.selSteps = nil
		return
	}
	s := d.selSteps[n-1]
	d.selSteps = d.selSteps[:n-1]
	b.Anchor, b.Cursor = b.Clamp(s.before.Start), b.Clamp(s.before.End)
}

// selectionSteps lists pieces of code around cur, in any order.
func (d *Document) selectionSteps(cur buffer.Range) []buffer.Range {
	b := d.Buf
	out := []buffer.Range{b.WordAt(cur.Start), {End: b.End()}}
	lines := func(first, last int) buffer.Range {
		return buffer.Range{Start: buffer.Pos{Line: first, Col: len([]rune(b.LeadingWhitespace(first)))}, End: buffer.Pos{Line: last, Col: b.LineLen(last)}}
	}
	// A string on one line, without and with its quotes.
	if l := cur.Start.Line; l == cur.End.Line && l < len(d.spans) {
		is := func(c int) bool { return classAt(d.spans[l], c) == highlight.String }
		s, e := cur.Start.Col, cur.Start.Col
		for s > 0 && is(s-1) {
			s--
		}
		for e < b.LineLen(l) && is(e) {
			e++
		}
		if e-s >= 2 && cur.End.Col <= e {
			out = append(out, buffer.Range{Start: buffer.Pos{Line: l, Col: s}, End: buffer.Pos{Line: l, Col: e}})
			if strings.ContainsRune("\"'`", b.Line(l)[s]) {
				out = append(out, buffer.Range{Start: buffer.Pos{Line: l, Col: s + 1}, End: buffer.Pos{Line: l, Col: e - 1}})
			}
		}
	}
	out = append(out, lines(cur.Start.Line, cur.End.Line))
	// From "(a, b)" to "call(a, b)".
	if p, ok := d.matchBracket(cur.Start); ok && cur.End == (buffer.Pos{Line: p.Line, Col: p.Col + 1}) {
		out = append(out, buffer.Range{Start: d.calleeStart(cur.Start), End: cur.End})
	}
	// Brackets: one argument, all of them, with the brackets, the call, and
	// the whole statement.
	if open, end, ok := d.enclosing(cur); ok {
		in := buffer.Pos{Line: open.Line, Col: open.Col + 1}
		after := buffer.Pos{Line: end.Line, Col: end.Col + 1}
		out = append(out, d.trimRange(buffer.Range{Start: in, End: end}), buffer.Range{Start: open, End: after}, lines(open.Line, end.Line))
		a, e := in, end
		for p := in; p.Less(end); {
			r := d.runeAt(p)
			if r == ',' && !d.inText(p) {
				if p.Less(cur.Start) {
					a = buffer.Pos{Line: p.Line, Col: p.Col + 1}
				} else if !p.Less(cur.End) {
					e = p
					break
				}
			} else if isOpener(r) {
				if q, ok := d.matchBracket(p); ok {
					p = q
				}
			}
			p = b.Right(p)
		}
		out = append(out, d.trimRange(buffer.Range{Start: a, End: e}))
		out = append(out, buffer.Range{Start: d.calleeStart(open), End: after})
	}
	// Indented blocks (Python, YAML), without and with the line above.
	blank := func(l int) bool { return strings.TrimSpace(b.LineString(l)) == "" }
	ind := func(l int) int {
		return view.VisualCol(b.Line(l), len([]rune(b.LeadingWhitespace(l))), d.Indent.TabWidth)
	}
	first, last := cur.Start.Line, cur.End.Line
	if !blank(first) {
		in := ind(first)
		for l := first - 1; l >= 0 && (blank(l) || ind(l) >= in); l-- {
			if !blank(l) {
				first = l
			}
		}
		for l := last + 1; l < b.LineCount() && (blank(l) || ind(l) >= in); l++ {
			if !blank(l) {
				last = l
			}
		}
		if in > 0 {
			out = append(out, lines(first, last))
			// A block in brackets ends with the line that closes it.
			for l := last + 1; l < b.LineCount(); l++ {
				if !blank(l) {
					if strings.ContainsAny(strings.TrimSpace(b.LineString(l))[:1], ")]}") {
						last = l
					}
					break
				}
			}
			for l := first - 1; l >= 0; l-- {
				if !blank(l) {
					out = append(out, lines(l, last))
					break
				}
			}
		}
	}
	return out
}

// calleeStart is where the "a.b" in front of an opening bracket starts.
func (d *Document) calleeStart(p buffer.Pos) buffer.Pos {
	line := d.Buf.Line(p.Line)
	for p.Col > 0 && (isWordRune(line[p.Col-1]) || line[p.Col-1] == '.') {
		p.Col--
	}
	return p
}

// trimRange leaves out white space at both ends.
func (d *Document) trimRange(r buffer.Range) buffer.Range {
	b := d.Buf
	space := func(p buffer.Pos) bool { c := d.runeAt(p); return c == 0 || c == ' ' || c == '\t' }
	for r.Start.Less(r.End) && space(r.Start) {
		r.Start = b.Right(r.Start)
	}
	for r.Start.Less(r.End) && space(b.Left(r.End)) {
		r.End = b.Left(r.End)
	}
	return r
}

// ---- moving lines ------------------------------------------------------------

// moveLines swaps the lines of the selection with the line above or below.
func (m *Model) moveLines(dir int) {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	b := d.Buf
	sel := b.Selection()
	first, last := sel.Start.Line, sel.End.Line
	if last > first && sel.End.Col == 0 {
		last-- // the selection ends before this line
	}
	if (dir < 0 && first == 0) || (dir > 0 && last >= b.LineCount()-1) {
		return
	}
	var ls []string
	for l := first; l <= last; l++ {
		ls = append(ls, b.LineString(l))
	}
	from, to := first, last
	if dir < 0 {
		from--
		ls = append(ls, b.LineString(from))
	} else {
		to++
		ls = append([]string{b.LineString(to)}, ls...)
	}
	anchor, cursor := b.Anchor, b.Cursor
	b.Checkpoint()
	b.BeginGroup("")
	b.Replace(buffer.Range{Start: buffer.Pos{Line: from}, End: buffer.Pos{Line: to, Col: b.LineLen(to)}}, strings.Join(ls, "\n"))
	anchor.Line += dir
	cursor.Line += dir
	b.Anchor, b.Cursor = b.Clamp(anchor), b.Clamp(cursor)
	b.Checkpoint()
}
