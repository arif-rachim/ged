package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/arif-rachim/ged/internal/symbols"
	"github.com/arif-rachim/ged/internal/ui"
	"github.com/arif-rachim/ged/internal/view"
)

// maxTabLabel caps one tab's label width; longer names are cut with "…".
const maxTabLabel = 32

// tabLabels returns the label of every open document. Documents that share
// a file name get as many parent directories as it takes to tell them
// apart ("a/index.ts", "b/index.ts").
func (m *Model) tabLabels() []string {
	parts := make([][]string, len(m.docs))
	depth := make([]int, len(m.docs))
	labels := make([]string, len(m.docs))
	for i, d := range m.docs {
		if d.Untitled() {
			labels[i] = "untitled"
			continue
		}
		parts[i] = strings.Split(filepath.ToSlash(d.Path), "/")
		depth[i] = 1
	}
	label := func(i int) string {
		p := parts[i]
		k := min(depth[i], len(p))
		return strings.Join(p[len(p)-k:], "/")
	}
	for {
		for i := range m.docs {
			if parts[i] != nil {
				labels[i] = label(i)
			}
		}
		seen := map[string][]int{}
		for i, l := range labels {
			if parts[i] != nil {
				seen[l] = append(seen[l], i)
			}
		}
		grew := false
		for _, ix := range seen {
			if len(ix) < 2 {
				continue
			}
			for _, i := range ix {
				if depth[i] < len(parts[i]) {
					depth[i]++
					grew = true
				}
			}
		}
		if !grew {
			return labels
		}
	}
}

type tabCell struct {
	icon  view.Icon
	name  string
	dirty bool
	width int // " TS name × "
}

// renderTabs draws the tab bar: one tab per open file, the active tab
// highlighted, a dot on tabs with unsaved changes, arrows with counts when
// tabs do not fit, and "active/total" on the right.
func (m *Model) renderTabs() string {
	th := m.theme
	width := m.mainWidth()
	labels := m.tabLabels()
	cells := make([]tabCell, len(m.docs))
	for i, d := range m.docs {
		name := labels[i]
		if view.StringWidth(name) > maxTabLabel {
			name = "…" + view.FitLeft(name, maxTabLabel-1)
		}
		if d.Deleted {
			name += " ✗"
		}
		c := tabCell{icon: view.FileIcon(d.Path), name: name, dirty: d.Buf.Dirty()}
		c.width = 7 + view.StringWidth(name)
		cells[i] = c
	}

	counter := ""
	if len(m.docs) > 1 {
		counter = " " + strconv.Itoa(m.active+1) + "/" + strconv.Itoa(len(m.docs)) + " "
	}
	avail := width - view.StringWidth(counter)
	if avail < 10 {
		counter, avail = "", width
	}

	// Pick the visible window [lo, hi] around the active tab.
	total := 0
	for _, c := range cells {
		total += c.width + 1 // separator
	}
	lo, hi := 0, len(cells)-1
	if total > avail {
		const arrow = 5 // "‹12 " / " 12›"
		room := avail - 2*arrow
		lo, hi = m.active, m.active
		used := cells[m.active].width + 1
		for {
			grew := false
			if hi+1 < len(cells) && used+cells[hi+1].width+1 <= room {
				hi++
				used += cells[hi].width + 1
				grew = true
			}
			if lo > 0 && used+cells[lo-1].width+1 <= room {
				lo--
				used += cells[lo].width + 1
				grew = true
			}
			if !grew {
				break
			}
		}
	}

	var sb strings.Builder
	w := 0
	m.tabHits = m.tabHits[:0]
	put := func(st view.Style, s string) {
		sb.WriteString(st.SGR() + s)
		w += view.StringWidth(s)
	}
	if lo > 0 {
		put(th.TabBar, "‹"+strconv.Itoa(lo)+" ")
		m.tabHits = append(m.tabHits, tabHit{x0: 0, x1: w, doc: lo - 1})
	}
	for i := lo; i <= hi; i++ {
		c := cells[i]
		st := th.TabIdle
		if i == m.active {
			st = th.TabActive
		}
		x0 := w
		if w+c.width > avail { // the last one, cut
			put(st, view.Fit(" "+c.icon.Glyph+" "+c.name, max(0, avail-w)))
			m.tabHits = append(m.tabHits, tabHit{x0: x0, x1: w, doc: i})
			break
		}
		// An unsaved file shows a dot where the close button is.
		close, cs := "×", st
		cs.FG = th.TabBar.FG
		if c.dirty {
			close, cs.FG = "●", th.TabDirty
		}
		is := st
		is.FG, is.Bold = c.icon.FG, true
		put(st, " ")
		put(is, c.icon.Glyph)
		put(st, " "+c.name+" ")
		cx := w
		put(cs, close)
		put(st, " ")
		m.tabHits = append(m.tabHits, tabHit{x0: x0, x1: w, close: cx, doc: i})
	}
	right := ""
	if hi < len(cells)-1 {
		right = " " + strconv.Itoa(len(cells)-1-hi) + "›"
	}
	pad := max(0, avail-w-view.StringWidth(right))
	put(th.TabBar, strings.Repeat(" ", pad))
	if right != "" {
		x0 := w
		put(th.TabBar, right)
		m.tabHits = append(m.tabHits, tabHit{x0: x0, x1: w, doc: hi + 1})
	}
	if counter != "" {
		put(th.TabBar, counter)
	}
	if w < width {
		put(th.TabBar, strings.Repeat(" ", width-w))
	}
	return sb.String() + view.Reset
}

