package view

// Inlay is text drawn inside a line that is not in the file: a hint, a
// colour sample, or (End > Col) something shown instead of the characters
// Col to End. The cursor at Col stands before it.
type Inlay struct {
	Col, End int
	Text     string
	Style    Style
}

func (n Inlay) width() int { return StringWidth(n.Text) }

// VisualColIn is VisualCol for a line with inlays (sorted by Col).
func VisualColIn(line []rune, runeCol, tabWidth int, ins []Inlay) int {
	if len(ins) == 0 {
		return VisualCol(line, runeCol, tabWidth)
	}
	vc, skip := 0, 0
	for i := 0; i < runeCol && i <= len(line); i++ {
		for _, n := range ins {
			if n.Col == i && i >= skip {
				vc += n.width()
				skip = max(skip, n.End)
			}
		}
		if i < len(line) && i >= skip {
			vc += RuneWidth(line[i], vc, tabWidth)
		}
	}
	return vc
}

// LineWidthIn is the width of a whole line with its inlays.
func LineWidthIn(line []rune, tabWidth int, ins []Inlay) int {
	return VisualColIn(line, len(line)+1, tabWidth, ins)
}

// RuneColAtIn is RuneColAt for a line with inlays. A cell of an inlay
// belongs to the character after it, or the first one it replaces.
func RuneColAtIn(line []rune, vc, tabWidth int, ins []Inlay) int {
	if len(ins) == 0 {
		return RuneColAt(line, vc, tabWidth)
	}
	c, skip := 0, 0
	for i := 0; i <= len(line); i++ {
		for _, n := range ins {
			if n.Col == i && i >= skip {
				c += n.width()
				skip = max(skip, n.End)
				if c > vc {
					return i
				}
			}
		}
		if i < len(line) && i >= skip {
			c += RuneWidth(line[i], c, tabWidth)
			if c > vc {
				return i
			}
		}
	}
	return len(line)
}
