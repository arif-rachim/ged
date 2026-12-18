package fixes

import (
	"regexp"
	"strings"

	"github.com/arif-rachim/ged/internal/buffer"
)

// Checks for languages whose servers do not find these mistakes, or that
// have no server.

// Checks reports whether Check knows a language.
func Checks(lang string) bool { return lang == "xml" || lang == "html" || lang == "makefile" }

// Check finds mistakes in a text.
func Check(lang string, lines []string) []Problem {
	switch lang {
	case "xml", "html":
		return checkTags(lines, lang == "html")
	case "makefile":
		return checkMakefile(lines)
	}
	return nil
}

var (
	// void elements have no end; the end of optional ones may be left out.
	void     = set("area base br col embed hr img input link meta param source track wbr")
	optional = set("html head body p li dt dd option optgroup tr td th thead tbody tfoot colgroup caption rt rp")
)

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, x := range strings.Fields(s) {
		m[x] = true
	}
	return m
}

type tag struct {
	name  string
	r     buffer.Range // the name
	start buffer.Pos   // the "<"
	end   buffer.Pos   // after ">"
}

const (
	msgUnclosed = " is never closed"
	msgNoOpen   = " closes nothing"
	msgTypo     = " should close "
)

// checkTags pairs start and end tags.
func checkTags(lines []string, html bool) []Problem {
	var out []Problem
	var stack []tag
	report := func(g tag, msg string) { out = append(out, Problem{Range: g.r, Message: msg, Error: !html}) }
	scanTags(lines, html, func(g tag, closing, alone bool) {
		key := g.name
		if html {
			key = strings.ToLower(key)
		}
		if !closing {
			if !alone && !(html && void[key]) {
				stack = append(stack, g)
			}
			return
		}
		same := func(x string) bool { return x == g.name || html && strings.EqualFold(x, g.name) }
		for i := len(stack) - 1; i >= 0; i-- {
			if !same(stack[i].name) {
				continue
			}
			for _, s := range stack[i+1:] {
				if !html || !optional[strings.ToLower(s.name)] {
					report(s, "<"+s.name+">"+msgUnclosed)
				}
			}
			stack = stack[:i]
			return
		}
		if n := len(stack); n > 0 && distance(stack[n-1].name, g.name) <= max(1, len(g.name)/3) {
			report(g, "</"+g.name+">"+msgTypo+"<"+stack[n-1].name+">")
			stack = stack[:n-1]
			return
		}
		if !(html && (void[key] || key == "p")) {
			report(g, "</"+g.name+">"+msgNoOpen)
		}
	})
	for _, s := range stack {
		if !html || !optional[strings.ToLower(s.name)] {
			report(s, "<"+s.name+">"+msgUnclosed)
		}
	}
	return out
}

// scanTags calls fn for every tag, skipping comments, CDATA, declarations
// and the contents of script and style.
func scanTags(lines []string, html bool, fn func(g tag, closing, alone bool)) {
	var rs []rune
	var starts []int
	for _, l := range lines {
		starts = append(starts, len(rs))
		rs = append(append(rs, []rune(l)...), '\n')
	}
	ln := 0
	pos := func(i int) buffer.Pos {
		for ln > 0 && starts[ln] > i {
			ln--
		}
		for ln+1 < len(starts) && starts[ln+1] <= i {
			ln++
		}
		return buffer.Pos{Line: ln, Col: i - starts[ln]}
	}
	has := func(i int, s string) bool {
		return i+len(s) <= len(rs) && string(rs[i:i+len(s)]) == s
	}
	after := func(i int, s string) int {
		for ; i < len(rs); i++ {
			if has(i, s) {
				return i + len(s)
			}
		}
		return len(rs)
	}
	name := func(r rune) bool { return word(r) || strings.ContainsRune("-:.", r) }
	raw := ""
	for i := 0; i < len(rs); {
		if rs[i] != '<' {
			i++
			continue
		}
		if raw != "" {
			if !has(i, "</") || !strings.EqualFold(string(rs[i+2:min(len(rs), i+2+len(raw))]), raw) {
				i++
				continue
			}
			raw = ""
		}
		switch {
		case has(i, "<!--"):
			i = after(i+4, "-->")
			continue
		case has(i, "<![CDATA["):
			i = after(i, "]]>")
			continue
		case has(i, "<?"):
			i = after(i, "?>")
			continue
		case has(i, "<!"):
			i = after(i, ">")
			continue
		}
		at := i
		i++
		closing := i < len(rs) && rs[i] == '/'
		if closing {
			i++
		}
		n := i
		for i < len(rs) && name(rs[i]) {
			i++
		}
		if i == n || rs[n] >= '0' && rs[n] <= '9' {
			continue // "a < b"
		}
		g := tag{name: string(rs[n:i]), start: pos(at)}
		g.r.Start, g.r.End = pos(n), pos(i)
		var quote rune
		for ; i < len(rs) && (quote != 0 || rs[i] != '>'); i++ {
			switch {
			case quote != 0 && rs[i] == quote:
				quote = 0
			case quote == 0 && (rs[i] == '"' || rs[i] == '\''):
				quote = rs[i]
			}
		}
		if i >= len(rs) {
			return // being typed
		}
		alone := rs[i-1] == '/'
		i++
		g.end = pos(i)
		fn(g, closing, alone)
		if k := strings.ToLower(g.name); html && !closing && !alone && (k == "script" || k == "style") {
			raw = k
		}
	}
}