// ---- tab commands ------------------------------------------------------

func (m *Model) nextTab(delta int) {
	n := len(m.docs)
	m.goToTab(((m.active+delta)%n + n) % n)
}

// moveTab moves the active tab one place left (-1) or right (+1).
func (m *Model) moveTab(delta int) {
	j := m.active + delta
	if j < 0 || j >= len(m.docs) {
		return
	}
	m.docs[m.active], m.docs[j] = m.docs[j], m.docs[m.active]
	m.active = j
}

// closeOtherTabs closes every tab except the active one. Tabs with unsaved
// changes stay open so nothing is lost.
func (m *Model) closeOtherTabs() {
	keep := m.doc()
	kept := 0
	for i := len(m.docs) - 1; i >= 0; i-- {
		d := m.docs[i]
		if d == keep {
			continue
		}
		if d.Buf.Dirty() {
			kept++
			continue
		}
		m.closeDoc(i)
	}
	m.active = m.findDocPtr(keep)
	if kept > 0 {
		m.setStatus("Kept " + plural(kept, "tab") + " with unsaved changes open")
	}
}

// switchTabPicker lists the open tabs in a popup; typing filters them.
func (m *Model) switchTabPicker() {
	p := &picker{title: "Recent files"}
	p.input.Prompt = "› "
	p.query = func(q string, _ int) {
		labels := m.tabLabels()
		var items []ui.Item
		sel := 0
		for i, d := range m.docs {
			r := symbols.Match(q, labels[i])
			if q != "" && r.Tier == symbols.TierNone {
				continue
			}
			badge := " "
			if d.Buf.Dirty() {
				badge = "●"
			}
			detail := filepath.Dir(d.Path)
			if d.Untitled() || detail == "." {
				detail = ""
			}
			if d == m.lastDoc {
				sel = len(items) // Enter goes back to the previous tab
			}
			items = append(items, ui.Item{Badge: badge, BadgeFG: m.theme.TabDirty, Icon: view.FileIcon(d.Path), Label: labels[i], Hits: r.Positions, Detail: detail, Right: strconv.Itoa(i + 1), Data: d})
		}
		n := len(items)
		for _, f := range m.sym.recentFiles {
			rel := relPath(m.root, f)
			r := symbols.Match(q, rel)
			if m.findDoc(f) >= 0 || (q != "" && r.Tier == symbols.TierNone) {
				continue
			}
			if _, err := os.Stat(f); err != nil {
				continue
			}
			if len(items) == n && n > 0 {
				items = append(items, ui.Item{Header: true, Label: "Closed"})
			}
			items = append(items, ui.Item{Badge: " ", Icon: view.FileIcon(rel), Label: rel, Hits: r.Positions, Data: f})
		}
		p.list.SetItems(items)
		if q == "" {
			p.list.Sel = sel
		}
	}
	p.accept = func(it *ui.Item, _ bool) {
		if f, ok := it.Data.(string); ok {
			m.openAt(f, 0, 0, true)
		}
		if d, ok := it.Data.(*Document); ok {
			if i := m.findDocPtr(d); i >= 0 {
				m.goToTab(i)
			}
		}
	}
	m.openPicker(p)
}
