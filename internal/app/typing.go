package app

import (
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/symbols"
	"github.com/arif-rachim/ged/internal/ui"
)

// Help with typing: postfix templates, surround with, complete statement,
// join lines, change case and the clipboard history.

func isJS(l *lang.Language) bool {
	return l == lang.JavaScript || l == lang.JSX || l == lang.TypeScript || l == lang.TSX
}

// ---- postfix templates -------------------------------------------------------

// postfix turns "expr.name" into text, where EXPR is the expression. A
// statement only works at the start of one.
type postfix struct {
	name, text string
	statement  bool
}

var jsPostfix = []postfix{
	{"const", "const ${1:name} = EXPR;$0", true},
	{"let", "let ${1:name} = EXPR;$0", true},
	{"if", "if (EXPR) {\n\t$0\n}", true},
	{"else", "if (!PAREN) {\n\t$0\n}", true},
	{"null", "if (EXPR === null) {\n\t$0\n}", true},
	{"notnull", "if (EXPR !== null) {\n\t$0\n}", true},
	{"undefined", "if (EXPR === undefined) {\n\t$0\n}", true},
	{"for", "for (const ${1:item} of EXPR) {\n\t$0\n}", true},
	{"forof", "for (const ${1:item} of EXPR) {\n\t$0\n}", true},
	{"fori", "for (let i = 0; i < EXPR.length; i++) {\n\t$0\n}", true},
	{"return", "return EXPR;$0", true},
	{"throw", "throw EXPR;$0", true},
	{"log", "console.log(EXPR);$0", true},
	{"switch", "switch (EXPR) {\n\tcase $1:\n\t\t$0\n}", true},
	{"not", "!PAREN$0", false},
	{"await", "await EXPR$0", false},
	{"par", "(EXPR)$0", false},
}

var postfixes = map[string][]postfix{
	"python": {
		{"if", "if EXPR:\n\t$0", true},
		{"ifn", "if EXPR is None:\n\t$0", true},
		{"ifnn", "if EXPR is not None:\n\t$0", true},
		{"for", "for ${1:item} in EXPR:\n\t$0", true},
		{"return", "return EXPR$0", true},
		{"print", "print(EXPR)$0", true},
		{"var", "${1:name} = EXPR$0", true},
		{"not", "not EXPR$0", false},
		{"len", "len(EXPR)$0", false},
		{"par", "(EXPR)$0", false},
	},
	"go": {
		{"if", "if EXPR {\n\t$0\n}", true},
		{"nil", "if EXPR == nil {\n\t$0\n}", true},
		{"notnil", "if EXPR != nil {\n\t$0\n}", true},
		{"err", "if err := EXPR; err != nil {\n\treturn ${1:err}\n}$0", true},
		{"for", "for ${1:_}, ${2:v} := range EXPR {\n\t$0\n}", true},
		{"return", "return EXPR$0", true},
		{"print", "fmt.Println(EXPR)$0", true},
		{"var", "${1:name} := EXPR$0", true},
		{"not", "!PAREN$0", false},
		{"len", "len(EXPR)$0", false},
		{"par", "(EXPR)$0", false},
	},
}

func postfixesFor(l *lang.Language) []postfix {
	if isJS(l) {
		return jsPostfix
	}
	return postfixes[l.ID]
}

// expressionBefore finds where the expression that ends at end starts:
// names, dots, calls, indexes and strings. text reports columns inside
// strings, whose brackets do not count.
func expressionBefore(line []rune, end int, text func(col int) bool) int {
	i := end
	for i > 0 {
		switch r := line[i-1]; {
		case isWordRune(r) || r == '.' || r == '$' || r == '?' && i < end && line[i] == '.':
			i--
		case r == ')' || r == ']':
			if i < end && isWordRune(line[i]) {
				return i
			}
			depth, j := 0, i-1
			for ; j >= 0; j-- {
				if text(j) {
					continue
				}
				switch line[j] {
				case ')', ']', '}':
					depth++
				case '(', '[', '{':
					depth--
				}
				if depth == 0 {
					break
				}
			}
			if j < 0 {
				return i
			}
			i = j
		case (r == '"' || r == '\'' || r == '`') && (i == end || line[i] == '.'):
			j := i - 2
			for j >= 0 && line[j] != r {
				j--
			}
			if j < 0 {
				return i
			}
			return j
		default:
			return i
		}
	}
	return i
}

// textOn tells which columns of a line are in strings or comments.
func (d *Document) textOn(line int) func(int) bool {
	return func(col int) bool { return d.inText(buffer.Pos{Line: line, Col: col}) }
}

