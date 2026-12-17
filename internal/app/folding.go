package app

import (
	"sort"
	"strings"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/view"
)

// Folding and sticky lines. Both follow the indentation, so they work for
// every language and need no server. All conversions between rows of the
// screen and lines of the text are here.

const (
	stickyMax    = 3
	stickyHeight = 12   // smaller editors have no room for sticky lines
	stickyScan   = 5000 // lines looked at above the top
)

// fold hides the lines after line up to and including end.
type fold struct{ line, end int }

type foldState struct {
	list   []fold // sorted by line; may be nested
	hidden []fold // the hidden lines, line to end, merged
	gen    int    // counts changes
}

func (s *foldState) set(list []fold) {
	sort.Slice(list, func(i, j int) bool { return list[i].line < list[j].line })
	s.list, s.hidden = list, nil
	s.gen++
	for _, f := range list {
		h := fold{f.line + 1, f.end}
		if n := len(s.hidden); n > 0 && h.line <= s.hidden[n-1].end+1 {
			s.hidden[n-1].end = max(s.hidden[n-1].end, h.end)
			continue
		}
		s.hidden = append(s.hidden, h)
	}
}

func (s *foldState) has(line int) bool {
	for _, f := range s.list {
		if f.line == line {
			return true
		}
	}
	return false
}

// shift follows an edit; a fold whose hidden lines are touched opens.
func (s *foldState) shift(c buffer.Change) {
	if len(s.list) == 0 {
		return
	}
	dl := c.NewEnd.Line - c.OldEnd.Line
	var out []fold
	for _, f := range s.list {
		switch {
		case c.OldEnd.Line < f.line || (c.OldEnd.Line == f.line && c.OldEnd.Col == 0 && c.Start.Line < f.line):
			out = append(out, fold{f.line + dl, f.end + dl})
		case c.Start.Line > f.end, c.Start.Line == f.line && c.OldEnd.Line == f.line && dl == 0:
			out = append(out, f)
		case c.Start == buffer.Pos{Line: f.line} && c.OldEnd == c.Start && c.NewEnd.Col == 0:
			out = append(out, fold{f.line + dl, f.end + dl}) // whole lines before it
		}
	}
	s.set(out)
}

// reveal opens the folds that hide line.
func (s *foldState) reveal(line int) {
	var out []fold
	for _, f := range s.list {
		if line <= f.line || line > f.end {
			out = append(out, f)
		}
	}
	if len(out) != len(s.list) {
		s.set(out)
	}
}

// row is the number of visible lines above line; a hidden line counts as
// the one it is folded into.
func (s *foldState) row(line int) int {
	n := line
	for _, h := range s.hidden {
		if line < h.line {
			break
		}
		n -= min(line, h.end) - h.line + 1
	}
	return n
}

// line is the opposite of row.
func (s *foldState) line(row int) int {
	for _, h := range s.hidden {
		if row < h.line {
			break
		}
		row += h.end - h.line + 1
	}
	return row
}

// step moves n visible lines from line.
func (d *Document) step(line, n int) int { return d.folds.line(max(0, d.folds.row(line)+n)) }

// lineAt is the line shown in a row of the editor: -1 above the first line,
// and possibly past the end.
func (m *Model) lineAt(d *Document, row int) int {
	if st := m.sticky(d, d.View.Top, m.editorHeight()); row >= 0 && row < len(st) {
		return st[row]
	}
	if row += d.folds.row(d.View.Top); row < 0 {
		return -1
	}
	return d.folds.line(row)
}

// rows are the lines shown from top.
func (d *Document) rows(top, h int) []int {
	out := make([]int, h)
	first := d.folds.row(top)
	for i := range out {
		out[i] = d.folds.line(first + i)
	}
	return out
}

// indentOf is the width of the white space before the text of a line, -1
// for an empty line.
func (d *Document) indentOf(line int) int {
	w := 0
	for _, r := range d.Buf.Line(line) {
		switch r {
		case ' ':
			w++
		case '\t':
			w += d.Indent.TabWidth - w%d.Indent.TabWidth
		default:
			return w
		}
	}
	return -1
}

// startsClosed reports a line that starts with a closing bracket.
func (d *Document) startsClosed(line int) bool {
	t := strings.TrimSpace(d.Buf.LineString(line))
	return t != "" && strings.IndexByte(")]}", t[0]) >= 0
}

// foldRanges are all places that can be folded: a line followed by lines
// that are indented more.
func (d *Document) foldRanges() []fold {
	type open struct{ line, indent int }
	var stack []open
	var out []fold
	last := -1 // the last line with text
	closeTo := func(indent, end int) {
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			o := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if last > o.line {
				out = append(out, fold{o.line, end})
			}
		}
	}
	for l := 0; l < d.Buf.LineCount(); l++ {
		in := d.indentOf(l)
		if in < 0 {
			continue
		}
		end := last
		if d.startsClosed(l) {
			end = l - 1 // empty lines before the closing bracket too
		}
		closeTo(in, end)
		stack = append(stack, open{l, in})
		last = l
	}
	closeTo(-1, last)
	sort.Slice(out, func(i, j int) bool { return out[i].line < out[j].line })
	return out
}

