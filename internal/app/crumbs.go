package app

import (
	"regexp"
	"strings"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/symbols"
	"github.com/arif-rachim/ged/internal/view"
)

// Breadcrumbs: the blocks around the cursor, below the editor as in
// WebStorm: "UserService › login() › if". A click goes there.

type crumb struct {
	line  int
	label string
}

type crumbKey struct {
	doc           *Document
	version, line int
}

type crumbState struct {
	key  crumbKey
	list []crumb
	hits []tabHit // where they are drawn; doc is the index in list
}

func (m *Model) crumbsHeight() int {
	if l := m.doc().Lang; !m.cfg.Breadcrumbs || m.height < 12 || l == lang.Text || l == lang.Markdown || l == lang.Env || l == lang.GoSum {
		return 0
	}
	return 1
}

func (m *Model) crumbs() []crumb {
	d := m.doc()
	s := &m.crumb
	key := crumbKey{d, d.Buf.Version(), d.Buf.Cursor.Line}
	if key == s.key {
		return s.list
	}
	s.key, s.list = key, nil
	line := key.line
	if d.startsClosed(line) { // the end of a block belongs to it
		for l, w := line-1, d.indentOf(line); l >= 0 && line-l < stickyScan; l-- {
			if n := d.indentOf(l); n >= 0 && n <= w {
				line = l
				break
			}
		}
	}
	lines := d.ancestors(line)
	if t := d.Buf.LineString(line); d.startsBlock(line) || len(symbols.Scan(d.Abs, d.Lang.ID, t)) > 0 {
		lines = append(lines, line)
	}
	for _, l := range lines {
		if label := crumbLabel(d, l); label != "" {
			s.list = append(s.list, crumb{l, label})
		}
	}
	return s.list
}

// startsBlock reports a line with deeper ones below it.
func (d *Document) startsBlock(line int) bool {
	w := d.indentOf(line)
	for l := line + 1; w >= 0 && l < d.Buf.LineCount(); l++ {
		if n := d.indentOf(l); n >= 0 {
			return n > w
		}
	}
	return false
}

var (
	crumbTag  = regexp.MustCompile(`^<([\w:.-]+)`)
	crumbWord = regexp.MustCompile(`^(else if|if|else|elif|for|while|do|switch|select|match|try|catch|except|finally|with|case|default|return|then)\b`)
	crumbName = regexp.MustCompile(`^(?:(?:export|default|declare|const|let|var|async|await|public|private|protected|static|readonly|abstract|override|get|set|function\*?|func|def|class|interface|type|enum|struct|new)\s+)*([\w$.#-]+)(\s*(?:<[^>]*>)?\()?`)
)

// crumbLabel names the block that starts on a line.
func crumbLabel(d *Document, line int) string {
	raw := d.Buf.LineString(line)
	t := strings.TrimSpace(raw)
	cut := func(s string) string {
		s = strings.TrimSpace(strings.TrimRight(s, "{([:, "))
		if view.StringWidth(s) > 30 {
			s = strings.TrimSpace(view.Fit(s, 29)) + "…"
		}
		return s
	}
	switch d.Lang {
	case lang.CSS, lang.SCSS:
		return cut(t)
	case lang.JSON, lang.JSONC, lang.YAML:
		key, _, _ := strings.Cut(strings.TrimPrefix(t, "- "), ":")
		return cut(strings.Trim(key, "\"'{[ "))
	}
	if g := crumbTag.FindStringSubmatch(t); g != nil {
		return g[1]
	}
	if hasTags(d.Lang) && !isCode(d.Lang) {
		return ""
	}
	t = strings.TrimLeft(t, "}) ")
	if g := crumbWord.FindString(t); g != "" {
		return g
	}
	if syms := symbols.Scan(d.Abs, d.Lang.ID, raw); len(syms) > 0 {
		if s := syms[0]; s.Kind == symbols.KFunction || s.Kind == symbols.KMethod {
			return s.Name + "()"
		}
		return syms[0].Name
	}
	if g := crumbName.FindStringSubmatch(t); g != nil {
		if g[2] != "" {
			return cut(g[1]) + "()"
		}
		return cut(g[1])
	}
	return ""
}

func (m *Model) renderCrumbs(w int) string {
	th := m.theme
	s := &m.crumb
	s.hits = s.hits[:0]
	dim, name := th.Base, th.Base
	dim.FG, name.FG = th.Unused, th.GutterCur.FG
	list := m.crumbs()
	// The inner ones matter most: drop from the left when it is too long.
	width := func(l []crumb) int {
		n := 1
		for _, c := range l {
			n += view.StringWidth(c.label) + 3
		}
		return n
	}
	first := 0
	for first < len(list)-1 && width(list[first:])+2 > w {
		first++
	}
	var sb strings.Builder
	sb.WriteString(dim.SGR() + " ")
	x := 1
	if first > 0 {
		sb.WriteString("… ")
		x += 2
	}
	for i := first; i < len(list); i++ {
		if i > first {
			sb.WriteString(dim.SGR() + " › ")
			x += 3
		}
		n := view.StringWidth(list[i].label)
		sb.WriteString(name.SGR() + list[i].label)
		s.hits = append(s.hits, tabHit{x0: x, x1: x + n, doc: i})
		x += n
	}
	return view.FitANSI(sb.String(), w, th.Base) + view.Reset
}

func (m *Model) crumbClick(x int) {
	for _, h := range m.crumb.hits {
		if x >= h.x0 && x < h.x1 && h.doc < len(m.crumb.list) {
			d := m.doc()
			m.recordJump()
			d.Buf.Checkpoint()
			d.Buf.SetCursor(d.Buf.SmartHome(buffer.Pos{Line: m.crumb.list[h.doc].line}), false)
			d.WantCol = -1
			m.focus, m.tree.focused = focusEditor, false
			if m.panel != nil {
				m.panel.focused = false
			}
			return
		}
	}
}

func (m *Model) toggleBreadcrumbs() {
	m.cfg.Breadcrumbs = !m.cfg.Breadcrumbs
	m.setStatus("Breadcrumbs " + onOff(m.cfg.Breadcrumbs))
}
