// Package symbols holds the fuzzy matcher, the fallback tag scanners and
// the project symbol index used by Search Everywhere.
package symbols

import (
	"strings"
	"unicode"
)

// Match tiers, best first.
const (
	TierNone = iota
	TierFuzzy
	TierHump
	TierPrefix
	TierExact
)

// Result of matching a query against a candidate.
type MatchResult struct {
	Tier      int
	Score     int   // higher is better; tier dominates
	Positions []int // rune indexes of matched characters in the candidate
}

func isSep(r rune) bool {
	return r == '_' || r == '-' || r == '.' || r == '/' || r == ' ' || r == '\\' || r == ':'
}

// wordStarts marks the rune indexes that start a "word": the first
// character, an upper-case letter after a lower-case one, the start of an
// upper-case run's last letter before lower case (HTTPServer -> S), and any
// character after a separator or a digit/letter boundary.
func wordStarts(c []rune) []bool {
	ws := make([]bool, len(c))
	for i, r := range c {
		switch {
		case i == 0:
			ws[i] = !isSep(r)
		case isSep(r):
		case isSep(c[i-1]):
			ws[i] = true
		case unicode.IsUpper(r) && unicode.IsLower(c[i-1]):
			ws[i] = true
		case unicode.IsUpper(r) && i+1 < len(c) && unicode.IsLower(c[i+1]) && unicode.IsUpper(c[i-1]):
			ws[i] = true
		case unicode.IsDigit(r) != unicode.IsDigit(c[i-1]) && unicode.IsLetter(c[i-1]):
			ws[i] = true
		}
	}
	return ws
}

func lower(r []rune) []rune {
	out := make([]rune, len(r))
	for i, x := range r {
		out[i] = unicode.ToLower(x)
	}
	return out
}

// Match matches query against candidate (case-insensitive).
func Match(query, candidate string) MatchResult {
	q := []rune(query)
	c := []rune(candidate)
	if len(q) == 0 {
		return MatchResult{Tier: TierFuzzy, Score: TierFuzzy * 10000}
	}
	lq, lc := lower(q), lower(c)
	if string(lq) == string(lc) {
		return MatchResult{Tier: TierExact, Score: TierExact*10000 + 500, Positions: seqPos(0, len(c))}
	}
	if len(lq) <= len(lc) && string(lc[:len(lq)]) == string(lq) {
		bonus := 0
		if string(c[:len(q)]) == string(q) {
			bonus = 50 // exact case
		}
		return MatchResult{Tier: TierPrefix, Score: TierPrefix*10000 + 500 - (len(c)-len(q))*2 + bonus, Positions: seqPos(0, len(q))}
	}
	// Separators in the query are optional: "get_ub" == "getub".
	var qs []rune
	for _, r := range lq {
		if !isSep(r) {
			qs = append(qs, r)
		}
	}
	if len(qs) == 0 {
		return MatchResult{}
	}
	ws := wordStarts(c)
	if pos := humpMatch(qs, lc, ws); pos != nil {
		return MatchResult{Tier: TierHump, Score: TierHump*10000 + 500 - (len(c) - len(qs)) - gaps(pos), Positions: pos}
	}
	if pos := fuzzyMatch(qs, lc, ws); pos != nil {
		return MatchResult{Tier: TierFuzzy, Score: TierFuzzy*10000 + 500 - gaps(pos)*3 - len(c), Positions: pos}
	}
	return MatchResult{}
}

func seqPos(a, b int) []int {
	out := make([]int, 0, b-a)
	for i := a; i < b; i++ {
		out = append(out, i)
	}
	return out
}

func gaps(pos []int) int {
	g := 0
	for i := 1; i < len(pos); i++ {
		g += pos[i] - pos[i-1] - 1
	}
	if len(pos) > 0 {
		g += pos[0]
	}
	return g
}

// humpMatch: the first query char must match a word start; each next char
// either continues contiguously or jumps to a later word start.
func humpMatch(q, c []rune, ws []bool) []int {
	pos := make([]int, 0, len(q))
	var rec func(qi, ci int, contiguousOK bool) bool
	steps := 0
	rec = func(qi, ci int, contiguousOK bool) bool {
		steps++
		if steps > 5000 {
			return false
		}
		if qi == len(q) {
			return true
		}
		// Continue the current word.
		if contiguousOK && ci < len(c) && c[ci] == q[qi] {
			pos = append(pos, ci)
			if rec(qi+1, ci+1, true) {
				return true
			}
			pos = pos[:len(pos)-1]
		}
		// Jump to a later word start.
		for j := ci; j < len(c); j++ {
			if ws[j] && c[j] == q[qi] && (j != ci || !contiguousOK) {
				pos = append(pos, j)
				if rec(qi+1, j+1, true) {
					return true
				}
				pos = pos[:len(pos)-1]
			}
		}
		return false
	}
	if rec(0, 0, false) {
		return pos
	}
	return nil
}

// fuzzyMatch is a subsequence match preferring word starts.
func fuzzyMatch(q, c []rune, ws []bool) []int {
	pos := make([]int, 0, len(q))
	ci := 0
	for _, r := range q {
		found := -1
		// Prefer the next word start with this char, if any before a plain hit
		// would leave us stranded; keep it simple: first occurrence.
		for j := ci; j < len(c); j++ {
			if c[j] == r {
				found = j
				break
			}
		}
		if found < 0 {
			return nil
		}
		pos = append(pos, found)
		ci = found + 1
	}
	_ = ws
	return pos
}

// MatchQualified matches "Container.name" style queries: "US.find" matches
// name "findAll" in container "UserService". Without a dot it matches the
// name only. Positions refer to the name.
func MatchQualified(query, name, container string) MatchResult {
	i := strings.LastIndex(query, ".")
	if i <= 0 || i == len(query)-1 {
		return Match(strings.TrimSuffix(query, "."), name)
	}
	cq, nq := query[:i], query[i+1:]
	cm := Match(cq, container)
	if cm.Tier == TierNone {
		return MatchResult{}
	}
	nm := Match(nq, name)
	if nm.Tier == TierNone {
		return MatchResult{}
	}
	tier := min(cm.Tier, nm.Tier)
	return MatchResult{Tier: tier, Score: tier*10000 + (nm.Score%10000+cm.Score%10000)/2, Positions: nm.Positions}
}
