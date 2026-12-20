// Package fixes suggests repairs for problems that language servers report
// without one. It reads the message and the text around it, so it works for
// every server, and knows nothing about the editor.
package fixes

import (
	"regexp"
	"slices"
	"strings"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lsp"
)

// Problem is one reported mistake; Range counts characters.
type Problem struct {
	Range   buffer.Range
	Message string
	Error   bool
}

// Fix is a suggested repair: edits, or a package to install.
type Fix struct {
	Title string
	Edits []lsp.RuneEdit
	// Install is a package to add: npm's, or Python's when Python is set;
	// Dev for npm packages only needed to build.
	Install string
	Dev     bool
	Python  bool
	// Last marks ways to silence the problem rather than repair it.
	Last bool
}

type text struct {
	lines [][]rune
	lang  string
}

func (t text) line(i int) string {
	if i < 0 || i >= len(t.lines) {
		return ""
	}
	return string(t.lines[i])
}

// at is the text of a range within one line.
func (t text) at(r buffer.Range) string {
	if r.Start.Line != r.End.Line || r.Start.Line < 0 || r.Start.Line >= len(t.lines) {
		return ""
	}
	l := t.lines[r.Start.Line]
	a, b := min(r.Start.Col, len(l)), min(r.End.Col, len(l))
	if a > b {
		return ""
	}
	return string(l[a:b])
}

func replace(r buffer.Range, s string) lsp.RuneEdit {
	return lsp.RuneEdit{StartLine: r.Start.Line, StartCol: r.Start.Col, EndLine: r.End.Line, EndCol: r.End.Col, NewText: s}
}

func insert(p buffer.Pos, s string) lsp.RuneEdit { return replace(buffer.Range{Start: p, End: p}, s) }

func one(title string, e ...lsp.RuneEdit) []Fix { return []Fix{{Title: title, Edits: e}} }

// removeLines deletes whole lines, first to last.
func (t text) removeLines(first, last int) lsp.RuneEdit {
	if last+1 < len(t.lines) {
		return replace(buffer.Range{Start: buffer.Pos{Line: first}, End: buffer.Pos{Line: last + 1}}, "")
	}
	end := buffer.Pos{Line: last, Col: len(t.lines[last])}
	if first == 0 {
		return replace(buffer.Range{End: end}, "")
	}
	return replace(buffer.Range{Start: buffer.Pos{Line: first - 1, Col: len(t.lines[first-1])}, End: end}, "")
}

func indentOf(s string) string { return s[:len(s)-len(strings.TrimLeft(s, " \t"))] }

func isTS(lang string) bool {
	return lang == "typescript" || lang == "typescriptreact" || isJS(lang)
}
func isJS(lang string) bool { return lang == "javascript" || lang == "javascriptreact" }

// For returns the fixes for p in a text of a language (the ID of
// internal/lang), the best first.
func For(lines []string, lang string, p Problem) []Fix {
	t := text{lang: lang}
	for _, l := range lines {
		t.lines = append(t.lines, []rune(l))
	}
	if p.Range.Start.Line < 0 || p.Range.Start.Line >= len(t.lines) {
		return nil
	}
	// The text may have changed since the problem was found.
	if w, ok := wanted(t, p); ok && t.at(w.Range) != w.Name {
		return nil
	}
	var out []Fix
	for _, rule := range []func(text, Problem) []Fix{
		didYouMean, unused, missingToken, jsonSyntax, yamlSyntax, shellEnd, makeAsync,
		nullSafe, changeType, emptyBlock, tags, makefileTab, addMember, createFunction, install, pipInstall, ignore,
	} {
		out = append(out, rule(t, p)...)
	}
	return out
}

// ---- names -----------------------------------------------------------------------

// Wanted is a name that does not exist.
type Wanted struct {
	Name  string
	Range buffer.Range
	// Member is set for a name after a dot: it cannot be imported.
	Member bool
}

