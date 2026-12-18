// Package highlight turns source text into styled spans. The Highlighter
// interface hides chroma so tree-sitter can replace it later.
package highlight

import (
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// Class is a token category that the view maps to a colour.
type Class uint8

const (
	Plain Class = iota
	Keyword
	String
	Comment
	Number
	Function
	Type
	Operator
	Punct
	Builtin
	Constant
	Tag
	Attribute
	Heading
	Emphasis
	Error
	// Only language servers can tell these.
	Parameter
	Property
	TypeParam
	Namespace
)

// Span is a styled run within one line, in rune columns [Start, End).
type Span struct {
	Start, End int
	Class      Class
}

// Highlighter tokenizes a whole document into per-line spans.
type Highlighter interface {
	Highlight(text string) [][]Span
}

// Chroma implements Highlighter with a chroma lexer.
type Chroma struct {
	lexer chroma.Lexer
}

// New returns a highlighter for the chroma lexer name, or nil when the
// language has no lexer.
func New(lexerName string) Highlighter {
	if lexerName == "" || lexerName == "plaintext" {
		return nil
	}
	l := lexers.Get(lexerName)
	if l == nil {
		return nil
	}
	return &Chroma{lexer: chroma.Coalesce(l)}
}

// Highlight implements Highlighter.
func (c *Chroma) Highlight(text string) [][]Span {
	out := make([][]Span, strings.Count(text, "\n")+1)
	it, err := c.lexer.Tokenise(&chroma.TokeniseOptions{State: "root", EnsureLF: false}, text)
	if err != nil {
		return out
	}
	line, col := 0, 0
	for tok := it(); tok != chroma.EOF; tok = it() {
		cls := classify(tok.Type)
		v := tok.Value
		for v != "" {
			i := strings.IndexByte(v, '\n')
			seg := v
			if i >= 0 {
				seg = v[:i]
			}
			n := utf8.RuneCountInString(seg)
			if n > 0 && cls != Plain && line < len(out) {
				out[line] = appendSpan(out[line], Span{col, col + n, cls})
			}
			col += n
			if i < 0 {
				break
			}
			line++
			col = 0
			v = v[i+1:]
		}
	}
	return out
}

func appendSpan(s []Span, sp Span) []Span {
	if n := len(s); n > 0 && s[n-1].End == sp.Start && s[n-1].Class == sp.Class {
		s[n-1].End = sp.End
		return s
	}
	return append(s, sp)
}

func classify(t chroma.TokenType) Class {
	switch {
	case t == chroma.NameFunction || t == chroma.NameFunctionMagic:
		return Function
	case t == chroma.NameClass || t == chroma.KeywordType:
		return Type
	case t == chroma.NameBuiltin || t == chroma.NameBuiltinPseudo:
		return Builtin
	case t == chroma.NameConstant || t == chroma.KeywordConstant:
		return Constant
	case t == chroma.NameTag:
		return Tag
	case t == chroma.NameAttribute:
		return Attribute
	case t == chroma.GenericHeading || t == chroma.GenericSubheading:
		return Heading
	case t == chroma.GenericEmph || t == chroma.GenericStrong:
		return Emphasis
	case t == chroma.Error:
		return Plain
	case t.InCategory(chroma.Keyword):
		return Keyword
	case t.InCategory(chroma.Comment):
		return Comment
	case t.InCategory(chroma.LiteralString):
		return String
	case t.InCategory(chroma.LiteralNumber):
		return Number
	case t.InCategory(chroma.Operator):
		return Operator
	case t.InCategory(chroma.Punctuation):
		return Punct
	}
	return Plain
}
