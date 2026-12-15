// Package search implements in-file find/replace and project-wide search
// and replace.
package search

import (
	"regexp"
	"strings"
)

// Options control matching.
type Options struct {
	CaseSensitive bool
	Regex         bool
	WholeWord     bool
}

// Compile turns a query into a regexp honouring the options.
func Compile(query string, o Options) (*regexp.Regexp, error) {
	pat := query
	if !o.Regex {
		pat = regexp.QuoteMeta(query)
	}
	if o.WholeWord {
		pat = `\b(?:` + pat + `)\b`
	}
	if !o.CaseSensitive {
		pat = "(?i)" + pat
	}
	return regexp.Compile("(?m)" + pat)
}

// Match is a byte range in a text.
type Match struct{ Start, End int }

// FindAll returns all non-empty matches of query in text.
func FindAll(text, query string, o Options) ([]Match, error) {
	if query == "" {
		return nil, nil
	}
	re, err := Compile(query, o)
	if err != nil {
		return nil, err
	}
	var out []Match
	for _, loc := range re.FindAllStringIndex(text, -1) {
		if loc[1] > loc[0] {
			out = append(out, Match{loc[0], loc[1]})
		}
	}
	return out, nil
}

// Expand returns the replacement for one match: with Regex, $1-style
// groups are expanded.
func Expand(re *regexp.Regexp, text string, m Match, repl string, o Options) string {
	if !o.Regex {
		return repl
	}
	sub := re.FindStringSubmatchIndex(text[m.Start:m.End])
	if sub == nil {
		return repl
	}
	return string(re.ExpandString(nil, repl, text[m.Start:m.End], sub))
}

// ReplaceAll replaces every match in text and returns the result and count.
func ReplaceAll(text, query, repl string, o Options) (string, int, error) {
	re, err := Compile(query, o)
	if err != nil {
		return text, 0, err
	}
	n := 0
	var out string
	if o.Regex {
		out = re.ReplaceAllStringFunc(text, func(s string) string {
			n++
			return re.ReplaceAllString(s, repl)
		})
	} else {
		out = re.ReplaceAllStringFunc(text, func(string) string { n++; return repl })
	}
	return out, n, nil
}

// LineIndex maps byte offsets to (line, rune column).
type LineIndex struct {
	text   string
	starts []int
}

// NewLineIndex indexes text.
func NewLineIndex(text string) *LineIndex {
	starts := []int{0}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return &LineIndex{text: text, starts: starts}
}

// Pos converts a byte offset to a zero-based line and rune column.
func (li *LineIndex) Pos(off int) (int, int) {
	lo, hi := 0, len(li.starts)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if li.starts[mid] <= off {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo, len([]rune(li.text[li.starts[lo]:off]))
}

// Line returns line i without the newline.
func (li *LineIndex) Line(i int) string {
	s := li.starts[i]
	e := len(li.text)
	if i+1 < len(li.starts) {
		e = li.starts[i+1] - 1
	}
	return strings.TrimSuffix(li.text[s:e], "\r")
}