var wantedRes = []struct {
	re     *regexp.Regexp
	member bool
}{
	{regexp.MustCompile(`^(?:Cannot|Could not) find name '([\w$]+)'`), false},
	{regexp.MustCompile(`^Property '([\w$]+)' (?:does|may) not exist`), true},
	{regexp.MustCompile(`has no exported member (?:named )?'([\w$]+)'`), true},
	{regexp.MustCompile(`^"(\w+)" is not defined`), false},
	{regexp.MustCompile(`^Cannot access attribute "(\w+)"`), true},
	{regexp.MustCompile(`^"(\w+)" is unknown import symbol`), true},
	{regexp.MustCompile(`^undefined: \w+\.(\w+)`), true},
	{regexp.MustCompile(`^undefined: (\w+)`), false},
	{regexp.MustCompile(`undefined \(type .* has no field or method (\w+)`), true},
}

func wanted(t text, p Problem) (Wanted, bool) {
	for _, w := range wantedRes {
		f := w.re.FindStringSubmatch(p.Message)
		if f == nil {
			continue
		}
		// Servers mark the name, or the whole expression it is in.
		l := t.line(p.Range.Start.Line)
		rs := []rune(l)
		name := []rune(f[1])
		for c := p.Range.Start.Col; c+len(name) <= len(rs); c++ {
			if slices.Equal(rs[c:c+len(name)], name) && (c == 0 || !word(rs[c-1])) && (c+len(name) == len(rs) || !word(rs[c+len(name)])) {
				r := buffer.Range{Start: buffer.Pos{Line: p.Range.Start.Line, Col: c}, End: buffer.Pos{Line: p.Range.Start.Line, Col: c + len(name)}}
				return Wanted{f[1], r, w.member}, true
			}
		}
		return Wanted{f[1], p.Range, w.member}, true
	}
	return Wanted{}, false
}

// Missing returns the unknown name a problem is about.
func Missing(lines []string, p Problem) (Wanted, bool) {
	t := text{}
	for _, l := range lines {
		t.lines = append(t.lines, []rune(l))
	}
	w, ok := wanted(t, p)
	return w, ok && t.at(w.Range) == w.Name
}

func word(r rune) bool {
	return r == '_' || r == '$' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 127
}

// Closest returns up to n of the names that look like a misspelt one.
func Closest(name string, names []string, n int) []string {
	type scored struct {
		name string
		d    int
	}
	limit := max(1, len([]rune(name))/3)
	var out []scored
	seen := map[string]bool{name: true}
	for _, x := range names {
		if seen[x] || len([]rune(name)) < 2 {
			continue
		}
		seen[x] = true
		if d := distance(strings.ToLower(name), strings.ToLower(x)); d <= limit {
			out = append(out, scored{x, d})
		}
	}
	slices.SortStableFunc(out, func(a, b scored) int { return a.d - b.d })
	var res []string
	for _, x := range out[:min(n, len(out))] {
		res = append(res, x.name)
	}
	return res
}

