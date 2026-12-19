package view

import (
	"slices"
	"strconv"
	"strings"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/highlight"
)

// Mark is a background highlight on part of a line (search matches).
type Mark struct {
	Start, End int // rune columns
	BG         int // -1: as it is
	Underline  bool
	Curly      bool // a wavy underline
	UL         int  // underline colour, 0 for the text's
	FG         int  // text colour, 0 for the one it has
	Unused     bool // paler: code nothing uses
	Strike     bool // deprecated
}

// GutterMark is a one-character marker in the gutter (diagnostics).
type GutterMark struct {
	Char  rune
	Style Style
}

// Frame is everything needed to draw the text area.
type Frame struct {
	Buf       *buffer.Buffer
	Top, Left int
	// Rows are the lines to draw when they do not simply follow Top; the
	// first Sticky of them stay there while scrolling.
	Rows   []int
	Sticky int
	// Parts are the visual columns that each row shows of its line, when
	// long lines go on in the next row; To is -1 for the end of the line.
	Parts []Part
	// Ruler is the column of the line at the right margin, 0 for none.
	Ruler int
	// Folded reports lines that stand for the hidden ones after them.
	Folded func(line int) bool
	// Notes are shown behind the text of lines.
	Notes map[int]string
	// Quiet texts are shown there too, when there is no note.
	Quiet func(line int) string
	// Inlays are texts inside lines that are not in the file.
	Inlays func(line int) []Inlay
	// Guides returns the columns of a line's indent guides.
	Guides func(line int) []int
	// Passive frames have no cursor and selection.
	Passive  bool
	Width    int // total width including gutter
	Height   int
	TabWidth int
	Spans    [][]highlight.Span
	Marks    map[int][]Mark
	Gutter   map[int]GutterMark
	Changes  map[int]GutterMark // between the line numbers and the text
	// Side is a column of SideWidth cells left of everything else.
	SideWidth int
	Side      func(line int) string
	// Block returns the characters of a line inside a column selection;
	// start == end is a caret. nil when there is none.
	Block func(line int) (start, end int, ok bool)
	// Ranges are more selections and Carets more cursors, by line.
	Ranges []buffer.Range
	Carets map[int][]int
	Theme  *Theme
}

// Part is a piece of a line, in visual columns.
type Part struct{ From, To int }

// GutterWidth returns the gutter width for a buffer with n lines: one
// marker column, the line number and a space.
func GutterWidth(n int) int {
	d := len(strconv.Itoa(n))
	if d < 3 {
		d = 3
	}
	return d + 2
}

// Viewport is the scroll position of one buffer.
type Viewport struct {
	Top, Left int
	// Wrap is the width at which lines go on in the next row, 0 when they
	// do not; Sub is the row of line Top that is the first on the screen.
	Wrap, Sub int
}

// Follow scrolls so (line, visualCol) is visible in a text area of size
// h x w, keeping a small vertical margin.
func (v *Viewport) Follow(line, vcol, h, w int) {
	margin := 2
	if h < 8 {
		margin = 0
	}
	if line < v.Top+margin {
		v.Top = line - margin
	}
	if line >= v.Top+h-margin {
		v.Top = line - h + margin + 1
	}
	if v.Top < 0 {
		v.Top = 0
	}
	if w > 0 {
		if vcol < v.Left {
			v.Left = vcol
		}
		if vcol >= v.Left+w {
			v.Left = vcol - w + 1
		}
	}
	if v.Left < 0 {
		v.Left = 0
	}
}

