package app

import (
	"strings"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/lsp"
)

// Live templates and snippets: text with places to fill in. Tab goes to the
// next place, Shift+Tab back.

type snippetState struct {
	stops []buffer.Range
	cur   int
	gone  bool // all of its text was deleted
}

// shift follows an edit. Typing in the current place makes it longer.
func (s *snippetState) shift(c buffer.Change) {
	if s == nil {
		return
	}
	r := buffer.Range{Start: c.Start, End: c.OldEnd}
	dl := c.NewEnd.Line - c.OldEnd.Line
	if n := len(s.stops); n > 1 && s.stops[0].Start != s.stops[n-1].End && !s.stops[0].Start.Less(c.Start) && !c.OldEnd.Less(s.stops[n-1].End) {
		s.gone = true
	}
	for i := range s.stops {
		st := &s.stops[i]
		inside := i == s.cur && !c.Start.Less(st.Start) && !st.End.Less(c.OldEnd)
		if !inside {
			st.Start = shiftPos(st.Start, r, c.NewEnd, dl)
		}
		st.End = shiftPos(st.End, r, c.NewEnd, dl)
	}
}

// insertSnippet puts a snippet in place of r and selects its first place.
func (m *Model) insertSnippet(r buffer.Range, text string, stops []lsp.SnippetStop) {
	d := m.doc()
	b := d.Buf
	// Continuation lines get the indentation of the first, tabs the file's.
	indent := b.LeadingWhitespace(r.Start.Line)
	if n := len([]rune(indent)); n > r.Start.Col {
		indent = string([]rune(indent)[:r.Start.Col])
	}
	var out []rune
	at := make([]int, 0, len(text)+1) // old offset -> new offset
	for _, c := range text {
		at = append(at, len(out))
		switch c {
		case '\n':
			out = append(append(out, '\n'), []rune(indent)...)
		case '\t':
			out = append(out, []rune(d.Indent.Unit())...)
		default:
			out = append(out, c)
		}
	}
	at = append(at, len(out))
	pos := func(off int) buffer.Pos {
		p := r.Start
		for _, c := range out[:at[off]] {
			if c == '\n' {
				p = buffer.Pos{Line: p.Line + 1}
			} else {
				p.Col++
			}
		}
		return p
	}
	d.snippet = nil
	b.Checkpoint()
	b.BeginGroup("")
	end := b.Replace(r, string(out))
	b.SetCursor(end, false)
	d.WantCol = -1
	if len(stops) > 0 {
		s := &snippetState{}
		for _, st := range stops {
			s.stops = append(s.stops, buffer.Range{Start: pos(st.Start), End: pos(st.End)})
		}
		if stops[len(stops)-1].N != 0 { // leave at the end
			s.stops = append(s.stops, buffer.Range{Start: end, End: end})
		}
		d.snippet = s
		m.snippetGo(0)
	}
	b.Checkpoint()
}

// snippetGo selects place i; arriving at the last one ends the snippet.
func (m *Model) snippetGo(i int) {
	d := m.doc()
	s := d.snippet
	b := d.Buf
	b.Checkpoint()
	s.cur = i
	b.Anchor, b.Cursor = b.Clamp(s.stops[i].Start), b.Clamp(s.stops[i].End)
	d.WantCol = -1
	if i == len(s.stops)-1 {
		d.snippet = nil
	}
}

// snippetTab moves to another place; false when no snippet is being filled
// in at the cursor.
func (m *Model) snippetTab(dir int) bool {
	d := m.doc()
	s := d.snippet
	if s == nil {
		return false
	}
	cur, st := d.Buf.Cursor, s.stops[s.cur]
	if s.gone || cur.Less(st.Start) || st.End.Less(cur) {
		d.snippet = nil // the user went elsewhere
		return false
	}
	if i := s.cur + dir; i >= 0 && i < len(s.stops) {
		m.snippetGo(i)
	}
	return true
}

// ---- live templates ----------------------------------------------------------