// postfixAt finds the template named before the cursor and what it is
// applied to.
func (m *Model) postfixAt() (t postfix, r buffer.Range, expr string, ok bool) {
	d := m.doc()
	b := d.Buf
	if b.HasSelection() || d.ReadOnly || d.blockSel() != nil || len(d.carets()) > 0 {
		return
	}
	cur := b.Cursor
	line := b.Line(cur.Line)
	dot := wordStart(line, cur.Col) - 1
	if dot < 1 || line[dot] != '.' || dot+1 == cur.Col || cur.Col < len(line) && isWordRune(line[cur.Col]) {
		return
	}
	name := string(line[dot+1 : cur.Col])
	i := slices.IndexFunc(postfixesFor(d.Lang), func(p postfix) bool { return p.name == name })
	start := expressionBefore(line, dot, d.textOn(cur.Line))
	if i < 0 || start == dot || line[start] == '.' || d.inText(buffer.Pos{Line: cur.Line, Col: start}) && !strings.ContainsRune("\"'`", line[start]) {
		return
	}
	t, expr = postfixesFor(d.Lang)[i], string(line[start:dot])
	if t.statement && strings.TrimSpace(string(line[:start])) != "" {
		return
	}
	switch expr { // console.log, logger.print and the like mean themselves
	case "console", "Math", "log", "logger", "this", "self", "super", "Promise", "Symbol", "np", "math", "fmt", "cmath":
		return
	}
	return t, buffer.Range{Start: buffer.Pos{Line: cur.Line, Col: start}, End: cur}, expr, true
}

func (m *Model) expandPostfix() bool {
	t, r, expr, ok := m.postfixAt()
	if !ok {
		return false
	}
	paren := expr
	if strings.ContainsAny(expr, " ") && expressionBefore([]rune(expr), len([]rune(expr)), func(int) bool { return false }) > 0 {
		paren = "(" + expr + ")"
	}
	text, stops := lsp.ParseSnippet(strings.NewReplacer("EXPR", escapeSnippet(expr), "PAREN", escapeSnippet(paren)).Replace(t.text))
	m.closeCompletion()
	m.lsp.compSeq++
	m.insertSnippet(r, text, stops)
	return true
}

