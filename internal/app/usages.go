package app

import (
	"context"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/highlight"
	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/search"
	"github.com/arif-rachim/ged/internal/symbols"
	"github.com/arif-rachim/ged/internal/ui"
)

// Find usages lists every use of a symbol by file and, inside a file, by the
// function or class around it. Without a language server it is a whole-word
// search in files of the same language family, minus comments. That matches
// names, not meaning, so the panel title says "text match".

type usage struct {
	resultTarget
	text  string // the line
	owner string // enclosing function or class; "" at the top level
	def   bool   // the definition itself
}

type usagesMsg struct {
	word  string
	exact bool // from a language server
	list  []usage
	err   error
}

// isCode reports languages with functions, variables and classes.
func isCode(l *lang.Language) bool {
	switch l {
	case lang.JavaScript, lang.JSX, lang.TypeScript, lang.TSX, lang.Python, lang.Go, lang.Bash:
		return true
	}
	return false
}

// symbolAt returns the name at p when it can be a function, variable, method
// or class: not a keyword, number, or part of a string or comment.
func (m *Model) symbolAt(d *Document, p buffer.Pos) string {
	r := d.Buf.WordAt(p)
	if r.Empty() || !isCode(d.Lang) {
		return ""
	}
	word := d.Buf.TextRange(r)
	if unicode.IsDigit([]rune(word)[0]) {
		return ""
	}
	if p.Line < len(d.spans) {
		switch classAt(d.spans[p.Line], r.Start.Col) {
		case highlight.Keyword, highlight.String, highlight.Comment, highlight.Number:
			return ""
		}
	}
	return word
}

func classAt(spans []highlight.Span, col int) highlight.Class {
	for _, s := range spans {
		if col >= s.Start && col < s.End {
			return s.Class
		}
	}
	return highlight.Plain
}

// dirtyTexts are the unsaved texts of open files, which win over the disk.
func (m *Model) dirtyTexts() map[string]string {
	out := map[string]string{}
	for _, d := range m.docs {
		if !d.Untitled() && d.Buf.Dirty() {
			out[d.Abs] = d.Buf.Text()
		}
	}
	return out
}

// textUsages searches for the word at the cursor by name.
func (m *Model) textUsages(word string) {
	if word == "" {
		m.setStatus("No symbol at the cursor")
		return
	}
	root, family, dirty := m.root, m.doc().Lang, m.dirtyTexts()
	o := search.ProjectOptions{Options: search.Options{CaseSensitive: true, WholeWord: true}, IgnoreDirs: m.cfg.IgnoreDirs}
	m.setStatus("Finding usages of " + word + "…")
	m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := search.Project(ctx, root, word, o)
		if err != nil && !errors.Is(err, search.ErrTooMany) {
			return usagesMsg{err: err}
		}
		related := func(p string) bool {
			l := lang.Detect(p, "")
			return l == family || (isCode(l) && l.Server == family.Server)
		}
		var ts []resultTarget
		for _, r := range res {
			if _, open := dirty[r.Path]; !open && related(r.Path) {
				ts = append(ts, resultTarget{abs: r.Path, line: r.Line, col: r.Col, endCol: r.EndCol})
			}
		}
		for p, text := range dirty {
			rel, err := filepath.Rel(root, p)
			if err != nil || strings.HasPrefix(rel, "..") || !related(p) {
				continue
			}
			ms, _ := search.FindAll(text, word, o.Options)
			li := search.NewLineIndex(text)
			for _, mt := range ms {
				l, c := li.Pos(mt.Start)
				_, ec := li.Pos(mt.End)
				ts = append(ts, resultTarget{abs: p, line: l, col: c, endCol: ec})
			}
		}
		return usagesMsg{word: word, list: describeUsages(word, ts, dirty, true)}
	})
}

// serverUsages shows the references a language server found.
func (m *Model) serverUsages(word string, ts []resultTarget) {
	dirty := m.dirtyTexts()
	m.cmd(func() tea.Msg {
		return usagesMsg{word: word, exact: true, list: describeUsages(word, ts, dirty, false)}
	})
}