var jsTemplates = map[string]string{
	"log":   "console.log($1);$0",
	"fn":    "function ${1:name}($2) {\n\t$0\n}",
	"af":    "($1) => {\n\t$0\n}",
	"if":    "if ($1) {\n\t$0\n}",
	"ife":   "if ($1) {\n\t$2\n} else {\n\t$0\n}",
	"fori":  "for (let ${1:i} = 0; i < ${2:n}; i++) {\n\t$0\n}",
	"forof": "for (const ${1:item} of ${2:items}) {\n\t$0\n}",
	"try":   "try {\n\t$1\n} catch (${2:err}) {\n\t$0\n}",
	"imp":   "import { $2 } from \"$1\";$0",
	"cl":    "class ${1:Name} {\n\tconstructor($2) {\n\t\t$0\n\t}\n}",
	"prom":  "new Promise((resolve, reject) => {\n\t$0\n})",
	"desc":  "describe(\"$1\", () => {\n\t$0\n});",
	"it":    "it(\"$1\", () => {\n\t$0\n});",
}

var templates = map[string]map[string]string{
	"javascript": jsTemplates, // also for TypeScript, JSX and TSX
	"jsx": { // JSX and TSX only
		"rfc": "export function ${1:Component}($2) {\n\treturn (\n\t\t$0\n\t);\n}",
		"us":  "const [${1:value}, ${2:setValue}] = useState($3);$0",
		"ue":  "useEffect(() => {\n\t$0\n}, [$1]);",
	},
	"python": {
		"def":  "def ${1:name}($2):\n\t$0",
		"cl":   "class ${1:Name}:\n\tdef __init__(self$2):\n\t\t$0",
		"if":   "if $1:\n\t$0",
		"for":  "for ${1:item} in ${2:items}:\n\t$0",
		"try":  "try:\n\t$1\nexcept ${2:Exception} as e:\n\t$0",
		"main": "if __name__ == \"__main__\":\n\t$0",
		"pr":   "print($1)$0",
		"with": "with ${1:open(path)} as ${2:f}:\n\t$0",
	},
	"go": {
		"err":  "if err != nil {\n\treturn ${1:err}\n}$0",
		"fn":   "func ${1:name}($2) $3 {\n\t$0\n}",
		"if":   "if $1 {\n\t$0\n}",
		"fori": "for ${1:i} := 0; i < ${2:n}; i++ {\n\t$0\n}",
		"forr": "for ${1:_}, ${2:v} := range ${3:list} {\n\t$0\n}",
		"main": "func main() {\n\t$0\n}",
		"pl":   "fmt.Println($1)$0",
		"pf":   "fmt.Printf(\"$1\\n\", $2)$0",
		"st":   "type ${1:Name} struct {\n\t$0\n}",
		"test": "func Test${1:Name}(t *testing.T) {\n\t$0\n}",
	},
	"bash": {
		"if":  "if [[ $1 ]]; then\n\t$0\nfi",
		"for": "for ${1:x} in ${2:list}; do\n\t$0\ndone",
		"fn":  "${1:name}() {\n\t$0\n}",
	},
}

// template finds an abbreviation; the user's own ([templates.<language>] in
// the config) come first.
func (m *Model) template(l *lang.Language, word string) (string, bool) {
	keys := []string{l.ID}
	switch l {
	case lang.JSX, lang.TSX:
		keys = append(keys, "jsx", "javascript")
	case lang.TypeScript:
		keys = append(keys, "javascript")
	}
	for _, k := range keys {
		if t, ok := m.cfg.Templates[k][word]; ok {
			return t, t != ""
		}
	}
	for _, k := range keys {
		if t, ok := templates[k][word]; ok {
			return t, true
		}
	}
	return "", false
}

// expandTemplate replaces the abbreviation before the cursor.
func (m *Model) expandTemplate() bool {
	d := m.doc()
	b := d.Buf
	if b.HasSelection() || d.ReadOnly || d.blockSel() != nil || len(d.carets()) > 0 {
		return false
	}
	cur := b.Cursor
	line := b.Line(cur.Line)
	start := wordStart(line, cur.Col)
	if start == cur.Col || (cur.Col < len(line) && isWordRune(line[cur.Col])) {
		return false
	}
	// Not in x.log, strings and comments.
	if start > 0 && !strings.ContainsRune(" \t(){}[],;=>:!&|", line[start-1]) {
		return false
	}
	if d.inText(buffer.Pos{Line: cur.Line, Col: start}) {
		return false
	}
	t, ok := m.template(d.Lang, string(line[start:cur.Col]))
	if !ok {
		return false
	}
	text, stops := lsp.ParseSnippet(t)
	m.closeCompletion()
	m.lsp.compSeq++
	m.insertSnippet(buffer.Range{Start: buffer.Pos{Line: cur.Line, Col: start}, End: cur}, text, stops)
	return true
}