var escapeSnippet = strings.NewReplacer(`\`, `\\`, `$`, `\$`, `}`, `\}`).Replace

// postfixItems are the templates offered with the members after a dot.
func (m *Model) postfixItems(line []rune, start int, have []lsp.CompletionItem) []lsp.CompletionItem {
	if start < 2 || line[start-1] != '.' {
		return nil
	}
	at := expressionBefore(line, start-1, m.doc().textOn(m.doc().Buf.Cursor.Line))
	if at >= start-1 {
		return nil
	}
	known := map[string]bool{}
	for _, it := range have {
		known[it.Label] = true
	}
	var out []lsp.CompletionItem
	for _, p := range postfixesFor(m.doc().Lang) {
		if known[p.name] || p.statement && strings.TrimSpace(string(line[:at])) != "" {
			continue
		}
		look, _ := lsp.ParseSnippet(strings.NewReplacer("EXPR", "expr", "PAREN", "expr").Replace(p.text))
		look, _, _ = strings.Cut(look, "\n")
		out = append(out, lsp.CompletionItem{Label: p.name, Detail: strings.TrimSpace(look), Kind: kindPostfix, SortText: "\U0010ffff" + p.name})
	}
	return out
}

const kindPostfix = -1

// ---- surround with --------------------------------------------------------------

type surround struct{ name, text string } // BODY is the code

var jsSurround = []surround{
	{"if", "if ($1) {\n\tBODY\n}"},
	{"if / else", "if ($1) {\n\tBODY\n} else {\n\t$0\n}"},
	{"for", "for (const ${1:item} of ${2:items}) {\n\tBODY\n}"},
	{"while", "while ($1) {\n\tBODY\n}"},
	{"try / catch", "try {\n\tBODY\n} catch (${1:err}) {\n\t$0\n}"},
	{"try / finally", "try {\n\tBODY\n} finally {\n\t$0\n}"},
	{"function", "function ${1:name}($2) {\n\tBODY\n}"},
	{"arrow function", "const ${1:name} = ($2) => {\n\tBODY\n};"},
	{"{ }", "{\n\tBODY\n}"},
}

var surrounds = map[string][]surround{
	"python": {
		{"if", "if $1:\n\tBODY"},
		{"if / else", "if $1:\n\tBODY\nelse:\n\t${0:pass}"},
		{"for", "for ${1:item} in ${2:items}:\n\tBODY"},
		{"while", "while $1:\n\tBODY"},
		{"try / except", "try:\n\tBODY\nexcept ${1:Exception} as e:\n\t${0:raise}"},
		{"try / finally", "try:\n\tBODY\nfinally:\n\t${0:pass}"},
		{"with", "with ${1:open(path)} as ${2:f}:\n\tBODY"},
		{"def", "def ${1:name}($2):\n\tBODY"},
	},
	"go": {
		{"if", "if $1 {\n\tBODY\n}"},
		{"if / else", "if $1 {\n\tBODY\n} else {\n\t$0\n}"},
		{"for", "for $1 {\n\tBODY\n}"},
		{"for range", "for ${1:_}, ${2:v} := range ${3:list} {\n\tBODY\n}"},
		{"go func", "go func() {\n\tBODY\n}()"},
		{"func", "func ${1:name}($2) {\n\tBODY\n}"},
		{"{ }", "{\n\tBODY\n}"},
	},
	"bash": {
		{"if", "if [[ $1 ]]; then\n\tBODY\nfi"},
		{"for", "for ${1:x} in ${2:list}; do\n\tBODY\ndone"},
		{"while", "while ${1:true}; do\n\tBODY\ndone"},
		{"function", "${1:name}() {\n\tBODY\n}"},
	},
}

func surroundsFor(l *lang.Language) []surround {
	var out []surround
	if isJS(l) {
		out = append(out, jsSurround...)
	} else {
		out = append(out, surrounds[l.ID]...)
	}
	switch {
	case l == lang.JSX || l == lang.TSX || l == lang.HTML || l == lang.XML || l == lang.Markdown:
		out = append(out, surround{"<tag>", "<${1:div}>\n\tBODY\n</${1:div}>"})
	case l == lang.CSS || l == lang.SCSS:
		out = append(out, surround{"{ }", "${1:selector} {\n\tBODY\n}"})
	}
	return out
}

func (m *Model) surroundWith() {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	list := surroundsFor(d.Lang)
	if len(list) == 0 {
		m.setStatus("Nothing to surround " + d.Lang.Name + " with")
		return
	}
	p := &picker{title: "Surround with"}
	p.input.Prompt = "› "
	p.query = func(q string, _ int) {
		var items []ui.Item
		for _, s := range list {
			r := symbols.Match(strings.TrimSpace(q), s.name)
			if strings.TrimSpace(q) != "" && r.Tier == symbols.TierNone {
				continue
			}
			items = append(items, ui.Item{Label: s.name, Hits: r.Positions, Data: s})
		}
		p.list.SetItems(items)
	}
	p.accept = func(it *ui.Item, _ bool) { m.surroundLines(it.Data.(surround)) }
	m.openPicker(p)
}

// surroundLines puts s around the selected lines, or the cursor's.
func (m *Model) surroundLines(s surround) {
	d := m.doc()
	b := d.Buf
	first, last := selectedLines(b)
	for first < last && strings.TrimSpace(b.LineString(first)) == "" {
		first++
	}
	for last > first && strings.TrimSpace(b.LineString(last)) == "" {
		last--
	}
	margin := -1 // the white space all the lines share
	for l := first; l <= last; l++ {
		if strings.TrimSpace(b.LineString(l)) != "" {
			if n := len([]rune(b.LeadingWhitespace(l))); margin < 0 || n < margin {
				margin = n
			}
		}
	}
	margin = max(0, margin)
	var body []string
	for l := first; l <= last; l++ {
		t := b.Line(l)
		if strings.TrimSpace(string(t)) == "" {
			body = append(body, "")
			continue
		}
		pre := "\t"
		if l == first {
			pre = "" // the template has it
		}
		body = append(body, pre+escapeSnippet(string(t[margin:])))
	}
	text, stops := lsp.ParseSnippet(strings.Replace(s.text, "BODY", strings.Join(body, "\n"), 1))
	if s.name == "<tag>" {
		stops = stops[:1]
	}
	m.insertSnippet(buffer.Range{Start: buffer.Pos{Line: first, Col: min(margin, b.LineLen(first))}, End: buffer.Pos{Line: last, Col: b.LineLen(last)}}, text, stops)
}

// ---- complete statement ----------------------------------------------------------

// unclosed returns what has to be added to close the brackets and the
// string that text leaves open. A "{" at the end starts a block and stays.
func unclosed(text string) string {
	var stack []rune
	var quote rune
	rs := []rune(text)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case quote != 0:
			if r == '\\' {
				i++
			} else if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'' || r == '`':
			quote = r
		case strings.ContainsRune("([{", r):
			stack = append(stack, []rune(closers[string(r)])[0])
		case strings.ContainsRune(")]}", r):
			if n := len(stack); n > 0 && stack[n-1] == r {
				stack = stack[:n-1]
			}
		}
	}
	out := ""
	if quote != 0 {
		out = string(quote)
	}
	if n := len(stack); n > 0 && stack[n-1] == '}' && strings.HasSuffix(strings.TrimSpace(text), "{") {
		return out // the body is on the lines below
	}
	slices.Reverse(stack)
	return out + string(stack)
}