// describeUsages adds the line and the enclosing symbol to every target, in
// file order. Matches inside comments are dropped when asked to.
func describeUsages(word string, ts []resultTarget, dirty map[string]string, dropComments bool) []usage {
	sort.SliceStable(ts, func(i, j int) bool {
		a, b := ts[i], ts[j]
		if a.abs != b.abs {
			return a.abs < b.abs
		}
		if a.line != b.line {
			return a.line < b.line
		}
		return a.col < b.col
	})
	var out []usage
	for i := 0; i < len(ts); {
		abs := ts[i].abs
		text, ok := dirty[abs]
		if !ok {
			data, _ := readFileLimited(abs)
			text = strings.ReplaceAll(string(data), "\r\n", "\n")
		}
		lines := strings.Split(text, "\n")
		l := lang.Detect(abs, lines[0])
		syms := symbols.Scan(abs, l.ID, text)
		var spans [][]highlight.Span
		if dropComments {
			if h := highlight.New(l.Lexer); h != nil {
				spans = h.Highlight(text)
			}
		}
		for ; i < len(ts) && ts[i].abs == abs; i++ {
			t := ts[i]
			if t.line >= len(lines) || (t.line < len(spans) && classAt(spans[t.line], t.col) == highlight.Comment) {
				continue
			}
			u := usage{resultTarget: t, text: lines[t.line]}
			u.owner, u.def = enclosing(word, t, lines, syms)
			out = append(out, u)
		}
	}
	return out
}

func lineIndent(s string) int { return len(s) - len(strings.TrimLeft(s, " \t")) }

// enclosing finds the function or class around t: the closest one above that
// is indented less. Scanned symbols have no end, and code in every supported
// language is indented inside its function.
func enclosing(word string, t resultTarget, lines []string, syms []symbols.Symbol) (owner string, def bool) {
	best := -1
	for i, s := range syms {
		if s.Line == t.line && s.Col == t.col && s.Name == word {
			return "", true
		}
		if s.Line >= len(lines) || !(s.Kind == symbols.KFunction || s.Kind == symbols.KMethod || s.Kind.IsClassLike()) {
			continue
		}
		inside := s.Line == t.line && s.Col < t.col ||
			s.Line < t.line && lineIndent(lines[s.Line]) < lineIndent(lines[t.line])
		if inside && (best < 0 || s.Line >= syms[best].Line) {
			best = i
		}
	}
	if best < 0 {
		return "", false
	}
	s := syms[best]
	if s.Container != "" {
		return s.Container + "." + s.Name, false
	}
	return s.Name, false
}

func (m *Model) onUsages(msg usagesMsg) {
	if msg.err != nil {
		m.setError("usages: " + msg.err.Error())
		return
	}
	// Files in order; inside a file top-level uses come first, then one
	// group per function or class. Definitions are not uses.
	type file struct {
		abs    string
		owners []string
		uses   map[string][]usage
		n      int
	}
	var files []*file
	total := 0
	for _, u := range msg.list {
		if u.def {
			continue
		}
		if len(files) == 0 || files[len(files)-1].abs != u.abs {
			files = append(files, &file{abs: u.abs, uses: map[string][]usage{}})
		}
		f := files[len(files)-1]
		if f.uses[u.owner] == nil && u.owner != "" {
			f.owners = append(f.owners, u.owner)
		}
		f.uses[u.owner] = append(f.uses[u.owner], u)
		f.n++
		total++
	}
	var items []ui.Item
	add := func(uses []usage, indent int) {
		for _, u := range uses {
			it := resultItem(searchResultFor(u.resultTarget, u.text))
			it.Indent = indent
			items = append(items, it)
		}
	}
	for _, f := range files {
		items = append(items, ui.Item{Header: true, Label: relPath(m.root, f.abs), Detail: plural(f.n, "usage")})
		add(f.uses[""], 1)
		for _, o := range f.owners {
			items = append(items, ui.Item{Header: true, Label: o, Indent: 1})
			add(f.uses[o], 2)
		}
	}
	info := plural(total, "usage") + " in " + plural(len(files), "file")
	if total == 0 {
		items = []ui.Item{{Label: "No usages found"}}
	}
	title := "Usages of " + msg.word
	if !msg.exact {
		title += " (text match)"
	}
	m.showResults(title, info, items)
	m.setStatus(info)
}