// distance counts the letters to add, drop, change or swap.
func distance(a, b string) int {
	x, y := []rune(a), []rune(b)
	if d := len(x) - len(y); d > 4 || d < -4 {
		return 99
	}
	prev2, prev, cur := make([]int, len(y)+1), make([]int, len(y)+1), make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur[0] = i
		for j := 1; j <= len(y); j++ {
			c := 1
			if x[i-1] == y[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(y)]
}

var meanRe = regexp.MustCompile(`[Dd]id you mean (?:to write |the (?:instance|static) member )?['"]([\w$.#@/-]+)['"]`)

func didYouMean(t text, p Problem) []Fix {
	f := meanRe.FindStringSubmatch(p.Message)
	if f == nil {
		return nil
	}
	r := p.Range
	if w, ok := wanted(t, p); ok {
		r = w.Range
	}
	old, name := t.at(r), f[1]
	if old == "" || old == name {
		return nil
	}
	if q := old[0]; len(old) > 1 && (q == '\'' || q == '"' || q == '`') && old[len(old)-1] == q {
		name = string(q) + name + string(q)
	}
	return one("Change to '"+f[1]+"'", replace(r, name))
}

// ---- unused ----------------------------------------------------------------------

var (
	unusedRe    = regexp.MustCompile(`^'([\w$]+)' is declared but (?:its value is never read|never used)|^Import "([\w.]+)" is not accessed|^"([^"]+)" imported (?:as \w+ )?and not used`)
	allUnusedRe = regexp.MustCompile(`^All imports in import declaration are unused`)
	declRe      = regexp.MustCompile(`^\s*(?:const|let|var)\s+([\w$]+)\s*(?::[^=]*)?(?:=\s*([^(]*))?;?\s*$`)
)

func unused(t text, p Problem) []Fix {
	ln := p.Range.Start.Line
	l := t.line(ln)
	if allUnusedRe.MatchString(p.Message) && p.Range.End.Line < len(t.lines) {
		return one("Remove unused import", t.removeLines(ln, p.Range.End.Line))
	}
	f := unusedRe.FindStringSubmatch(p.Message)
	if f == nil {
		return nil
	}
	name := f[1] + f[2] + f[3]
	switch {
	case f[3] != "":
		if s := strings.TrimSpace(l); strings.HasSuffix(strings.TrimPrefix(s, "import "), `"`+name+`"`) {
			return one("Remove unused import", t.removeLines(ln, ln))
		}
		return nil
	case isTS(t.lang) || t.lang == "python":
		if e, ok := t.dropImport(ln, name); ok {
			return one("Remove unused import '"+name+"'", e)
		}
	}
	if !isTS(t.lang) {
		return nil
	}
	if d := declRe.FindStringSubmatch(l); d != nil && d[1] == name && balanced(d[2]) {
		return one("Remove unused '"+name+"'", t.removeLines(ln, ln))
	}
	// A parameter: a leading _ says it is unused on purpose.
	r := buffer.Range{Start: p.Range.Start, End: buffer.Pos{Line: ln, Col: p.Range.Start.Col + len([]rune(name))}}
	after := ""
	if c := r.End.Col; c <= len(t.lines[ln]) {
		after = strings.TrimSpace(string(t.lines[ln][c:]))
	}
	if t.at(r) == name && after != "" && strings.ContainsRune(",:)?", rune(after[0])) && regexp.MustCompile(`function\b|=>|\)\s*(?::[^{]*)?\{\s*$`).MatchString(l) {
		return one("Rename to '_"+name+"' (unused on purpose)", insert(p.Range.Start, "_"))
	}
	return nil
}

func balanced(s string) bool {
	n := 0
	for _, r := range s {
		switch r {
		case '(', '[', '{':
			n++
		case ')', ']', '}':
			n--
		}
	}
	return n == 0
}

var (
	ownLineRe = regexp.MustCompile(`^\s*(?:type\s+)?[\w$.]+(?:\s+as\s+[\w$]+)?\s*,?\s*$`)
	bracesRe  = regexp.MustCompile(`\{([^{}]*)\}`)
	pyFromRe  = regexp.MustCompile(`^(\s*from\s+\S+\s+import\s+\(?|\s*import\s+)([^()#]+?)(\)?\s*(?:#.*)?)$`)
)

// dropImport removes name from an import on line ln, or the whole line when
// nothing else is left.
func (t text) dropImport(ln int, name string) (lsp.RuneEdit, bool) {
	l := t.line(ln)
	whole := buffer.Range{Start: buffer.Pos{Line: ln}, End: buffer.Pos{Line: ln, Col: len(t.lines[ln])}}
	// The local name is the one after "as".
	without := func(list string) (string, bool) {
		var keep []string
		found := false
		for _, x := range strings.Split(list, ",") {
			f := strings.Fields(x)
			if len(f) == 0 {
				continue
			}
			if f[len(f)-1] == name {
				found = true
				continue
			}
			keep = append(keep, strings.TrimSpace(x))
		}
		return strings.Join(keep, ", "), found
	}
	if t.lang == "python" {
		if f := pyFromRe.FindStringSubmatch(l); f != nil {
			rest, found := without(f[2])
			if !found {
				return lsp.RuneEdit{}, false
			}
			if rest == "" {
				return t.removeLines(ln, ln), true
			}
			return replace(whole, f[1]+rest+f[3]), true
		}
	} else if strings.HasPrefix(strings.TrimSpace(l), "import ") && strings.Contains(l, " from ") {
		head, from, _ := strings.Cut(strings.TrimSpace(l)[len("import "):], " from ")
		typ := ""
		if h, ok := strings.CutPrefix(head, "type "); ok {
			typ, head = "type ", h
		}
		braces := ""
		hasBraces := false
		if f := bracesRe.FindStringSubmatch(head); f != nil {
			braces, hasBraces = f[1], true
			head = strings.Replace(head, f[0], "", 1)
		} else if strings.Contains(head, "{") {
			return lsp.RuneEdit{}, false
		}
		def, f1 := without(head)
		named, f2 := without(braces)
		if !f1 && !f2 {
			return lsp.RuneEdit{}, false
		}
		var parts []string
		if def != "" {
			parts = append(parts, def)
		}
		if hasBraces && named != "" {
			parts = append(parts, "{ "+named+" }")
		}
		if len(parts) == 0 {
			return t.removeLines(ln, ln), true
		}
		return replace(whole, indentOf(l)+"import "+typ+strings.Join(parts, ", ")+" from "+from), true
	}
	// One name per line inside brackets that an import opened.
	if f := strings.Fields(strings.TrimRight(strings.TrimSpace(l), ",")); ownLineRe.MatchString(l) && len(f) > 0 && f[len(f)-1] == name {
		for i := ln - 1; i >= 0 && ln-i < 200; i-- {
			s := strings.TrimSpace(t.line(i))
			if strings.HasPrefix(s, "import") || strings.HasPrefix(s, "from ") {
				return t.removeLines(ln, ln), strings.HasSuffix(s, "{") || strings.HasSuffix(s, "(") || strings.HasSuffix(s, ",")
			}
			if !ownLineRe.MatchString(s) {
				break
			}
		}
	}
	return lsp.RuneEdit{}, false
}

// ---- syntax -----------------------------------------------------------------------

var (
	tokenRes = []*regexp.Regexp{
		regexp.MustCompile(`^'([,;:)\]}])' expected\.?$`),
		regexp.MustCompile(`^Expected "([,:)\]}])"$`),
		regexp.MustCompile(`^([)\]}]) expected$`),
		regexp.MustCompile(`^(?i)(semi-colon|comma|colon) expected$`),
		regexp.MustCompile(`^(?i)expected (comma|colon)\b`),
		regexp.MustCompile(`missing '([,)])' (?:before newline )?in `),
		regexp.MustCompile(`expected '([,;:)\]}])', found`),
	}
	notClosedRe = regexp.MustCompile(`^"([(\[{])" was not closed`)
	tokenNames  = map[string]string{"semi-colon": ";", "comma": ",", "colon": ":"}
	closers     = map[string]string{"(": ")", "[": "]", "{": "}"}
)

// before is the place after the last text in front of p.
func (t text) before(p buffer.Pos) buffer.Pos {
	for l := min(p.Line, len(t.lines)-1); l >= 0; l-- {
		c := len(t.lines[l])
		if l == p.Line {
			c = min(c, p.Col)
		}
		for ; c > 0; c-- {
			if r := t.lines[l][c-1]; r != ' ' && r != '\t' && r != '\r' {
				return buffer.Pos{Line: l, Col: c}
			}
		}
	}
	return buffer.Pos{}
}

func missingToken(t text, p Problem) []Fix {
	if f := notClosedRe.FindStringSubmatch(p.Message); f != nil {
		l := strings.TrimRight(t.line(p.Range.Start.Line), " \t")
		col := len([]rune(l))
		if strings.HasSuffix(l, ":") && t.lang == "python" {
			col--
		}
		if col <= p.Range.Start.Col {
			return nil
		}
		return one("Add missing '"+closers[f[1]]+"'", insert(buffer.Pos{Line: p.Range.Start.Line, Col: col}, closers[f[1]]))
	}
	for _, re := range tokenRes {
		f := re.FindStringSubmatch(p.Message)
		if f == nil {
			continue
		}
		tok := f[1]
		if s, ok := tokenNames[strings.ToLower(tok)]; ok {
			tok = s
		}
		at := t.before(p.Range.Start)
		if at.Col > 0 && string(t.lines[at.Line][at.Col-1]) == tok {
			return nil // it is there: something else is wrong
		}
		add := one("Add missing '"+tok+"'", insert(at, tok))
		// A call that ends with the line lacks its bracket, not a comma.
		if tok == "," && isTS(t.lang) && at.Line < p.Range.Start.Line && at.Col > 0 && !strings.ContainsRune("([{", t.lines[at.Line][at.Col-1]) && strings.Count(t.line(at.Line), "(") > strings.Count(t.line(at.Line), ")") {
			add = append(one("Add missing ')'", insert(at, ")")), add...)
		}
		return add
	}
	return nil
}

func jsonSyntax(t text, p Problem) []Fix {
	if t.lang != "json" && t.lang != "jsonc" {
		return nil
	}
	s := t.at(p.Range)
	switch {
	case p.Message == "Trailing comma":
		if s == "," {
			return one("Remove the trailing comma", replace(p.Range, ""))
		}
		if at := t.before(p.Range.Start); at.Col > 0 && t.lines[at.Line][at.Col-1] == ',' {
			return one("Remove the trailing comma", replace(buffer.Range{Start: buffer.Pos{Line: at.Line, Col: at.Col - 1}, End: at}, ""))
		}
	case strings.HasPrefix(p.Message, "Property keys must be doublequoted"), strings.HasPrefix(p.Message, "Property expected"), strings.HasPrefix(p.Message, "Invalid symbol"), strings.HasPrefix(p.Message, "Value expected"):
		if in := strings.Trim(s, "'"); in != "" && !strings.ContainsAny(in, `"'\`) && (len(in) == len(s)-2 || regexp.MustCompile(`^[\w-]+$`).MatchString(in)) {
			return one("Use double quotes", replace(p.Range, `"`+in+`"`))
		}
	case strings.HasPrefix(p.Message, "Comments are not permitted") && s != "":
		return one("Remove the comment", replace(p.Range, ""))
	}
	return nil
}

var flowRe = regexp.MustCompile(`^Flow (?:sequence|map).* end with a ([\]}])`)

func yamlSyntax(t text, p Problem) []Fix {
	if t.lang != "yaml" {
		return nil
	}
	l := t.line(p.Range.Start.Line)
	if f := flowRe.FindStringSubmatch(p.Message); f != nil {
		at := t.before(buffer.Pos{Line: p.Range.Start.Line})
		if t.line(at.Line) != "" {
			return one("Add missing '"+f[1]+"'", insert(at, f[1]))
		}
	}
	if in := indentOf(l); strings.Contains(in, "\t") && strings.Contains(strings.ToLower(p.Message), "tab") {
		r := buffer.Range{Start: buffer.Pos{Line: p.Range.Start.Line}, End: buffer.Pos{Line: p.Range.Start.Line, Col: len(in)}}
		return one("Indent with spaces", replace(r, strings.ReplaceAll(in, "\t", "  ")))
	}
	return nil
}

var shellEndRe = regexp.MustCompile(`^Couldn't find '(fi|done|esac|\})' for this`)

// shellEnd closes an if, loop or case at the end of the file.
func shellEnd(t text, p Problem) []Fix {
	f := shellEndRe.FindStringSubmatch(p.Message)
	if t.lang != "bash" || f == nil {
		return nil
	}
	at := t.before(buffer.Pos{Line: len(t.lines)})
	return one("Add '"+f[1]+"' at the end", insert(at, "\n"+indentOf(t.line(p.Range.Start.Line))+f[1]))
}

func emptyBlock(t text, p Problem) []Fix {
	if t.lang != "python" || !strings.HasPrefix(p.Message, "Expected indented block") {
		return nil
	}
	at := t.before(p.Range.Start)
	in := indentOf(t.line(at.Line))
	return one("Add 'pass'", insert(at, "\n"+in+"    pass"))
}

// ---- types and functions --------------------------------------------------------------

var (
	awaitRe  = regexp.MustCompile(`^'await' expressions are only allowed|^"await" allowed only within async function`)
	arrowRe  = regexp.MustCompile(`(?:\([^()]*\)|[\w$]+)(?:\s*:\s*[^=(){}]+)?\s*=>`)
	methodRe = regexp.MustCompile(`^\s*(?:(?:public|private|protected|static|override|export|default)\s+)*([\w$#]+)\s*(?:<[^>]*>)?\([^;]*\)[^;=]*\{\s*$`)
	control  = map[string]bool{"if": true, "for": true, "while": true, "switch": true, "catch": true, "function": true, "with": true}
)

// makeAsync puts async before the function around an await.
func makeAsync(t text, p Problem) []Fix {
	if !awaitRe.MatchString(p.Message) {
		return nil
	}
	runeCol := func(l string, b int) int { return len([]rune(l[:b])) }
	put := func(ln, col int) []Fix {
		return one("Make the function async", insert(buffer.Pos{Line: ln, Col: col}, "async "))
	}
	in := -1
	for ln := p.Range.Start.Line; ln >= 0; ln-- {
		l := t.line(ln)
		if strings.TrimSpace(l) == "" {
			continue
		}
		w := len(indentOf(l))
		if ln == p.Range.Start.Line {
			in = w
			l = string(t.lines[ln][:min(p.Range.Start.Col, len(t.lines[ln]))])
		} else if w >= in {
			continue
		}
		if t.lang == "python" {
			if i := strings.Index(l, "def "); i >= 0 && strings.TrimSpace(l[:i]) == "" {
				return put(ln, i)
			}
		} else {
			best := -1
			if i := strings.LastIndex(l, "function"); i >= 0 {
				best = i
			}
			if m := arrowRe.FindAllStringIndex(l, -1); len(m) > 0 && m[len(m)-1][0] > best {
				best = m[len(m)-1][0]
			}
			if best >= 0 {
				if strings.HasSuffix(strings.TrimSpace(l[:best]), "async") {
					return nil
				}
				return put(ln, runeCol(l, best))
			}
			if m := methodRe.FindStringSubmatchIndex(l); m != nil && !control[l[m[2]:m[3]]] {
				return put(ln, runeCol(l, m[2]))
			}
		}
		in = w
	}
	return nil
}

var (
	nullRe   = regexp.MustCompile(`is possibly '(?:null|undefined)`)
	assignRe = regexp.MustCompile(`^[\w$.\[\]'"]*\s*(?:[-+*/|&?]{0,2}=[^=>]|\+\+|--)`)
)

func nullSafe(t text, p Problem) []Fix {
	if !isTS(t.lang) || !nullRe.MatchString(p.Message) || p.Range.End.Line >= len(t.lines) {
		return nil
	}
	l := t.lines[p.Range.End.Line]
	if c := p.Range.End.Col; c < len(l) && l[c] == '.' && !assignRe.MatchString(string(l[c:])) {
		return one("Use ?. (skip it when there is nothing)", insert(p.Range.End, "?"))
	}
	return nil
}

var mismatchRe = regexp.MustCompile(`^Type '([\w$\[\]]+)' is not assignable to type '([\w$\[\]]+)'`)

func changeType(t text, p Problem) []Fix {
	f := mismatchRe.FindStringSubmatch(p.Message)
	if f == nil || !isTS(t.lang) || isJS(t.lang) {
		return nil
	}
	l := t.line(p.Range.Start.Line)
	re := regexp.MustCompile(`^\s*(?:export\s+)?(?:const|let|var)\s+[\w$]+\s*:\s*(` + regexp.QuoteMeta(f[2]) + `)\s*=`)
	m := re.FindStringSubmatchIndex(l)
	if m == nil {
		return nil
	}
	col := len([]rune(l[:m[2]]))
	r := buffer.Range{Start: buffer.Pos{Line: p.Range.Start.Line, Col: col}, End: buffer.Pos{Line: p.Range.Start.Line, Col: col + len([]rune(f[2]))}}
	return one("Change the type to '"+f[1]+"'", replace(r, f[1]))
}

// arguments counts what is between the brackets that open at col; -1 when
// they do not close on the line.
func arguments(l []rune, col int) int {
	depth, n, some := 0, 0, false
	var quote rune
	for _, r := range l[col:] {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"' || r == '`':
			quote, some = r, true
		case strings.ContainsRune("([{", r):
			some = some || depth > 0
			depth++
		case strings.ContainsRune(")]}", r):
			if depth--; depth == 0 {
				if some {
					n++
				}
				return n
			}
		case r == ',' && depth == 1:
			n++
		case r != ' ':
			some = true
		}
	}
	return -1
}

