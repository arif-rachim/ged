package view

// Wrap splits a line into rows of at most width cells, after white space
// where that is possible, and returns the visual column where each starts.
// A space may stick out one cell.
func Wrap(line []rune, tabWidth, width int, ins []Inlay) []int {
	starts := []int{0}
	if width < 1 {
		return starts
	}
	vc, start := 0, 0
	brk := 0      // where the row can end
	text := false // past the indentation, which stays with the text
	put := func(r rune) {
		w := RuneWidth(r, vc, tabWidth)
		limit := width
		if r == ' ' {
			limit++
		}
		for vc+w-start > limit && vc > start {
			if brk > start {
				start = brk
			} else {
				start = vc
			}
			starts = append(starts, start)
		}
		vc += w
		if r != ' ' && r != '\t' {
			text = true
		} else if text {
			brk = vc
		}
	}
	skip := 0
	for i := 0; i <= len(line); i++ {
		for _, n := range ins {
			if n.Col == i && i >= skip {
				for _, r := range n.Text {
					put(r)
				}
				skip = max(skip, n.End)
			}
		}
		if i < len(line) && i >= skip {
			put(line[i])
		}
	}
	return starts
}