var blockWords = map[string][]string{
	"js":     {"if", "else", "for", "while", "do", "switch", "try", "catch", "finally", "function", "class", "interface", "enum", "async function", "export function", "export default function", "export async function", "export class", "export interface", "export enum"},
	"go":     {"if", "else", "for", "switch", "select", "func"},
	"python": {"if", "elif", "else", "for", "while", "try", "except", "finally", "def", "class", "with", "async def", "async with", "async for", "match", "case"},
}

func startsBlock(words []string, text string) bool {
	text = strings.TrimSpace(strings.TrimLeft(text, "} "))
	for _, w := range words {
		if rest, ok := strings.CutPrefix(text, w); ok && (rest == "" || !isWordRune([]rune(rest)[0])) {
			return true
		}
	}
	return false
}

// usesSemicolons reports whether the statements of a script end with ";". A
// file that is too short to tell does.
func usesSemicolons(d *Document) bool {
	with, without := 0, 0
	for l := 0; l < min(d.Buf.LineCount(), 2000); l++ {
		t := strings.TrimSpace(d.Buf.LineString(l))
		switch {
		case l == d.Buf.Cursor.Line || t == "":
		case strings.HasSuffix(t, ";"):
			with++
		case strings.HasSuffix(t, ")") || startsBlock([]string{"import", "const", "let", "return"}, t) && !strings.ContainsAny(t[len(t)-1:], "{([,=`"):
			without++
		}
	}
	return with >= without
}

// completeStatement finishes the line at the cursor: closes what is open,
// adds the ";" or the block, and goes to where typing continues.
func (m *Model) completeStatement() {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	m.closeCompletion()
	m.closeSignature()
	b := d.Buf
	l := b.Cursor.Line
	raw := b.LineString(l)
	text := strings.TrimRight(raw, " \t")
	trimmed := strings.TrimSpace(text)
	b.Checkpoint()
	end := buffer.Pos{Line: l, Col: b.LineLen(l)}
	finish := func(tail string, block bool) {
		b.Grouped("", func() {
			b.SetCursor(b.Replace(buffer.Range{Start: buffer.Pos{Line: l, Col: len([]rune(text))}, End: end}, tail), false)
			indent := b.LeadingWhitespace(l)
			if !block {
				b.SetCursor(b.Insert(b.Cursor, "\n"+indent), false)
				return
			}
			into := b.Insert(b.Cursor, "\n"+indent+d.Indent.Unit())
			if d.Lang != lang.Python && !m.blockCloses(l, into.Line+1) {
				b.Insert(into, "\n"+indent+"}")
			}
			b.SetCursor(into, false)
		})
		d.WantCol = -1
	}
	comment := lineComment(d.Lang)
	if trimmed == "" || comment != "" && strings.HasPrefix(trimmed, comment) || strings.HasPrefix(trimmed, "*") || strings.HasPrefix(trimmed, "/*") {
		finish("", false)
		return
	}
	open := unclosed(text)
	done := text + open
	last := done[len(done)-1]
	switch {
	case d.Lang == lang.Python:
		if startsBlock(blockWords["python"], trimmed) {
			if last != ':' {
				open += ":"
			}
			finish(open, true)
			return
		}
		finish(open, false)
	case d.Lang == lang.Go || isJS(d.Lang):
		words := blockWords["go"]
		if isJS(d.Lang) {
			words = blockWords["js"]
		}
		switch {
		case last == '{':
			finish(open, true)
		case startsBlock(words, trimmed) && last != '}' && last != ';':
			if isJS(d.Lang) && !strings.Contains(done, "(") && startsBlock([]string{"if", "for", "while", "switch"}, trimmed) {
				// "if" alone: the condition comes first.
				finish(open+" () {", true)
				b.SetCursor(buffer.Pos{Line: l, Col: len([]rune(done)) + 2}, false)
				return
			}
			finish(open+" {", true)
		case isJS(d.Lang) && !strings.ContainsRune(";,{}:>", rune(last)) && usesSemicolons(d):
			finish(open+";", false)
		default:
			finish(open, false)
		}
	case d.Lang == lang.CSS || d.Lang == lang.SCSS:
		switch {
		case last == '{':
			finish(open, true)
		case strings.Contains(trimmed, ":") && last != ';' && last != '}' && b.LeadingWhitespace(l) != "":
			finish(open+";", false)
		case last != ';' && last != '}' && last != ',' && !strings.HasPrefix(trimmed, "@import"):
			finish(open+" {", true)
		default:
			finish(open, false)
		}
	default:
		finish(open, false)
	}
}

