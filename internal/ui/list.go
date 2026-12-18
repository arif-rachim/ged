package ui

import (
	"strings"

	"github.com/arif-rachim/ged/internal/view"
)

// Item is one row of a List.
type Item struct {
	Badge string // short kind marker shown first
	// BadgeFG colours the badge (0: dimmed text); Icon, when it has a
	// glyph, is drawn after the badge, before the label.
	BadgeFG int
	Icon    view.Icon
	Label   string
	Hits    []int  // rune indexes in Label to emphasise (fuzzy matches)
	Detail  string // dimmed text after the label
	Right   string // dimmed text right-aligned (e.g. key binding)
	Indent  int
	Header  bool // group header; not selectable
	Data    any
}

// List is a scrollable selectable list.
type List struct {
	Items []Item
	Sel   int
	Top   int
}

// SetItems replaces the items and selects the first selectable one.
func (l *List) SetItems(items []Item) {
	l.Items = items
	l.Sel = 0
	l.Top = 0
	l.skipHeaders(1)
}

func (l *List) skipHeaders(dir int) {
	for l.Sel >= 0 && l.Sel < len(l.Items) && l.Items[l.Sel].Header {
		l.Sel += dir
	}
	if l.Sel < 0 || l.Sel >= len(l.Items) {
		// Nothing selectable in that direction: search the other way.
		l.Sel = clamp(l.Sel, 0, len(l.Items)-1)
		for l.Sel >= 0 && l.Sel < len(l.Items) && l.Items[l.Sel].Header {
			l.Sel -= dir
		}
		l.Sel = clamp(l.Sel, 0, len(l.Items)-1)
	}
}

func clamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Move moves the selection by d rows, skipping headers.
func (l *List) Move(d int) {
	if len(l.Items) == 0 {
		return
	}
	l.Sel = clamp(l.Sel+d, 0, len(l.Items)-1)
	dir := 1
	if d < 0 {
		dir = -1
	}
	l.skipHeaders(dir)
}

// Selected returns the selected item or nil.
func (l *List) Selected() *Item {
	if l.Sel < 0 || l.Sel >= len(l.Items) || l.Items[l.Sel].Header {
		return nil
	}
	return &l.Items[l.Sel]
}

// Render draws height rows of width cells.
func (l *List) Render(width, height int, th *view.Theme) []string {
	if l.Sel < l.Top {
		l.Top = l.Sel
	}
	if l.Sel >= l.Top+height {
		l.Top = l.Sel - height + 1
	}
	if l.Top < 0 {
		l.Top = 0
	}
	out := make([]string, 0, height)
	for row := 0; row < height; row++ {
		i := l.Top + row
		if i >= len(l.Items) {
			out = append(out, th.Panel.SGR()+strings.Repeat(" ", width)+view.Reset)
			continue
		}
		out = append(out, renderItem(&l.Items[i], i == l.Sel, width, th))
	}
	return out
}

func renderItem(it *Item, sel bool, width int, th *view.Theme) string {
	base, dim, hit := th.Panel, th.PanelDim, th.PanelHit
	if sel {
		base = th.PanelSel
		dim.BG = base.BG
		hit.BG = base.BG
	}
	if it.Header {
		base.Bold = true
	}
	var sb strings.Builder
	w := 0
	put := func(st view.Style, s string) {
		if w >= width {
			return
		}
		s = view.Fit(s, min(view.StringWidth(s), width-w))
		sb.WriteString(st.SGR())
		sb.WriteString(s)
		w += view.StringWidth(s)
	}
	put(base, strings.Repeat("  ", it.Indent))
	if it.Badge != "" {
		bs := dim
		if it.BadgeFG != 0 {
			bs.FG, bs.Bold = it.BadgeFG, true
		}
		put(bs, it.Badge)
		put(base, " ")
	}
	if it.Icon.Glyph != "" {
		is := base
		is.FG, is.Bold = it.Icon.FG, true
		put(is, it.Icon.Glyph)
		put(base, " ")
	}
	hits := map[int]bool{}
	for _, h := range it.Hits {
		hits[h] = true
	}
	for i, r := range []rune(it.Label) {
		if hits[i] {
			put(hit, string(r))
		} else {
			put(base, string(r))
		}
	}
	if it.Detail != "" {
		put(dim, "  "+it.Detail)
	}
	rw := view.StringWidth(it.Right)
	if it.Right != "" && w+rw+2 <= width {
		put(base, strings.Repeat(" ", width-w-rw))
		put(dim, it.Right)
	}
	if w < width {
		sb.WriteString(base.SGR())
		sb.WriteString(strings.Repeat(" ", width-w))
	}
	sb.WriteString(view.Reset)
	return sb.String()
}
