// Package diff computes line diffs (Myers' O(ND) algorithm) for the
// "show diff" views and the replace-in-files preview.
package diff

import (
	"fmt"
	"strings"
)

// Op is a diff operation.
type Op byte

const (
	Equal  Op = ' '
	Insert Op = '+'
	Delete Op = '-'
)

// Line is one line of a diff.
type Line struct {
	Op   Op
	Text string
	A, B int // 1-based line numbers in a and b (0 when absent)
}

// Lines diffs two texts line by line.
func Lines(a, b string) []Line {
	al := splitLines(a)
	bl := splitLines(b)
	// Equal lines at both ends need no search.
	p := 0
	for p < len(al) && p < len(bl) && al[p] == bl[p] {
		p++
	}
	q := 0
	for q < len(al)-p && q < len(bl)-p && al[len(al)-1-q] == bl[len(bl)-1-q] {
		q++
	}
	out := make([]Line, 0, len(bl)+8)
	for i := 0; i < p; i++ {
		out = append(out, Line{Op: Equal, Text: al[i], A: i + 1, B: i + 1})
	}
	for _, l := range diff(al[p:len(al)-q], bl[p:len(bl)-q]) {
		if l.A > 0 {
			l.A += p
		}
		if l.B > 0 {
			l.B += p
		}
		out = append(out, l)
	}
	for i := q; i > 0; i-- {
		out = append(out, Line{Op: Equal, Text: al[len(al)-i], A: len(al) - i + 1, B: len(bl) - i + 1})
	}
	return out
}

// maxChanges bounds time and memory, which grow with its square. Texts that
// differ more are shown as one replaced block.
const maxChanges = 2000

func replaced(a, b []string) []Line {
	out := make([]Line, 0, len(a)+len(b))
	for i, t := range a {
		out = append(out, Line{Op: Delete, Text: t, A: i + 1})
	}
	for i, t := range b {
		out = append(out, Line{Op: Insert, Text: t, B: i + 1})
	}
	return out
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func diff(a, b []string) []Line {
	n, m := len(a), len(b)
	limit := n + m
	if limit == 0 {
		return nil
	}
	v := make([]int, 2*limit+2)
	var trace [][]int
	off := limit + 1
	found := false
	for d := 0; d <= limit && !found; d++ {
		if d > maxChanges {
			return replaced(a, b)
		}
		// Only diagonals -d-1 to d+1 are read again.
		trace = append(trace, append([]int(nil), v[off-d-1:min(off+d+2, len(v))]...))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				found = true
				break
			}
		}
	}
	trace = append(trace, v)
	// Backtrack.
	var out []Line
	x, y := n, m
	for d := len(trace) - 2; d >= 0 && (x > 0 || y > 0); d-- {
		vv := trace[d]
		off := d + 1
		k := x - y
		var pk int
		if k == -d || (k != d && vv[off+k-1] < vv[off+k+1]) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := vv[off+pk]
		py := px - pk
		for x > px && y > py {
			x--
			y--
			out = append(out, Line{Op: Equal, Text: a[x], A: x + 1, B: y + 1})
		}
		if d == 0 {
			break
		}
		if x == px {
			y--
			out = append(out, Line{Op: Insert, Text: b[y], B: y + 1})
		} else {
			x--
			out = append(out, Line{Op: Delete, Text: a[x], A: x + 1})
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		out = append(out, Line{Op: Equal, Text: a[x], A: x + 1, B: y + 1})
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// Hunks keeps only changed lines plus ctx lines of context around them.
// A separator Line with Op 0 marks skipped regions.
func Hunks(lines []Line, ctx int) []Line {
	keep := make([]bool, len(lines))
	for i, l := range lines {
		if l.Op != Equal {
			for j := max(0, i-ctx); j <= min(len(lines)-1, i+ctx); j++ {
				keep[j] = true
			}
		}
	}
	var out []Line
	skipped := false
	for i, l := range lines {
		if !keep[i] {
			skipped = true
			continue
		}
		if skipped && len(out) > 0 {
			out = append(out, Line{Op: 0, Text: "…"})
		}
		skipped = false
		out = append(out, l)
	}
	return out
}

// Unified renders lines as "+text" / "-text" / " text".
func Unified(lines []Line) string {
	var sb strings.Builder
	for _, l := range lines {
		if l.Op == 0 {
			sb.WriteString("@@\n")
			continue
		}
		fmt.Fprintf(&sb, "%c%s\n", l.Op, l.Text)
	}
	return sb.String()
}