// Render draws Height lines of exactly Width cells each.
func Render(f Frame) []string {
	th := f.Theme
	if th == nil {
		th = &DefaultTheme
	}
	gw := GutterWidth(f.Buf.LineCount())
	tw := f.Width - gw - f.SideWidth
	if tw < 1 {
		tw = 1
	}
	sel := f.Buf.Selection()
	hasSel := f.Buf.HasSelection() && !f.Passive
	out := make([]string, 0, f.Height)
	var sb strings.Builder
	for row := 0; row < f.Height; row++ {
		sb.Reset()
		ln := f.Top + row
		if f.Rows != nil {
			ln = f.Rows[row]
		}
		part := Part{f.Left, -1}
		if f.Parts != nil {
			part = f.Parts[row]
		}
		goesOn := f.Parts != nil && part.From > 0 // the rest of a line
		if f.SideWidth > 0 {
			side := ""
			if !goesOn {
				side = f.Side(ln)
			}
			sb.WriteString(th.Gutter.SGR() + Fit(side, f.SideWidth) + Reset)
		}
		ruler := -1
		if f.Ruler > 0 {
			ruler = f.Ruler - f.Left
		}
		if ln >= f.Buf.LineCount() {
			sb.WriteString(Reset)
			sb.WriteString(strings.Repeat(" ", gw))
			blank(&sb, 0, tw, ruler, -1, th)
			out = append(out, sb.String())
			continue
		}
		// The cursor's line is tinted from the gutter to the right edge.
		bg := -1
		if row < f.Sticky {
			bg = th.Sticky
		} else if ln == f.Buf.Cursor.Line && !f.Passive && th.CaretRow >= 0 && !f.Buf.HasSelection() {
			bg = th.CaretRow
		}
		// Gutter.
		gs := th.Gutter
		if ln == f.Buf.Cursor.Line && !f.Passive {
			gs = th.GutterCur
		}
		gs.BG = bg
		mark := " "
		ms := gs
		if gm, ok := f.Gutter[ln]; ok && !goesOn {
			mark = string(gm.Char)
			ms = gm.Style
			if ms.BG < 0 {
				ms.BG = bg
			}
		}
		sb.WriteString(ms.SGR())
		sb.WriteString(mark)
		sb.WriteString(gs.SGR())
		num := strconv.Itoa(ln + 1)
		if goesOn {
			num = ""
		}
		sb.WriteString(strings.Repeat(" ", gw-2-len(num)))
		sb.WriteString(num)
		if c, ok := f.Changes[ln]; ok {
			cs := c.Style
			if cs.BG < 0 {
				cs.BG = bg
			}
			sb.WriteString(cs.SGR() + string(c.Char) + Reset)
		} else {
			sb.WriteString(" ")
		}

		var spans []highlight.Span
		if ln < len(f.Spans) {
			spans = f.Spans[ln]
		}
		bs, be := -1, -1
		if f.Block != nil {
			if s, e, ok := f.Block(ln); ok {
				bs, be = s, e
			}
		}
		var inlays []Inlay
		if f.Inlays != nil {
			inlays = f.Inlays(ln)
		}
		var guides []int
		if f.Guides != nil {
			guides = f.Guides(ln)
		}
		// Behind the text: dots for hidden lines, or a note.
		lw, tail, ts, note := tw, "", th.FoldTail, false
		if part.To >= 0 {
			lw = max(1, min(tw, part.To-part.From))
		} else if f.Folded != nil && f.Folded(ln) {
			tail = "⋯ "
		} else if n := f.Notes[ln]; n != "" {
			tail, ts, note = " "+n+" ", th.Note, true
		} else if f.Quiet != nil && row >= f.Sticky {
			if n := f.Quiet(ln); n != "" {
				tail, ts, note = " "+n+" ", Style{FG: th.Unused, BG: bg}, true
			}
		}
		if tail != "" {
			used := max(1, LineWidthIn(f.Buf.Line(ln), f.TabWidth, inlays)-part.From+1)
			if note {
				used++
				// Never over the text; cut off when there is little room.
				if room := tw - used; room < 12 {
					tail = ""
				} else if StringWidth(tail) > room {
					tail = Fit(tail, room)
				}
			}
			if w := StringWidth(tail); tail != "" && tw > 2*w || note && tail != "" {
				lw = max(1, min(used, tw-w))
			} else {
				tail = ""
			}
		}
		renderLine(&sb, lineView{
			line: f.Buf.Line(ln), ln: ln, left: part.From, width: lw, ruler: ruler, tabW: f.TabWidth, spans: spans, marks: f.lineMarks(ln, th),
			carets: f.Carets[ln], hasSel: hasSel, sel: sel, bs: bs, be: be, bg: bg, inlays: inlays, guides: guides,
		}, th)
		if tail != "" {
			sb.WriteString(Reset + ts.SGR() + tail)
			lw += StringWidth(tail)
		}
		blank(&sb, lw, tw, ruler, bg, th)
		sb.WriteString(Reset)
		out = append(out, sb.String())
	}
	return out
}

// blank writes the empty cells from to to of a row, with the ruler.
func blank(sb *strings.Builder, from, to, ruler, bg int, th *Theme) {
	if from >= to {
		return
	}
	st := Style{FG: -1, BG: bg}.SGR()
	sb.WriteString(Reset + st)
	if ruler >= from && ruler < to {
		sb.WriteString(strings.Repeat(" ", ruler-from) + Style{FG: th.Guide, BG: bg}.SGR() + "│" + st)
		from = ruler + 1
	}
	sb.WriteString(strings.Repeat(" ", to-from))
}

// lineMarks are the marks of a line with the extra selections on top.
func (f *Frame) lineMarks(ln int, th *Theme) []Mark {
	marks := f.Marks[ln]
	for _, r := range f.Ranges {
		if ln < r.Start.Line || ln > r.End.Line || r.Empty() {
			continue
		}
		k := Mark{Start: 0, End: f.Buf.LineLen(ln), BG: th.Selection}
		if ln == r.Start.Line {
			k.Start = r.Start.Col
		}
		if ln == r.End.Line {
			k.End = r.End.Col
		}
		marks = append(marks[:len(marks):len(marks)], k)
	}
	return marks
}