func createFunction(t text, p Problem) []Fix {
	w, ok := wanted(t, p)
	if !ok || w.Member || !(isTS(t.lang) || t.lang == "python") {
		return nil
	}
	l := t.lines[w.Range.End.Line]
	if w.Range.End.Col >= len(l) || l[w.Range.End.Col] != '(' {
		return nil
	}
	n := arguments(l, w.Range.End.Col)
	if n < 0 || strings.HasSuffix(strings.TrimSpace(string(l[:w.Range.Start.Col])), "new") {
		return nil
	}
	var args []string
	for i := range n {
		a := "arg" + string(rune('1'+i%9))
		if isTS(t.lang) && !isJS(t.lang) {
			a += ": unknown"
		}
		args = append(args, a)
	}
	title := "Create function '" + w.Name + "'"
	if t.lang != "python" {
		return one(title, insert(t.before(buffer.Pos{Line: len(t.lines)}), "\n\nfunction "+w.Name+"("+strings.Join(args, ", ")+") {\n}"))
	}
	// Python needs it before the code that runs it.
	at := w.Range.Start.Line
	for at > 0 && (strings.TrimSpace(t.line(at)) == "" || indentOf(t.line(at)) != "" || strings.HasPrefix(t.line(at-1), "@")) {
		at--
	}
	return one(title, insert(buffer.Pos{Line: at}, "def "+w.Name+"("+strings.Join(args, ", ")+"):\n    pass\n\n\n"))
}

