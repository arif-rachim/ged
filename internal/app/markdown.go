package app

import (
	"html"
	"regexp"
	"strings"

	"github.com/arif-rachim/ged/internal/highlight"
	"github.com/arif-rachim/ged/internal/view"
)

// Markdown as language servers write it, drawn for a popup: headings, code
// in colour, lists, links, bold and italic.

// cell is a character with its style.
type cell struct {
	r  rune
	st view.Style
}

var mdList = regexp.MustCompile(`^(\s*)([-*+]|\d+[.)])\s+`)

// renderMarkdown returns lines of at most w cells, with their colours.
func renderMarkdown(text string, w int, th *view.Theme) []string {
	var out []string
	blank := func() {
		if len(out) > 0 && out[len(out)-1] != "" {
			out = append(out, "")
		}
	}
	add := func(cs []cell, hang int) {
		out = append(out, wrapCells(cs, w, hang, th)...)
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		t := strings.TrimSpace(l)
		if fence := codeFence(t); fence != "" {
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence); i++ {
				code = append(code, strings.TrimRight(lines[i], " \t"))
			}
			name, _, _ := strings.Cut(strings.Trim(t, "`~ "), " ")
			for _, cs := range codeCells(strings.Join(code, "\n"), name, th) {
				add(cs, 4)
			}
			continue
		}
		switch {
		case t == "":
			blank()
		case strings.Trim(t, "-") == "" && len(t) >= 3 || strings.Trim(t, "*") == "" && len(t) >= 3 || strings.Trim(t, "_") == "" && len(t) >= 3:
			out = append(out, th.Separator.SGR()+strings.Repeat("─", w))
		case strings.HasPrefix(t, "#") && strings.HasPrefix(strings.TrimLeft(t, "#"), " "):
			blank()
			add(inlineCells(strings.TrimSpace(strings.TrimLeft(t, "#")), th.PanelHead, th), 0)
		case strings.HasPrefix(t, ">"):
			add(append(plainCells("▎ ", th.PanelDim), inlineCells(strings.TrimSpace(t[1:]), th.PanelDim, th)...), 2)
		default:
			if g := mdList.FindStringSubmatch(l); g != nil {
				mark := g[2] + " "
				if strings.ContainsAny(g[2], "-*+") {
					mark = "• "
				}
				head := strings.Repeat(" ", len(g[1])) + mark
				add(append(plainCells(head, th.PanelDim), inlineCells(l[len(g[0]):], th.Panel, th)...), view.StringWidth(head))
				continue
			}
			add(inlineCells(t, th.Panel, th), 0)
		}
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// codeFence is what closes the code block that starts with t, "" for other
// lines.
func codeFence(t string) string {
	for _, f := range []string{"```", "~~~"} {
		if strings.HasPrefix(t, f) && !strings.Contains(t[3:], f) {
			return f
		}
	}
	return ""
}

func plainCells(s string, st view.Style) []cell {
	var out []cell
	for _, r := range s {
		out = append(out, cell{r, st})
	}
	return out
}

func codeCells(code, name string, th *view.Theme) [][]cell {
	var spans [][]highlight.Span
	if h := highlight.New(name); h != nil {
		spans = h.Highlight(code)
	}
	var out [][]cell
	for i, l := range strings.Split(code, "\n") {
		cs := plainCells(l, th.Panel)
		if i < len(spans) {
			for _, s := range spans[i] {
				st, ok := th.Syntax[s.Class]
				if !ok {
					continue
				}
				st.BG = th.Panel.BG
				for k := s.Start; k < s.End && k < len(cs); k++ {
					cs[k].st = st
				}
			}
		}
		out = append(out, cs)
	}
	return out
}

var mdLink = regexp.MustCompile(`^!?\[([^\]]*)\]\([^)]*\)`)

// inlineCells draws `code`, **bold**, *italic* and [links](url).
func inlineCells(s string, st view.Style, th *view.Theme) []cell {
	var out []cell
	word := func(i int) bool { return i >= 0 && i < len(s) && (isWordRune(rune(s[i])) || s[i] >= 0x80) }
	for i := 0; i < len(s); {
		rest := s[i:]
		switch {
		case rest[0] == '\\' && len(rest) > 1 && strings.IndexByte("\\`*_{}[]()#+-.!<>|~&\"'", rest[1]) >= 0:
			out = append(out, cell{rune(rest[1]), st})
			i += 2
			continue
		case rest[0] == '`':
			n := len(rest) - len(strings.TrimLeft(rest, "`"))
			if e := strings.Index(rest[n:], rest[:n]); e > 0 {
				code := st
				code.FG = th.Syntax[highlight.String].FG
				out = append(out, plainCells(strings.TrimSpace(rest[n:n+e]), code)...)
				i += n + e + n
				continue
			}
		case strings.HasPrefix(rest, "**") || strings.HasPrefix(rest, "__"):
			if e := strings.Index(rest[2:], rest[:2]); e > 0 && rest[2] != ' ' {
				bold := st
				bold.Bold = true
				out = append(out, inlineCells(rest[2:2+e], bold, th)...)
				i += e + 4
				continue
			}
		case rest[0] == '*' || rest[0] == '_' && !word(i-1):
			e := strings.IndexByte(rest[1:], rest[0])
			if e > 0 && rest[1] != ' ' && rest[e] != ' ' && (rest[0] == '*' || !word(i+e+2)) {
				it := st
				it.Italic = true
				out = append(out, inlineCells(rest[1:1+e], it, th)...)
				i += e + 2
				continue
			}
		case rest[0] == '[' || strings.HasPrefix(rest, "!["):
			if g := mdLink.FindStringSubmatch(rest); g != nil {
				link := st
				link.FG, link.Underline = th.Info.FG, true
				out = append(out, inlineCells(g[1], link, th)...)
				i += len(g[0])
				continue
			}
		case rest[0] == '&':
			if e := strings.IndexByte(rest, ';'); e > 0 && e < 10 {
				if u := html.UnescapeString(rest[:e+1]); u != rest[:e+1] {
					out = append(out, plainCells(strings.ReplaceAll(u, "\u00a0", " "), st)...)
					i += e + 1
					continue
				}
			}
		case strings.HasPrefix(rest, "<br>") || strings.HasPrefix(rest, "<br/>"):
			out = append(out, cell{' ', st})
			i += strings.IndexByte(rest, '>') + 1
			continue
		}
		r := []rune(rest[:min(len(rest), 4)])[0]
		out = append(out, cell{r, st})
		i += max(1, len(string(r)))
	}
	return out
}

// wrapCells breaks a line into rows of at most w cells; all but the first
// are indented by hang.
func wrapCells(cs []cell, w, hang int, th *view.Theme) []string {
	if w < 4*hang {
		hang = 0
	}
	var out []string
	pad := 0
	for first := true; first || len(cs) > 0; first = false {
		rs := make([]rune, len(cs))
		for i, c := range cs {
			rs[i] = c.r
		}
		n := len(cs)
		if starts := view.Wrap(rs, 4, w-pad, nil); len(starts) > 1 {
			n = max(1, view.RuneColAt(rs, starts[1], 4))
		}
		row := cs[:n]
		for len(row) > 0 && row[len(row)-1].r == ' ' {
			row = row[:len(row)-1]
		}
		var sb strings.Builder
		sb.WriteString(th.Panel.SGR() + strings.Repeat(" ", pad))
		st, x := th.Panel, 0
		for _, c := range row {
			if c.st.BG < 0 {
				c.st.BG = th.Panel.BG
			}
			if c.st != st {
				st = c.st
				sb.WriteString(st.SGR())
			}
			if c.r == '\t' {
				k := view.RuneWidth('\t', x, 4)
				sb.WriteString(strings.Repeat(" ", k))
				x += k
				continue
			}
			sb.WriteRune(c.r)
			x += view.RuneWidth(c.r, x, 4)
		}
		out = append(out, sb.String())
		cs = cs[n:]
		for len(cs) > 0 && cs[0].r == ' ' {
			cs = cs[1:]
		}
		pad = hang
	}
	return out
}
