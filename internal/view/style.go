// Package view renders buffers, the gutter and the status bar into
// terminal lines.
package view

import (
	"image/color"
	"strconv"
	"strings"

	"github.com/arif-rachim/ged/internal/highlight"
)

// Style is a terminal text style. A colour is a 256-colour index, an RGB
// colour made with RGB, or -1 for the theme's base colour.
type Style struct {
	FG, BG    int
	Bold      bool
	Dim       bool
	Italic    bool
	Underline bool
	Curly     bool // a wavy underline, as under problems
	UL        int  // underline colour; 0 means the text colour
	Reverse   bool
	Strike    bool
}

// Plain is the default style.
var Plain = Style{FG: -1, BG: -1}

// rgbFlag marks a colour value as 0xRRGGBB rather than a palette index.
const rgbFlag = 1 << 24

// RGB returns the colour value of 0xRRGGBB.
func RGB(hex int) int { return rgbFlag | hex&0xffffff }

// colorSGR is the SGR parameter of colour c; base is 38, 48 or 58.
func colorSGR(base string, c int) string {
	if c&rgbFlag != 0 {
		return base + ";2;" + strconv.Itoa(c>>16&0xff) + ";" + strconv.Itoa(c>>8&0xff) + ";" + strconv.Itoa(c&0xff)
	}
	return base + ";5;" + strconv.Itoa(c)
}

// RGBA returns an RGB colour value as a color.Color, nil for the others.
func RGBA(c int) color.Color {
	if c < 0 || c&rgbFlag == 0 {
		return nil
	}
	return color.RGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 0xff}
}

// Themes are the themes by the name the config file uses.
var Themes = map[string]*Theme{"webstorm-dark": &DefaultTheme, "classic": &ClassicTheme}

// BGParam is the SGR parameter that sets background c (for tests).
func BGParam(c int) string { return colorSGR("48", c) }

// base are the colours -1 stands for, and Reset returns to them.
var base = Plain

// Use makes t's base colours the ones every style and Reset fall back to.
func Use(t *Theme) {
	base = t.Base
	Reset = "\x1b[0m"
	if base.FG >= 0 || base.BG >= 0 {
		Reset = base.SGR()
	}
}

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
	if s.Curly {
		parts = append(parts, "4:3")
	} else if s.Underline {
		parts = append(parts, "4")
	}
	if s.Reverse {
		parts = append(parts, "7")
	}
	if s.Strike {
		parts = append(parts, "9")
	}
	fg, bg := s.FG, s.BG
	if fg < 0 {
		fg = base.FG
	}
	if bg < 0 {
		bg = base.BG
	}
	if fg >= 0 {
		parts = append(parts, colorSGR("38", fg))
	}
	if bg >= 0 {
		parts = append(parts, colorSGR("48", bg))
	}
	if s.UL > 0 && (s.Underline || s.Curly) {
		parts = append(parts, colorSGR("58", s.UL))
	}
	return "\x1b[" + strings.Join(parts, ";") + "m"
}

// Reset returns to the base colours with no attributes.
var Reset = "\x1b[0m"