// lineView is what renderLine needs to know about a line.
type lineView struct {
	line            []rune
	ln, left, width int
	ruler           int // cell of the ruler, -1 for none
	tabW            int
	spans           []highlight.Span
	marks           []Mark
	carets          []int
	hasSel          bool
	sel             buffer.Range
	bs, be          int // column selection
	bg              int
	inlays          []Inlay
	guides          []int
}

func renderLine(sb *strings.Builder, lv lineView, th *Theme) {
	line, ln, left, width, tabW := lv.line, lv.ln, lv.left, lv.width, lv.tabW
	spans, marks, carets, hasSel, sel := lv.spans, lv.marks, lv.carets, lv.hasSel, lv.sel
	bs, be, bg := lv.bs, lv.be, lv.bg
	vc := 0  // visual column within the line
	out := 0 // cells written
	si := 0
	var cur Style
	first := true
	emit := func(st Style, s string, w int) {
		if first || st != cur {
			sb.WriteString(st.SGR())
			cur = st
			first = false
		}
		sb.WriteString(s)
		out += w
	}
	skip := 0 // characters before this one are replaced by an inlay
	inlay := func(i int) {
		for _, n := range lv.inlays {
			if n.Col != i || i < skip {
				continue
			}
			skip = max(skip, n.End)
			st := n.Style
			if st.BG < 0 {
				st.BG = bg
			}
			for _, r := range n.Text {
				w := RuneWidth(r, vc, tabW)
				if vc >= left && out+w <= width {
					emit(st, string(r), w)
				}
				vc += w
			}
		}
	}
	for i, r := range line {
		if out >= width {
			break
		}
		if inlay(i); i < skip {
			continue
		}
		if out >= width {
			break
		}
		rw := RuneWidth(r, vc, tabW)
		st := th.Text
		for si < len(spans) && spans[si].End <= i {
			si++
		}
		if si < len(spans) && spans[si].Start <= i {
			if s, ok := th.Syntax[spans[si].Class]; ok {
				st = s
			}
		}
		if st.BG < 0 {
			st.BG = bg
		}
		for _, m := range marks {
			if i >= m.Start && i < m.End {
				if m.BG >= 0 {
					st.BG = m.BG
				}
				st.Underline = st.Underline || m.Underline
				st.Curly = st.Curly || m.Curly
				if m.UL > 0 {
					st.UL = m.UL
				}
				if m.FG > 0 {
					st.FG = m.FG
				}
				if m.Unused {
					st.FG = th.Unused
				}
				st.Strike = st.Strike || m.Strike
			}
		}
		if hasSel && inSel(sel, ln, i) {
			st.BG = th.Selection
		}
		if i >= bs && i < be {
			st.BG = th.Selection
		} else if i == bs && bs == be {
			st.Reverse = true
		}
		if slices.Contains(carets, i) {
			st.Reverse = true
		}
		if vc+rw <= left {
			vc += rw
			continue
		}
		glyph := string(r)
		switch {
		case r == '\t':
			glyph = strings.Repeat(" ", rw)
		case r < 0x20 || r == 0x7f:
			glyph = "?"
		case rw == 0:
			glyph = ""
		}
		if (r == ' ' || r == '\t') && vc >= left && slices.Contains(lv.guides, vc) {
			if st.FG = th.Guide; st.Reverse {
				st.FG = -1
			} else if r == '\t' {
				glyph = "│" + glyph[1:]
			} else {
				glyph = "│"
			}
		}
		if vc < left { // wide char cut by the left edge
			glyph = strings.Repeat(" ", vc+rw-left)
			rw = vc + rw - left
		}
		if out+rw > width { // does not fit at the right edge
			emit(st, strings.Repeat(" ", width-out), width-out)
			break
		}
		vc += RuneWidth(r, vc, tabW)
		emit(st, glyph, rw)
	}
	if out < width {
		inlay(len(line))
	}
	if out < width && vc >= left && ((bs == len(line) && bs == be) || slices.Contains(carets, len(line))) { // caret at the line end
		st := th.Text
		st.BG = bg
		st.Reverse = true
		emit(st, " ", 1)
	}
	// Selection that covers the line break.
	if out < width && hasSel && ln >= sel.Start.Line && ln < sel.End.Line {
		st := th.Text
		st.BG = th.Selection
		emit(st, " ", 1)
	}
	if out < width {
		sb.WriteString(Reset)
		if bg >= 0 {
			sb.WriteString(Style{FG: -1, BG: bg}.SGR())
		}
		for ; out < width; out++ {
			// Guides go on through lines with less white space.
			if c := left + out; len(line) == 0 && slices.Contains(lv.guides, c) || out == lv.ruler {
				sb.WriteString(Style{FG: th.Guide, BG: bg}.SGR() + "│" + Style{FG: -1, BG: bg}.SGR())
				continue
			}
			sb.WriteByte(' ')
		}
	}
}

func inSel(sel buffer.Range, line, col int) bool {
	p := buffer.Pos{Line: line, Col: col}
	return !p.Less(sel.Start) && p.Less(sel.End)
}