// foldFrom is the fold that starts at line.
func (d *Document) foldFrom(line int) (fold, bool) {
	if line >= d.Buf.LineCount() {
		return fold{}, false
	}
	in := d.indentOf(line)
	f := fold{line, line}
	if in < 0 {
		return f, false
	}
	for l := line + 1; l < d.Buf.LineCount(); l++ {
		switch w := d.indentOf(l); {
		case w < 0:
			continue
		case w <= in:
			ok := f.end > line
			if ok && d.startsClosed(l) {
				f.end = l - 1
			}
			return f, ok
		}
		f.end = l
	}
	return f, f.end > line
}

func (m *Model) foldLine(line int) {
	d := m.doc()
	f, ok := d.foldFrom(line)
	for l := line - 1; !ok && l >= 0; l-- {
		// Not a start: the block around it.
		if g, is := d.foldFrom(l); is && g.end >= line {
			f, ok = g, true
		}
	}
	if !ok {
		m.setStatus("Nothing to fold here")
		return
	}
	if d.folds.has(f.line) {
		return
	}
	d.folds.set(append(d.folds.list, f))
	m.leaveFolds(d)
}

// leaveFolds moves a cursor that was just hidden to the end of the line
// that stays visible.
func (m *Model) leaveFolds(d *Document) {
	b := d.Buf
	l := b.Cursor.Line
	if v := d.folds.line(d.folds.row(l)); v != l {
		b.Checkpoint()
		b.SetCursor(buffer.Pos{Line: v, Col: b.LineLen(v)}, false)
		d.WantCol = -1
	} else if a := b.Anchor.Line; d.folds.line(d.folds.row(a)) != a {
		b.SetCursor(b.Cursor, false)
	}
	d.View.Top = d.folds.line(d.folds.row(d.View.Top))
}

func (m *Model) unfoldLine(line int) {
	d := m.doc()
	var out []fold
	for _, f := range d.folds.list {
		if f.line != line {
			out = append(out, f)
		}
	}
	if len(out) == len(d.folds.list) {
		m.setStatus("Nothing to unfold here")
		return
	}
	d.folds.set(out)
}

func (m *Model) toggleFold(line int) {
	if m.doc().folds.has(line) {
		m.unfoldLine(line)
	} else {
		m.foldLine(line)
	}
}

func (m *Model) foldAll() {
	d := m.doc()
	d.folds.set(d.foldRanges())
	m.leaveFolds(d)
}

// foldMark is the arrow in the gutter, if line can be folded.
func (m *Model) foldMark(d *Document, line int) (rune, bool) {
	if d.folds.has(line) {
		return '▸', true
	}
	if line == d.Buf.Cursor.Line && line+1 < d.Buf.LineCount() {
		if _, ok := d.foldFrom(line); ok {
			return '▾', true
		}
	}
	return 0, false
}

// ---- sticky lines ---------------------------------------------------------------

type stickyKey struct{ version, row, h, folds int }

type stickyState struct {
	key   stickyKey
	lines []int
}

func (m *Model) hasSticky(d *Document) bool {
	return m.cfg.StickyLines && d.Lang != lang.Text && d.Lang.ID != "markdown"
}

// sticky are the lines that stay at the top: the starts of the blocks that
// the first visible lines are in.
func (m *Model) sticky(d *Document, top, h int) []int {
	if !m.hasSticky(d) || h < stickyHeight || top == 0 {
		return nil
	}
	key := stickyKey{d.Buf.Version(), top, h, d.folds.gen}
	if key == d.stickyLines.key {
		return d.stickyLines.lines
	}
	var out []int
	for k := 1; k <= stickyMax; k++ {
		// The line in row k-1 makes way if it is in k blocks or more.
		anc := d.ancestors(d.step(top, k-1))
		if len(anc) < k {
			break
		}
		out = anc[:k]
	}
	d.stickyLines = stickyState{key, out}
	return out
}

// ancestors are the starts of the blocks around line, outermost first.
func (d *Document) ancestors(line int) []int {
	if line >= d.Buf.LineCount() {
		return nil
	}
	in := d.indentOf(line)
	for l := line + 1; in < 0 && l < d.Buf.LineCount(); l++ {
		in = d.indentOf(l)
	}
	var out []int
	for l := line - 1; l >= 0 && line-l < stickyScan && in > 0; l-- {
		w := d.indentOf(l)
		if w < 0 || w >= in {
			continue
		}
		t := strings.TrimSpace(d.Buf.LineString(l))
		if strings.IndexByte("})]", t[0]) >= 0 && strings.IndexByte("{([:,", t[len(t)-1]) < 0 {
			continue // the end of a block
		}
		in = w
		out = append([]int{l}, out...)
	}
	return out
}

// follow scrolls to the cursor, in visible lines, and keeps it out from
// under the sticky lines.
func (m *Model) follow(d *Document, h, w int) {
	cur := d.Buf.Cursor
	for _, p := range append([]caret{d.mainCaret()}, d.carets()...) {
		d.folds.reveal(p.cursor.Line)
	}
	v := view.Viewport{Top: d.folds.row(d.View.Top), Left: d.View.Left}
	v.Follow(d.folds.row(cur.Line), view.VisualCol(d.Buf.Line(cur.Line), cur.Col, d.Indent.TabWidth), h, w)
	for v.Top > 0 && d.folds.row(cur.Line)-v.Top < len(m.sticky(d, d.folds.line(v.Top), h)) {
		v.Top--
	}
	d.View = view.Viewport{Top: d.folds.line(v.Top), Left: v.Left}
}
