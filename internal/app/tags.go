package app

import (
	"strings"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lang"
)

// Renaming one tag of a pair renames the other: while the cursor is in the
// name of <div>, typing changes </div> too.

// tag is the name in a tag of HTML, XML or JSX; empty for <> and </>.
type tag struct {
	name  buffer.Range
	text  string
	close bool
	pair  int // index of the other one, -1 for none
}

func hasTags(l *lang.Language) bool {
	return l == lang.HTML || l == lang.XML || l == lang.JSX || l == lang.TSX || l == lang.JavaScript
}

func isTagRune(r rune) bool { return isWordRune(r) || r == '-' || r == ':' || r == '.' }

// scanTags finds the tags of a text and pairs them up. Comments, attribute
// values and code in braces inside tags are skipped.
func scanTags(line func(int) []rune, n int, skip func(buffer.Pos) bool) []tag {
	var tags []tag
	var open []int
	inTag, depth := false, 0 // between the name and ">"; braces in there
	var quote rune
	comment := false
	for l := 0; l < n; l++ {
		rs := line(l)
		for i := 0; i < len(rs); i++ {
			r := rs[i]
			has := func(s string) bool { return strings.HasPrefix(string(rs[i:min(len(rs), i+4)]), s) }
			switch {
			case comment:
				if has("-->") {
					comment, i = false, i+2
				}
			case inTag && quote != 0:
				if r == quote {
					quote = 0
				}
			case inTag:
				switch {
				case r == '"' || r == '\'' || r == '`':
					quote = r
				case r == '{':
					depth++
				case r == '}':
					depth--
				case r == '>' && depth <= 0:
					inTag = false
					if i > 0 && rs[i-1] == '/' && len(open) > 0 { // <br/>
						open = open[:len(open)-1]
					}
				}
			case has("<!--"):
				comment, i = true, i+3
			case r == '<':
				s := i + 1
				closing := s < len(rs) && rs[s] == '/'
				if closing {
					s++
				}
				e := s
				for e < len(rs) && isTagRune(rs[e]) {
					e++
				}
				if e == s && (e >= len(rs) || rs[e] != '>') || e > s && rs[s] >= '0' && rs[s] <= '9' || skip(buffer.Pos{Line: l, Col: i}) {
					continue
				}
				t := tag{name: buffer.Range{Start: buffer.Pos{Line: l, Col: s}, End: buffer.Pos{Line: l, Col: e}}, text: string(rs[s:e]), close: closing, pair: -1}
				k := len(tags)
				if closing {
					for j := len(open) - 1; j >= 0; j-- {
						if tags[open[j]].text == t.text {
							t.pair, tags[open[j]].pair = open[j], k
							open = open[:j]
							break
						}
					}
				} else {
					open = append(open, k)
					inTag, depth, quote = true, 0, 0
				}
				tags = append(tags, t)
				i = e - 1
			}
		}
	}
	return tags
}

// tagPairAt returns the name at the cursor when it is in a tag that has a
// partner, and the partner's name.
func (d *Document) tagPairAt(p buffer.Pos) (here, there buffer.Range, ok bool) {
	if !hasTags(d.Lang) || d.Buf.LineCount() > syncHighlightLines {
		return
	}
	// Most keystrokes are nowhere near a tag.
	line := d.Buf.Line(p.Line)
	s := p.Col
	for s > 0 && isTagRune(line[s-1]) {
		s--
	}
	if s == 0 || line[s-1] != '<' && (line[s-1] != '/' || s < 2 || line[s-2] != '<') {
		return
	}
	skip := func(q buffer.Pos) bool { return d.Lang != lang.HTML && d.Lang != lang.XML && d.inText(q) }
	tags := scanTags(d.Buf.Line, d.Buf.LineCount(), skip)
	for _, t := range tags {
		if t.name.Start == (buffer.Pos{Line: p.Line, Col: s}) && t.pair >= 0 && !t.name.End.Less(p) {
			return t.name, tags[t.pair].name, true
		}
	}
	return
}

// withTagPair runs an edit at the cursor and repeats it in the other tag of
// the pair.
func (m *Model) withTagPair(edit func()) {
	d := m.doc()
	b := d.Buf
	if b.HasSelection() && b.Selection().Start.Line != b.Selection().End.Line || d.ReadOnly || d.blockSel() != nil || len(d.carets()) > 0 {
		edit()
		return
	}
	here, there, ok := d.tagPairAt(b.Cursor)
	if sel := b.Selection(); ok && (sel.Start.Less(here.Start) || here.End.Less(sel.End)) {
		ok = false
	}
	if !ok {
		edit()
		return
	}
	version, lines := b.Version(), b.LineCount()
	rest := b.LineLen(here.Start.Line) - here.End.Col // what follows the name
	edit()
	end := b.LineLen(here.Start.Line) - rest
	if b.Version() == version || b.LineCount() != lines || end < here.Start.Col {
		return
	}
	name := b.Line(here.Start.Line)[here.Start.Col:end]
	for _, r := range name {
		if !isTagRune(r) {
			return // the name ended: an attribute starts
		}
	}
	if there.Start.Line == here.Start.Line && here.Start.Less(there.Start) {
		d := end - here.End.Col
		there.Start.Col += d
		there.End.Col += d
	}
	cur := b.Cursor
	after := b.Replace(there, string(name))
	if there.Start.Line == cur.Line && there.Start.Less(cur) {
		cur.Col += after.Col - there.End.Col
	}
	b.SetCursor(cur, false)
}
