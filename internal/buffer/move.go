package buffer

import "unicode"

func class(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return 0
	case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
		return 1
	default:
		return 2
	}
}

// Left returns the position one character to the left, wrapping lines.
func (b *Buffer) Left(p Pos) Pos {
	if p.Col > 0 {
		return Pos{p.Line, p.Col - 1}
	}
	if p.Line > 0 {
		return Pos{p.Line - 1, b.LineLen(p.Line - 1)}
	}
	return p
}

// Right returns the position one character to the right, wrapping lines.
func (b *Buffer) Right(p Pos) Pos {
	if p.Col < b.LineLen(p.Line) {
		return Pos{p.Line, p.Col + 1}
	}
	if p.Line < b.LineCount()-1 {
		return Pos{p.Line + 1, 0}
	}
	return p
}

// WordLeft returns the start of the word before p (Ctrl+Left).
func (b *Buffer) WordLeft(p Pos) Pos {
	if p.Col == 0 {
		return b.Left(p)
	}
	line := b.Line(p.Line)
	c := p.Col
	for c > 0 && class(line[c-1]) == 0 {
		c--
	}
	if c == 0 {
		return Pos{p.Line, 0}
	}
	k := class(line[c-1])
	for c > 0 && class(line[c-1]) == k {
		c--
	}
	return Pos{p.Line, c}
}

// WordRight returns the end of the word after p (Ctrl+Right).
func (b *Buffer) WordRight(p Pos) Pos {
	line := b.Line(p.Line)
	if p.Col >= len(line) {
		return b.Right(p)
	}
	c := p.Col
	for c < len(line) && class(line[c]) == 0 {
		c++
	}
	if c == len(line) {
		return Pos{p.Line, c}
	}
	k := class(line[c])
	for c < len(line) && class(line[c]) == k {
		c++
	}
	return Pos{p.Line, c}
}

// SmartHome toggles between the first non-blank character and column 0.
func (b *Buffer) SmartHome(p Pos) Pos {
	line := b.Line(p.Line)
	ind := 0
	for ind < len(line) && (line[ind] == ' ' || line[ind] == '\t') {
		ind++
	}
	if p.Col == ind {
		return Pos{p.Line, 0}
	}
	return Pos{p.Line, ind}
}

// WordAt returns the range of the identifier under p (empty when none).
func (b *Buffer) WordAt(p Pos) Range {
	line := b.Line(p.Line)
	s, e := p.Col, p.Col
	for s > 0 && class(line[s-1]) == 1 {
		s--
	}
	for e < len(line) && class(line[e]) == 1 {
		e++
	}
	return Range{Pos{p.Line, s}, Pos{p.Line, e}}
}

// LeadingWhitespace returns the indentation of line i.
func (b *Buffer) LeadingWhitespace(i int) string {
	line := b.Line(i)
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	return string(line[:n])
}
