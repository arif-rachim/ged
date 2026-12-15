package lsp

import (
	"unicode/utf8"
)

// Encoding is the unit of LSP Position.character.
type Encoding string

const (
	UTF8  Encoding = "utf-8"
	UTF16 Encoding = "utf-16"
	UTF32 Encoding = "utf-32"
)

// runeUnits returns how many code units r takes in enc.
func runeUnits(r rune, enc Encoding) int {
	switch enc {
	case UTF8:
		return utf8.RuneLen(r)
	case UTF32:
		return 1
	default:
		if r >= 0x10000 {
			return 2
		}
		return 1
	}
}

// UnitLen returns the length of s in code units of enc.
func UnitLen(s string, enc Encoding) int {
	n := 0
	for _, r := range s {
		n += runeUnits(r, enc)
	}
	return n
}

// ToLSPChar converts a rune column on line to an LSP character offset.
func ToLSPChar(line []rune, col int, enc Encoding) int {
	if col > len(line) {
		col = len(line)
	}
	n := 0
	for _, r := range line[:col] {
		n += runeUnits(r, enc)
	}
	return n
}

// FromLSPChar converts an LSP character offset to a rune column. An
// offset inside a surrogate pair or multi-byte sequence rounds down;
// offsets past the end clamp to the line length.
func FromLSPChar(line []rune, char int, enc Encoding) int {
	n := 0
	for i, r := range line {
		u := runeUnits(r, enc)
		if n+u > char {
			return i
		}
		n += u
	}
	return len(line)
}