var (
	typoRe     = regexp.MustCompile(`^</[^>]*>` + msgTypo + `<([^>]*)>$`)
	unclosedRe = regexp.MustCompile(`^<([^>]*)>` + msgUnclosed + `$`)
	noOpenRe   = regexp.MustCompile(`^</[^>]*>` + msgNoOpen + `$`)
)

func tags(t text, p Problem) []Fix {
	if t.lang != "xml" && t.lang != "html" {
		return nil
	}
	if f := typoRe.FindStringSubmatch(p.Message); f != nil {
		return one("Change to </"+f[1]+">", replace(p.Range, f[1]))
	}
	if noOpenRe.MatchString(p.Message) {
		l := t.lines[p.Range.Start.Line]
		c := p.Range.End.Col
		for c < len(l) && l[c] != '>' {
			c++
		}
		if c < len(l) && p.Range.Start.Col >= 2 {
			r := buffer.Range{Start: buffer.Pos{Line: p.Range.Start.Line, Col: p.Range.Start.Col - 2}, End: buffer.Pos{Line: p.Range.Start.Line, Col: c + 1}}
			return one("Remove "+t.at(r), replace(r, ""))
		}
		return nil
	}
	f := unclosedRe.FindStringSubmatch(p.Message)
	if f == nil {
		return nil
	}
	// The end goes before the tag that closes something outside of it.
	lines := make([]string, len(t.lines))
	for i := range lines {
		lines[i] = t.line(i)
	}
	depth := 0
	inside := false
	var at *buffer.Pos
	var openEnd buffer.Pos
	scanTags(lines, t.lang == "html", func(g tag, closing, alone bool) {
		switch {
		case at != nil:
		case g.r == p.Range:
			inside, openEnd = true, g.end
		case !inside || alone || t.lang == "html" && (void[strings.ToLower(g.name)] || optional[strings.ToLower(g.name)]):
		case !closing:
			depth++
		case depth > 0:
			depth--
		default:
			at = &g.start
		}
	})
	if !inside {
		return nil
	}
	end := "</" + f[1] + ">"
	if at == nil {
		return one("Add "+end+" at the end", insert(t.before(buffer.Pos{Line: len(t.lines)}), end))
	}
	if at.Line == p.Range.Start.Line || t.before(*at) == openEnd {
		return one("Add "+end, insert(*at, end))
	}
	// On lines of its own: like the start tag.
	if strings.TrimSpace(string(t.lines[at.Line][:at.Col])) == "" {
		return one("Add "+end, insert(buffer.Pos{Line: at.Line}, indentOf(t.line(p.Range.Start.Line))+end+"\n"))
	}
	return one("Add "+end, insert(*at, end))
}

var (
	ruleRe   = regexp.MustCompile(`^[^\s#=:][^=#]*:([^=]|$)`)
	makeVar  = regexp.MustCompile(`^\s+(?:export\s+|override\s+)?[\w.-]+\s*(?:[:+?!]?=|::=)`)
	makeCond = regexp.MustCompile(`^\s+(?:ifeq|ifneq|ifdef|ifndef|else|endif|include|-include|define|endef|export|unexport|vpath)\b|^\s+\$\(`)
)

const msgTab = "Commands must start with a tab, not spaces"

func checkMakefile(lines []string) []Problem {
	var out []Problem
	rule, more := false, false
	for i, l := range lines {
		cont := more
		more = strings.HasSuffix(l, "\\")
		s := strings.TrimSpace(l)
		switch {
		case cont, s == "", s[0] == '#':
		case l[0] == '\t':
		case l[0] != ' ':
			rule = ruleRe.MatchString(l)
		case rule && !makeVar.MatchString(l) && !makeCond.MatchString(l):
			n := len(l) - len(strings.TrimLeft(l, " \t"))
			out = append(out, Problem{Range: buffer.Range{Start: buffer.Pos{Line: i}, End: buffer.Pos{Line: i, Col: n}}, Message: msgTab, Error: true})
		}
	}
	return out
}

func makefileTab(t text, p Problem) []Fix {
	if p.Message != msgTab {
		return nil
	}
	return one("Use a tab", replace(p.Range, "\t"))
}