// blockCloses reports whether the block that starts on line l already has
// its end, looking from line from on.
func (m *Model) blockCloses(l, from int) bool {
	d := m.doc()
	w := d.indentOf(l)
	for ; from < d.Buf.LineCount(); from++ {
		n := d.indentOf(from)
		if n < 0 || n > w {
			continue
		}
		return n == w && strings.HasPrefix(strings.TrimSpace(d.Buf.LineString(from)), "}")
	}
	return false
}

// ---- join lines and change case -----------------------------------------------------

// joinLines puts the next line behind the cursor's, or all selected lines
// on one.
func (m *Model) joinLines() {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	b := d.Buf
	first, last := selectedLines(b)
	last = max(last, first+1)
	if last >= b.LineCount() {
		return
	}
	comment := lineComment(d.Lang)
	b.Checkpoint()
	b.Grouped("", func() {
		for n := last - first; n > 0; n-- {
			a := strings.TrimRight(b.LineString(first), " \t")
			next := strings.TrimSpace(b.LineString(first + 1))
			if comment != "" && strings.HasPrefix(strings.TrimSpace(a), comment) {
				next = strings.TrimSpace(strings.TrimPrefix(next, comment))
			}
			glue := " "
			if strings.TrimSpace(a) == "" || next == "" || strings.ContainsRune("([", rune(a[len(a)-1])) || strings.ContainsRune(")],;.", rune(next[0])) {
				glue = ""
			}
			at := buffer.Pos{Line: first, Col: len([]rune(a))}
			b.Replace(buffer.Range{Start: at, End: buffer.Pos{Line: first + 1, Col: b.LineLen(first + 1)}}, glue+next)
			b.SetCursor(at, false)
		}
	})
	d.WantCol = -1
}

// toggleCase makes the selection (or the word at the cursor) upper case, or
// lower case when it is already.
func (m *Model) toggleCase() {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	b := d.Buf
	cur, anchor := b.Cursor, b.Anchor
	r := b.Selection()
	if r.Empty() {
		r = b.WordAt(cur)
	}
	old := b.TextRange(r)
	// Letter by letter, so that the length stays the same.
	change := unicode.ToUpper
	if old == strings.Map(unicode.ToUpper, old) {
		change = unicode.ToLower
	}
	nw := strings.Map(change, old)
	if nw == old {
		return
	}
	b.Checkpoint()
	b.Grouped("", func() { b.Replace(r, nw) })
	b.Anchor, b.Cursor = anchor, cur
}

// ---- clipboard history --------------------------------------------------------------

const clipHistory = 20

// setClipboard copies text, here and in the terminal, and remembers it.
// block is the same text when it was a column selection.
func (m *Model) setClipboard(text, block string) {
	m.clipboard, m.blockClip = text, block
	m.cmd(tea.SetClipboard(text)) // OSC 52; ignored by terminals without it
	if strings.TrimSpace(text) == "" {
		return
	}
	m.clips = slices.DeleteFunc(m.clips, func(s string) bool { return s == text })
	m.clips = slices.Insert(m.clips, 0, text)
	m.clips = m.clips[:min(len(m.clips), clipHistory)]
}

func (m *Model) pasteFromHistory() {
	if len(m.clips) == 0 {
		m.setStatus("Nothing has been copied yet")
		return
	}
	p := &picker{title: "Clipboard history"}
	p.input.Prompt = "› "
	p.query = func(q string, _ int) {
		var items []ui.Item
		for _, c := range m.clips {
			if !strings.Contains(strings.ToLower(c), strings.ToLower(q)) {
				continue
			}
			lines := strings.Split(strings.Trim(c, "\n"), "\n")
			it := ui.Item{Label: strings.TrimSpace(strings.ReplaceAll(lines[0], "\t", " ")), Data: c}
			if len(lines) > 1 {
				it.Right = itoa(len(lines)) + " lines"
			}
			items = append(items, it)
		}
		p.list.SetItems(items)
	}
	p.accept = func(it *ui.Item, _ bool) {
		m.setClipboard(it.Data.(string), "")
		if !m.runAtCarets("paste", "") {
			m.paste()
		}
	}
	m.openPicker(p)
}