// Theme holds the colours used by the editor.
type Theme struct {
	// Base are the colours of plain text on the editor background; -1 in
	// any style means these.
	Base     Style
	CaretRow int // background of the cursor's line, -1 for none

	// Git: changed lines, and files in the tree.
	GitAdded, GitModified, GitDeleted, GitNew Style

	Hint   Style // names and types shown inside a line
	Unused int   // colour of code that is never used
	Guide  int   // colour of the indent guides
	// Rainbow are the colours of brackets by depth.
	Rainbow []int

	Note     Style // behind a line: how to repair it
	FoldTail Style // the dots behind a folded line
	Sticky   int   // background of the lines that stay at the top

	Text      Style
	Syntax    map[highlight.Class]Style
	Gutter    Style
	GutterCur Style
	Divider   Style // between the panes, and the tree and the editor
	Selection int   // background
	Match     int   // background of search matches
	CurMatch  int   // background of the current match
	Occur     int   // background of other uses of the symbol at the cursor
	Bracket   int   // background of the matching bracket
	Status    Style
	StatusDim Style
	StatusErr Style
	Banner    Style
	MenuBar   Style // the menu titles
	MenuOpen  Style // the title of the open menu
	Panel     Style
	PanelSel  Style
	PanelDim  Style
	PanelHit  Style
	PanelEdge Style // border of menus and popups
	PanelHead Style // title of a popup or tool window
	PanelTab  Style // the chosen tab in a popup
	Separator Style // lines between groups of a menu
	Chevron   Style // folder arrows in the tree
	// TreeSelIdle is the background of the tree's selected row when the
	// tree does not have the focus.
	TreeSelIdle int
	Error       Style
	Warning     Style
	Info        Style
	TabActive   Style
	TabIdle     Style
	TabBar      Style // empty part of the tab bar, overflow arrows, counter
	TabDirty    int   // foreground of the unsaved-changes dot
	TabUnder    int   // underline of the active tab, -1 for none
}

// WebStorm colours (the "Dark" theme of the new UI).
var (
	wsEditor   = RGB(0x1E1F22)
	wsText     = RGB(0xBCBEC4)
	wsPanel    = RGB(0x2B2D30)
	wsBright   = RGB(0xDFE1E5)
	wsGray     = RGB(0x868A91)
	wsDim      = RGB(0x6F737A)
	wsLine     = RGB(0x393B40)
	wsBorder   = RGB(0x43454A)
	wsSelect   = RGB(0x2E436E)
	wsAccent   = RGB(0x3574F0)
	wsRed      = RGB(0xF75464)
	wsYellow   = RGB(0xF2C55C)
	wsBlue     = RGB(0x548AF7)
	wsCaretRow = RGB(0x26282E)
)

