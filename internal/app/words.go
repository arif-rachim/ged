package app

import (
	"fmt"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/highlight"
	"github.com/arif-rachim/ged/internal/lsp"
)

// Without a language server, names already used in the open files are
// suggested.

const (
	// minWord is how much has to be typed before they show by themselves,
	// and the shortest name worth suggesting is one longer.
	minWord = 2
	// wordLines limits the search in huge files to lines near the cursor.
	wordLines = 5000
)

// suggestWords opens the list while typing a name in code. Prose, strings
// and comments only get it on request (Ctrl+Space).
func (m *Model) suggestWords() {
	d := m.doc()
	cur := d.Buf.Cursor
	if !isCode(d.Lang) || cur.Col-wordStart(d.Buf.Line(cur.Line), cur.Col) < minWord {
		return
	}
	if cur.Line < len(d.spans) {
		// The highlighting may not include the letter just typed yet.
		for _, col := range []int{cur.Col - 1, cur.Col - 2} {
			if c := classAt(d.spans[cur.Line], col); c == highlight.Comment || c == highlight.String {
				return
			}
		}
	}
	m.openWords()
}

// openWords shows the names that match the word at the cursor.
func (m *Model) openWords() bool {
	d := m.doc()
	cur := d.Buf.Cursor
	start := wordStart(d.Buf.Line(cur.Line), cur.Col)
	items := m.openFileWords(d, buffer.Pos{Line: cur.Line, Col: start})
	m.lsp.comp = &completion{doc: d, line: cur.Line, start: start, enc: lsp.UTF16, items: items}
	return m.filterCompletion()
}

// openFileWords collects names from d, nearest to at first, then from other
// open files of the same language. The word starting at at is left out.
func (m *Model) openFileWords(d *Document, at buffer.Pos) []lsp.CompletionItem {
	var items []lsp.CompletionItem
	seen := map[string]bool{}
	scan := func(doc *Document, l int) {
		if l < 0 || l >= doc.Buf.LineCount() {
			return
		}
		line := doc.Buf.Line(l)
		for i := 0; i < len(line); i++ {
			if !isWordRune(line[i]) {
				continue
			}
			s := i
			for i < len(line) && isWordRune(line[i]) {
				i++
			}
			w := string(line[s:i])
			if i-s <= minWord || seen[w] || (line[s] >= '0' && line[s] <= '9') || (doc == d && at == buffer.Pos{Line: l, Col: s}) {
				continue
			}
			if l < len(doc.spans) {
				if c := classAt(doc.spans[l], s); isCode(doc.Lang) && (c == highlight.Comment || c == highlight.String) {
					continue
				}
			}
			seen[w] = true
			items = append(items, lsp.CompletionItem{Label: w, SortText: fmt.Sprintf("%06d", len(items))})
		}
	}
	for n := 0; n <= wordLines; n++ {
		scan(d, at.Line-n)
		if n > 0 {
			scan(d, at.Line+n)
		}
	}
	for _, o := range m.docs {
		if o == d || (o.Lang != d.Lang && (!isCode(o.Lang) || o.Lang.Server != d.Lang.Server)) {
			continue
		}
		for l := 0; l < min(o.Buf.LineCount(), wordLines); l++ {
			scan(o, l)
		}
	}
	return items
}
