package lsp

import (
	"sort"
	"strings"
)

// SnippetStop is a place to fill in, in rune offsets of the plain text.
type SnippetStop struct{ N, Start, End int }

// ParseSnippet splits a snippet (LSP / TextMate syntax) into plain text and
// its stops in the order they are visited, $0 last. A number that occurs
// again is only visited once. Variables give their default text.
func ParseSnippet(s string) (string, []SnippetStop) {
	p := &snippetParser{in: []rune(s)}
	p.parse(false)
	seen := map[int]bool{}
	var stops []SnippetStop
	for _, st := range p.stops {
		if !seen[st.N] {
			seen[st.N] = true
			stops = append(stops, st)
		}
	}
	key := func(n int) int {
		if n == 0 {
			return 1 << 30
		}
		return n
	}
	sort.SliceStable(stops, func(i, j int) bool { return key(stops[i].N) < key(stops[j].N) })
	return string(p.out), stops
}

type snippetParser struct {
	in    []rune
	i     int
	out   []rune
	stops []SnippetStop
}

func (p *snippetParser) peek(ahead int) rune {
	if p.i+ahead < len(p.in) {
		return p.in[p.i+ahead]
	}
	return 0
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }
func isName(r rune) bool {
	return r == '_' || isDigit(r) || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

// parse reads up to the end, or to the closing brace of a placeholder.
func (p *snippetParser) parse(nested bool) {
	for p.i < len(p.in) {
		r := p.in[p.i]
		switch {
		case r == '\\' && strings.ContainsRune(`\$}`, p.peek(1)) && p.peek(1) != 0:
			p.out = append(p.out, p.peek(1))
			p.i += 2
		case r == '}' && nested:
			return
		case r == '$' && (p.peek(1) == '{' || isName(p.peek(1))):
			p.i++
			p.stop()
		default:
			p.out = append(p.out, r)
			p.i++
		}
	}
}

// stop reads what follows a "$".
func (p *snippetParser) stop() {
	braces := p.peek(0) == '{'
	if braces {
		p.i++
	}
	numbered, n, start := isDigit(p.peek(0)), 0, len(p.out)
	for isName(p.peek(0)) && (!numbered || isDigit(p.peek(0))) {
		n = n*10 + int(p.peek(0)-'0')
		p.i++
	}
	if braces {
		switch p.peek(0) {
		case ':':
			p.i++
			p.parse(true)
		case '|': // the first choice
			p.i++
			first := true
			for p.i < len(p.in) && p.in[p.i] != '|' {
				if p.in[p.i] == ',' {
					first = false
				} else if first {
					p.out = append(p.out, p.in[p.i])
				}
				p.i++
			}
		}
		for p.i < len(p.in) && p.in[p.i] != '}' { // also skips transforms
			p.i++
		}
		p.i++
	}
	if numbered {
		p.stops = append(p.stops, SnippetStop{n, start, len(p.out)})
	}
}
