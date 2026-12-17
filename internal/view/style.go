// Package view renders buffers, the gutter and the status bar into
// terminal lines.
package view

import (
	"strconv"
	"strings"

	"github.com/arif-rachim/ged/internal/highlight"
)

// Style is a terminal text style. Colours are 256-colour indexes; -1 means
// the terminal default.
type Style struct {
	FG, BG    int
	Bold      bool
	Dim       bool
	Italic    bool
	Underline bool
	Reverse   bool
}

// Plain is the default style.
var Plain = Style{FG: -1, BG: -1}

// SGR returns the escape sequence that sets s from a reset state.
func (s Style) SGR() string {
	var parts []string
	parts = append(parts, "0")
	if s.Bold {
		parts = append(parts, "1")
	}
	if s.Dim {
		parts = append(parts, "2")
	}
	if s.Italic {
		parts = append(parts, "3")
	}
	if s.Underline {
		parts = append(parts, "4")
	}
	if s.Reverse {
		parts = append(parts, "7")
	}
	if s.FG >= 0 {
		parts = append(parts, "38;5;"+strconv.Itoa(s.FG))
	}
	if s.BG >= 0 {
		parts = append(parts, "48;5;"+strconv.Itoa(s.BG))
	}
	return "\x1b[" + strings.Join(parts, ";") + "m"
}

// Reset is the SGR reset sequence.
const Reset = "\x1b[0m"

// Theme holds the colours used by the editor.
type Theme struct {
	// Git: changed lines, and files in the tree.
	GitAdded, GitModified, GitDeleted, GitNew Style

	Note   Style // behind a line: how to repair it
	Sticky int   // background of the lines that stay at the top

	Text      Style
	Syntax    map[highlight.Class]Style
	Gutter    Style
	GutterCur Style
	Selection int // background
	Match     int // background of search matches
	CurMatch  int // background of the current match
	Occur     int // background of other uses of the symbol at the cursor
	Bracket   int // background of the matching bracket
	Status    Style
	StatusDim Style
	Banner    Style
	Panel     Style
	PanelSel  Style
	PanelDim  Style
	PanelHit  Style
	PanelEdge Style // border of menus and popups
	Error     Style
	Warning   Style
	Info      Style
	TabActive Style
	TabIdle   Style
	TabBar    Style // empty part of the tab bar, overflow arrows, counter
	TabDirty  int   // foreground of the unsaved-changes dot
}

// DefaultTheme is a dark theme using the 256-colour palette.
var DefaultTheme = Theme{
	Text: Plain,
	Syntax: map[highlight.Class]Style{
		highlight.Keyword:   {FG: 176, BG: -1},
		highlight.String:    {FG: 114, BG: -1},
		highlight.Comment:   {FG: 245, BG: -1, Italic: true},
		highlight.Number:    {FG: 75, BG: -1},
		highlight.Function:  {FG: 221, BG: -1},
		highlight.Type:      {FG: 80, BG: -1},
		highlight.Operator:  {FG: 252, BG: -1},
		highlight.Punct:     {FG: 250, BG: -1},
		highlight.Builtin:   {FG: 209, BG: -1},
		highlight.Constant:  {FG: 209, BG: -1},
		highlight.Tag:       {FG: 203, BG: -1},
		highlight.Attribute: {FG: 180, BG: -1},
		highlight.Heading:   {FG: 75, BG: -1, Bold: true},
		highlight.Emphasis:  {FG: -1, BG: -1, Italic: true},
		highlight.Error:     {FG: 196, BG: -1},
	},
	Gutter:    Style{FG: 240, BG: -1},
	GutterCur: Style{FG: 250, BG: -1},
	Selection: 24,
	Match:     58,
	CurMatch:  130,
	Occur:     60,
	Bracket:   66,
	Status:    Style{FG: 255, BG: 238},
	StatusDim: Style{FG: 248, BG: 238},
	Banner:    Style{FG: 16, BG: 214},
	Panel:     Style{FG: 252, BG: 235},
	PanelSel:  Style{FG: 255, BG: 25},
	PanelDim:  Style{FG: 244, BG: 235},
	PanelHit:  Style{FG: 214, BG: 235, Bold: true},
	PanelEdge: Style{FG: 110, BG: 235},
	Error:     Style{FG: 196, BG: -1},
	Warning:   Style{FG: 214, BG: -1},
	Info:      Style{FG: 75, BG: -1},

	Sticky:      236,
	Note:        Style{FG: 222, BG: 236, Italic: true},
	GitAdded:    Style{FG: 71, BG: -1},
	GitModified: Style{FG: 68, BG: -1},
	GitDeleted:  Style{FG: 167, BG: -1},
	GitNew:      Style{FG: 173, BG: -1},

	TabActive: Style{FG: 255, BG: 25, Bold: true},
	TabIdle:   Style{FG: 248, BG: 236},
	TabBar:    Style{FG: 244, BG: 234},
	TabDirty:  214,
}
