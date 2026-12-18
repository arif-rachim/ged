package app

import (
	"github.com/arif-rachim/ged/internal/highlight"
	"github.com/arif-rachim/ged/internal/view"
)

// Rainbow brackets: a pair has the same colour, the pair inside it another.

type rainbow struct {
	version, spans int
	depth          []int // open brackets before each line
}

// brackets calls fn for the brackets of a line that are code.
func (d *Document) brackets(line int, fn func(col int, open bool)) {
	var spans []highlight.Span
	if line < len(d.spans) {
		spans = d.spans[line]
	}
	k := 0
	for i, r := range d.Buf.Line(line) {
		if _, ok := bracketPair[r]; !ok {
			continue
		}
		for k < len(spans) && spans[k].End <= i {
			k++
		}
		if k < len(spans) && spans[k].Start <= i && (spans[k].Class == highlight.String || spans[k].Class == highlight.Comment) {
			continue
		}
		fn(i, isOpener(r))
	}
}

// rainbowMarks colours the brackets of lines.
func (m *Model) rainbowMarks(d *Document, lines []int, out map[int][]view.Mark) {
	n := d.Buf.LineCount()
	colors := m.theme.Rainbow
	if !m.cfg.RainbowBrackets || len(colors) == 0 || !bracketLang(d) || n > insightMaxLines || len(d.spans) == 0 {
		return
	}
	r := &d.rainbow
	if len(r.depth) != n || r.version != d.Buf.Version() || r.spans != d.spanVersion {
		*r = rainbow{d.Buf.Version(), d.spanVersion, make([]int, n)}
		depth := 0
		for l := range r.depth {
			r.depth[l] = depth
			d.brackets(l, func(_ int, open bool) {
				if open {
					depth++
				} else {
					depth = max(0, depth-1)
				}
			})
		}
	}
	done := map[int]bool{}
	for _, l := range lines {
		if l >= n || done[l] {
			continue
		}
		done[l] = true
		depth := r.depth[l]
		var marks []view.Mark
		d.brackets(l, func(col int, open bool) {
			if !open {
				depth = max(0, depth-1)
			}
			marks = append(marks, view.Mark{Start: col, End: col + 1, BG: -1, FG: colors[depth%len(colors)]})
			if open {
				depth++
			}
		})
		out[l] = append(marks, out[l]...) // below the marks of problems and search
	}
}

func bracketLang(d *Document) bool {
	switch d.Lang.ID {
	case "json", "jsonc", "css", "scss":
		return true
	}
	return isCode(d.Lang)
}