// DefaultTheme looks like WebStorm's dark theme.
var DefaultTheme = Theme{
	Base:     Style{FG: wsText, BG: wsEditor},
	CaretRow: wsCaretRow,
	Text:     Plain,
	Syntax: map[highlight.Class]Style{
		highlight.Keyword:   {FG: RGB(0xCF8E6D), BG: -1},
		highlight.String:    {FG: RGB(0x6AAB73), BG: -1},
		highlight.Comment:   {FG: RGB(0x7A7E85), BG: -1},
		highlight.Number:    {FG: RGB(0x2AACB8), BG: -1},
		highlight.Function:  {FG: RGB(0x56A8F5), BG: -1},
		highlight.Type:      {FG: RGB(0xBCBEC4), BG: -1},
		highlight.Operator:  {FG: RGB(0xBCBEC4), BG: -1},
		highlight.Punct:     {FG: RGB(0xBCBEC4), BG: -1},
		highlight.Builtin:   {FG: RGB(0xCF8E6D), BG: -1},
		highlight.Constant:  {FG: RGB(0xC77DBB), BG: -1},
		highlight.Tag:       {FG: RGB(0xD5B778), BG: -1},
		highlight.Attribute: {FG: RGB(0xBABABA), BG: -1},
		highlight.Heading:   {FG: RGB(0xCF8E6D), BG: -1, Bold: true},
		highlight.Emphasis:  {FG: -1, BG: -1, Italic: true},
		highlight.Error:     {FG: wsRed, BG: -1},
		highlight.Parameter: {FG: RGB(0xB5B6E3), BG: -1},
		highlight.Property:  {FG: RGB(0xC77DBB), BG: -1},
		highlight.TypeParam: {FG: RGB(0x16BAAC), BG: -1},
		highlight.Namespace: {FG: RGB(0xAFBF7E), BG: -1},
	},
	Gutter:    Style{FG: RGB(0x4B5059), BG: -1},
	GutterCur: Style{FG: RGB(0xA1A3AB), BG: -1},
	Divider:   Style{FG: wsLine, BG: -1},
	Selection: RGB(0x214283),
	Match:     RGB(0x32593D),
	CurMatch:  RGB(0x1F6B3A),
	Occur:     RGB(0x373B39),
	Bracket:   RGB(0x3B514D),
	Status:    Style{FG: wsBright, BG: wsPanel},
	StatusDim: Style{FG: wsGray, BG: wsPanel},
	StatusErr: Style{FG: wsRed, BG: wsPanel},
	Banner:    Style{FG: wsBright, BG: RGB(0x25324D)},
	MenuBar:   Style{FG: wsBright, BG: wsPanel},
	MenuOpen:  Style{FG: wsBright, BG: wsBorder},
	Panel:     Style{FG: wsBright, BG: wsPanel},
	PanelSel:  Style{FG: wsBright, BG: wsSelect},
	PanelDim:  Style{FG: wsGray, BG: wsPanel},
	PanelHit:  Style{FG: wsYellow, BG: wsPanel, Bold: true},
	PanelEdge: Style{FG: wsBorder, BG: wsPanel},
	PanelHead: Style{FG: wsBright, BG: wsPanel, Bold: true},
	PanelTab:  Style{FG: wsBright, BG: wsBorder, Bold: true},
	Separator: Style{FG: wsLine, BG: wsPanel},
	Chevron:   Style{FG: wsGray, BG: wsPanel},
	Error:     Style{FG: wsRed, BG: -1},
	Warning:   Style{FG: wsYellow, BG: -1},
	Info:      Style{FG: wsBlue, BG: -1},

	Hint:        Style{FG: wsGray, BG: wsPanel},
	Unused:      RGB(0x6F737A),
	Guide:       RGB(0x313438),
	Rainbow:     []int{RGB(0xE8BA36), RGB(0xC77DBB), RGB(0x54A857), RGB(0x359FF4), RGB(0x5F8C8A)},
	TreeSelIdle: wsBorder,
	Sticky:      wsCaretRow,
	Note:        Style{FG: wsGray, BG: wsPanel},
	FoldTail:    Style{FG: wsGray, BG: wsLine},
	GitAdded:    Style{FG: RGB(0x73BD79), BG: -1},
	GitModified: Style{FG: RGB(0x70AEFF), BG: -1},
	GitDeleted:  Style{FG: wsGray, BG: -1},
	GitNew:      Style{FG: RGB(0xD1675A), BG: -1},

	TabActive: Style{FG: wsBright, BG: -1, Underline: true, UL: wsAccent},
	TabIdle:   Style{FG: RGB(0xA1A3AB), BG: -1},
	TabBar:    Style{FG: wsGray, BG: -1},
	TabDirty:  wsBlue,
	TabUnder:  wsAccent,
}

// ClassicTheme is ged's first theme, in the 256-colour palette.
var ClassicTheme = Theme{
	Base:     Plain,
	CaretRow: -1,
	Text:     Plain,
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
		highlight.Parameter: {FG: 146, BG: -1},
		highlight.Property:  {FG: 182, BG: -1},
		highlight.TypeParam: {FG: 43, BG: -1},
		highlight.Namespace: {FG: 144, BG: -1},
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

	Hint:        Style{FG: 244, BG: 236},
	Unused:      242,
	Guide:       237,
	Rainbow:     []int{221, 176, 114, 75, 73},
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

	MenuBar:     Style{FG: 255, BG: 238},
	MenuOpen:    Style{FG: 255, BG: 25},
	PanelHead:   Style{FG: 255, BG: 25},
	PanelTab:    Style{FG: 255, BG: 25, Bold: true},
	Separator:   Style{FG: 244, BG: 235},
	Divider:     Style{FG: 240, BG: -1},
	Chevron:     Style{FG: 110, BG: 235},
	TreeSelIdle: 238,
	FoldTail:    Style{FG: 250, BG: 238},
	StatusErr:   Style{FG: 203, BG: 238},
	TabUnder:    -1,
}