var (
	moduleRe  = regexp.MustCompile(`^Cannot find module '([^']+)'`)
	typesRe   = regexp.MustCompile("Try `npm i --save-dev (@types/[\\w.-]+)`")
	declareRe = regexp.MustCompile(`^Could not find a declaration file for module '([^']+)'`)
	packageRe = regexp.MustCompile(`^(?:@[a-z0-9][\w.-]*/)?[a-z0-9][\w.-]*$`)
)

func install(t text, p Problem) []Fix {
	if !isTS(t.lang) {
		return nil
	}
	if f := typesRe.FindStringSubmatch(p.Message); f != nil {
		return []Fix{{Title: "Install " + f[1], Install: f[1], Dev: true}}
	}
	name, types := "", false
	if f := moduleRe.FindStringSubmatch(p.Message); f != nil {
		name = f[1]
	} else if f := declareRe.FindStringSubmatch(p.Message); f != nil {
		name, types = f[1], true
	}
	// "a/b" and "@x/a/b" are files in the packages a and @x/a.
	parts := strings.Split(name, "/")
	n := 1
	if strings.HasPrefix(name, "@") {
		n = 2
	}
	name = strings.Join(parts[:min(n, len(parts))], "/")
	if !packageRe.MatchString(name) {
		return nil // a path, an alias or a module of Node itself
	}
	if types {
		name = "@types/" + strings.ReplaceAll(strings.TrimPrefix(name, "@"), "/", "__")
	}
	return []Fix{{Title: "Install " + name, Install: name, Dev: types}}
}

func ignore(t text, p Problem) []Fix {
	ln := p.Range.Start.Line
	l := t.line(ln)
	if !isTS(t.lang) || !p.Error || strings.HasPrefix(strings.TrimSpace(l), "<") {
		return nil
	}
	word := "@ts-expect-error"
	if isJS(t.lang) {
		word = "@ts-ignore"
	}
	return []Fix{{Title: "Ignore with // " + word, Last: true, Edits: []lsp.RuneEdit{insert(buffer.Pos{Line: ln}, indentOf(l)+"// "+word+"\n")}}}
}
