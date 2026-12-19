// Package app is the Bubble Tea model that ties buffers, views, panels,
// commands and background services together.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/command"
	"github.com/arif-rachim/ged/internal/config"
	"github.com/arif-rachim/ged/internal/keymap"
	"github.com/arif-rachim/ged/internal/view"
)

// OpenRequest is a file to open at start-up, with an optional position
// (1-based line and column; 0 = unset).
type OpenRequest struct {
	Path      string
	Line, Col int
}

// Options configures a new Model.
type Options struct {
	Root   string
	Config *config.Config
	Files  []OpenRequest
	// NoServices disables file watching, LSP and indexing (tests).
	NoServices bool
	// Now overrides the clock (tests).
	Now func() time.Time
}

type focus int

const (
	focusEditor focus = iota
	focusPanel
)

// Model is the editor state.
type Model struct {
	root  string
	cfg   *config.Config
	keys  *keymap.Keymap
	cmds  *command.Registry
	theme *view.Theme

	docs   []*Document
	active int
	// lastDoc is the previously active tab (preselected by switch-tab).
	lastDoc *Document

	width, height int

	status    string
	statusErr bool
	statusAt  time.Time
	savedFlag time.Time // shows a short "saved" indicator

	clipboard string
	// blockClip is the clipboard text when it was copied as a block.
	blockClip string
	clips     []string // what was copied before, newest first

	prompt *prompt
	picker *picker
	panel  *panel
	focus  focus

	pending []tea.Cmd
	quit    bool

	kitty      bool
	kittyKnown bool
	shift      keymap.DoubleShiftDetector

	send func(tea.Msg)
	now  func() time.Time

	services bool
	// syncCmds runs commands synchronously (tests); results wait in syncQueue.
	syncCmds  bool
	syncQueue []tea.Msg
	files     *fileState
	nav       navHistory
	find      findState
	project   *projectState
	lsp       *lspState
	sym       *symbolState
	tree      *treeState
	menu      menuState
	mouse     mouseState
	occur     occurState
	bookmarks []bookmark
	hadState  bool // the project had a state file
	git       *gitState
	split     splitState
	run       runState
	hint      hintState
	checked   checkKey
	fileUndo  func() error // takes back the last rename or delete
	// tabHits are the tab bar cells of each tab, from the last render.
	tabHits []tabHit
	// followed is the state the viewport last followed the cursor for;
	// the view only snaps back to the cursor when this changes, so the
	// mouse wheel can scroll away from it.
	followed followKey
	// savedTabs and savedActive are the tabs open when the project was
	// last left; reopened when ged starts without files to open.
	savedTabs   []savedTab
	savedActive string
	// nextRoot is the folder to open next as the project (Window).
	nextRoot string
	// pop describes the problems under the mouse or at the cursor.
	pop *problemPop
	// peek is the quick definition popup.
	peek *peekState

	crumb crumbState
	sized bool // the size of the window is known
}

// New creates the model and opens the requested files.
func New(opts Options) *Model {
	cfg := opts.Config
	if cfg == nil {
		cfg = config.Default()
	}
	root := opts.Root
	if root == "" {
		root, _ = os.Getwd()
	}
	root, _ = filepath.Abs(root)
	m := &Model{
		root:     root,
		cfg:      cfg,
		keys:     keymap.Default(),
		cmds:     command.NewRegistry(),
		theme:    &view.DefaultTheme,
		width:    80,
		height:   24,
		now:      opts.Now,
		services: !opts.NoServices,
		send:     func(tea.Msg) {},
	}
	themeErr := ""
	if th, ok := view.Themes[cfg.Theme]; ok {
		m.theme = th
	} else if cfg.Theme != "" {
		themeErr = "Unknown theme " + strconv.Quote(cfg.Theme) + ": use \"webstorm-dark\" or \"classic\""
	}
	view.Use(m.theme)
	if m.now == nil {
		m.now = time.Now
	}
	for k, c := range cfg.Keys {
		if err := m.keys.Bind(k, c); err != nil {
			m.setError("config: " + err.Error())
		}
	}
	m.registerCommands()
	m.initFiles()
	m.initGit()
	m.initProject()
	m.initLSP()
	m.initSymbols()
	m.initTree()
	m.loadProjectState()
	for _, f := range opts.Files {
		m.openAt(f.Path, f.Line, f.Col, false)
	}
	if len(opts.Files) == 0 {
		m.reopenTabs()
	}
	m.restoreHotExit(len(opts.Files) == 0)
	if len(m.docs) == 0 {
		m.docs = append(m.docs, newUntitled())
	}
	if cfg.ProjectTree {
		// Shown from the start; the cursor stays in the editor.
		m.tree.open = true
		m.revealInTree(false)
	}
	if themeErr != "" {
		m.setError(themeErr)
	}
	return m
}

// SetSender gives the model a way to post messages from goroutines
// (tea.Program.Send). Background services start here.
func (m *Model) SetSender(send func(tea.Msg)) {
	m.send = send
	if m.services {
		m.startServices()
	}
}

type kittyTimeoutMsg struct{}
type tickMsg time.Time

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return kittyTimeoutMsg{} }),
		m.tick(),
	)
}

func (m *Model) tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *Model) doc() *Document { return m.docs[m.active] }

// Docs exposes the open documents (tests and main).
func (m *Model) Docs() []*Document { return m.docs }

// Active returns the active document.
func (m *Model) Active() *Document { return m.doc() }

// Status returns the current status message.
func (m *Model) Status() string { return m.status }

func (m *Model) setStatus(s string) {
	m.status, m.statusErr, m.statusAt = s, false, m.now()
}

func (m *Model) setError(s string) {
	m.status, m.statusErr, m.statusAt = s, true, m.now()
}

func (m *Model) cmd(c tea.Cmd) {
	if c == nil {
		return
	}
	if m.syncCmds {
		// Tests: run commands at once and queue their messages.
		if msg := c(); msg != nil {
			m.syncQueue = append(m.syncQueue, msg)
		}
		return
	}
	m.pending = append(m.pending, c)
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var tickCmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		first := !m.sized
		m.sized = true
		m.width, m.height = msg.Width, msg.Height
		if first { // files were opened at a line without knowing the size
			for _, d := range m.docs {
				m.centerCursor(d)
			}
		}
	case tea.KeyboardEnhancementsMsg:
		m.kittyKnown = true
		m.kitty = msg.SupportsKeyDisambiguation()
		if !m.kitty {
			m.kittyHint()
		}
	case kittyTimeoutMsg:
		if !m.kittyKnown {
			m.kittyKnown = true
			m.kittyHint()
		}
	case tea.KeyPressMsg:
		m.handleKey(msg)
	case tea.KeyReleaseMsg:
		// Only presses matter.
	case tea.MouseMsg:
		m.handleMouse(msg)
	case tea.PasteMsg:
		m.handlePaste(msg.Content)
	case tea.FocusMsg:
		m.onFocus()
	case tea.BlurMsg:
		m.onBlur()
	case tickMsg:
		m.onTick(time.Time(msg))
		tickCmd = m.tick()
	case highlightMsg:
		m.onHighlight(msg)
	case FilesChangedMsg:
		m.filesChanged(msg.Paths)
		m.refreshTree()
	default:
		m.handleServiceMsg(msg)
	}
	m.afterUpdate()
	cmds := append(m.pending, tickCmd)
	m.pending = nil
	if m.quit {
		m.shutdown()
		cmds = append(cmds, tea.Quit)
	} else if m.nextRoot != "" {
		m.shutdown() // the Window opens the next project
	}
	return m, tea.Batch(cmds...)
}

func (m *Model) kittyHint() {
	if m.status != "" {
		return // about something the user did already
	}
	m.setStatus("Terminal has no kitty keyboard protocol: use Alt fallbacks for Ctrl+Shift shortcuts (Alt+F, Alt+N, Alt+A...)")
}

func (m *Model) handleKey(msg tea.KeyPressMsg) {
	k := msg.Key()
	if m.shift.Press(k, m.now()) {
		m.closeMenu()
		m.runCommand(m.lookupOr(keymap.DoubleShift))
		return
	}
	if keymap.IsShift(k) || isModifierOnly(k.Code) {
		return
	}
	if m.menu.open {
		m.menuKey(k)
		return
	}
	if m.peek != nil && m.peekKey(keymap.FromTea(k)) {
		return
	}
	m.mouse.restSeq++ // typing: no popup for the mouse
	if p := m.lsp.hover; p != nil && !p.mouse {
		switch keymap.FromTea(k) {
		case "pgdown":
			if p.scroll(p.box.listH) {
				return
			}
		case "pgup":
			if p.scroll(-p.box.listH) {
				return
			}
		}
	}
	if m.lsp.hover != nil || m.pop != nil {
		m.lsp.hover = nil
		m.pop = nil
		if keymap.FromTea(k) == "esc" {
			return
		}
	}
	if m.picker == nil && m.prompt == nil && m.completionKey(keymap.FromTea(k)) {
		if m.lsp.comp == nil {
			m.signatureAfterKey("") // a suggestion may have been accepted
		}
		return
	}
	if m.lsp.sig != nil && m.picker == nil && m.prompt == nil && keymap.FromTea(k) == "esc" {
		m.closeSignature()
		return
	}
	if m.picker != nil {
		m.closeCompletion()
		m.pickerKey(msg)
		return
	}
	if m.prompt != nil {
		m.promptKey(msg)
		return
	}
	if d := m.doc(); d.Banner != bannerNone && m.bannerKey(keymap.FromTea(k)) {
		return
	}
	if m.panel != nil && m.panel.focused && m.panelKey(msg) {
		return
	}
	if m.tree.open && m.tree.focused && m.treeKey(msg) {
		return
	}
	key := keymap.FromTea(k)
	if c, ok := m.keys.Lookup(key); ok {
		if m.runAtCarets(c, "") {
			return
		}
		m.runCommand(c)
		m.completionAfterKey("", c)
		m.signatureAfterKey("")
		return
	}
	if k.Text != "" && k.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModSuper) == 0 {
		if m.runAtCarets("", k.Text) {
			return
		}
		m.withTagPair(func() { m.insertTyped(k.Text) })
		m.completionAfterKey(k.Text, "")
		m.signatureAfterKey(k.Text)
		return
	}
	if key != "" {
		m.setStatus("Unbound key: " + keymap.Display(key))
	}
}

func (m *Model) lookupOr(key string) string {
	c, _ := m.keys.Lookup(key)
	return c
}

func isModifierOnly(r rune) bool {
	switch r {
	case tea.KeyLeftCtrl, tea.KeyRightCtrl, tea.KeyLeftAlt, tea.KeyRightAlt,
		tea.KeyLeftSuper, tea.KeyRightSuper, tea.KeyLeftMeta, tea.KeyRightMeta,
		tea.KeyLeftHyper, tea.KeyRightHyper, tea.KeyCapsLock, tea.KeyNumLock,
		tea.KeyIsoLevel3Shift, tea.KeyIsoLevel5Shift:
		return true
	}
	return false
}

func (m *Model) handlePaste(s string) {
	m.closeMenu()
	m.closeCompletion()
	// Most terminals send a carriage return for every line break.
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	if m.picker != nil || m.prompt != nil { // one line only
		s = strings.ReplaceAll(strings.Trim(s, "\n"), "\n", " ")
	}
	switch {
	case m.picker != nil:
		m.picker.input.Insert(s)
		m.picker.query(m.picker.input.String(), m.picker.tab)
	case m.prompt != nil && !m.prompt.noInput:
		if d := m.prompt.inplace; d != nil && d.renaming.selected {
			m.prompt.onKey("backspace")
		}
		m.prompt.input.Insert(s)
		if m.prompt.onChange != nil {
			m.prompt.onChange(m.prompt.input.String())
		}
	default:
		m.insertBlock(s)
	}
}

// runCommand executes a named command and reports errors in the status bar.
func (m *Model) runCommand(name string) {
	if name == "" {
		return
	}
	if err := m.cmds.Run(name); err != nil {
		m.setError(err.Error())
	}
}

// RunCommand is exported for tests.
func (m *Model) RunCommand(name string) { m.runCommand(name) }

func (m *Model) afterUpdate() {
	if len(m.docs) == 0 {
		m.docs = append(m.docs, newUntitled())
		m.active = 0
	}
	if m.active >= len(m.docs) {
		m.active = len(m.docs) - 1
	}
	m.afterTreeUpdate()
	m.setWrap()
	d := m.doc()
	if fk := m.followNow(); fk != m.followed {
		m.follow(d, fk.h, fk.w)
		m.followed = m.followNow()
	}
	d.colors = m.cfg.ColorPreview
	if o := m.split.other.doc; m.split.on && o != d {
		o.colors = m.cfg.ColorPreview
		m.scheduleHighlight(o)
	}
	m.scheduleHighlight(d)
	m.updateInsight(d)
	m.updateUseCounts(d)
	m.updateOccurrences()
	m.updatePull()
	m.updateGit()
	m.updateCheck()
	m.updateHint()
	m.askInstall()
	m.afterEdit()
}

func (m *Model) followNow() followKey {
	d := m.doc()
	return followKey{doc: d, cursor: d.Buf.Cursor, anchor: d.Buf.Anchor, version: d.Buf.Version(), h: m.editorHeight(), w: m.textWidth()}
}

// ---- layout ----------------------------------------------------------------

func (m *Model) bannerHeight() int {
	if m.doc().Banner != bannerNone {
		return 1
	}
	return 0
}

func (m *Model) panelHeight() int {
	if m.panel == nil {
		return 0
	}
	h := m.height * 2 / 5
	if h < 4 {
		h = 4
	}
	return h
}

func (m *Model) editorHeight() int {
	h := m.height - 2 - m.menuHeight() - m.bannerHeight() - m.crumbsHeight() - m.panelHeight()
	if h < 1 {
		h = 1
	}
	return h
}

func (m *Model) textWidth() int {
	return m.paneWidth() - m.gutterWidth(m.doc()) - m.stripeWidth(m.doc())
}

// View implements tea.Model.
func (m *Model) View() tea.View {
	var v tea.View
	v.AltScreen = true
	v.ReportFocus = true
	v.KeyboardEnhancements.ReportEventTypes = true
	v.KeyboardEnhancements.ReportAllKeysAsEscapeCodes = true
	v.KeyboardEnhancements.ReportAlternateKeys = true
	v.KeyboardEnhancements.ReportAssociatedText = true
	v.WindowTitle = "ged — " + m.doc().Name()
	// The terminal's own colours become the editor's, so every cell that
	// is not painted matches.
	v.BackgroundColor = view.RGBA(m.theme.Base.BG)
	v.ForegroundColor = view.RGBA(m.theme.Base.FG)
	if m.cfg.Mouse {
		// Every move, also without a button: resting on a problem
		// describes it.
		v.MouseMode = tea.MouseModeAllMotion
	}
	if m.width <= 0 || m.height <= 0 {
		return v
	}
	lines, cx, cy := m.render()
	v.SetContent(strings.Join(lines, "\n"))
	if cx >= 0 {
		v.Cursor = tea.NewCursor(cx, cy)
		v.Cursor.Shape = tea.CursorBar
		v.Cursor.Blink = false
	}
	return v
}

// Render returns the screen lines (exported for tests).
func (m *Model) Render() []string {
	l, _, _ := m.render()
	return l
}

func (m *Model) render() ([]string, int, int) {
	th := m.theme
	d := m.doc()
	mw := m.mainWidth()
	lines := make([]string, 0, m.height)
	if m.menuHeight() > 0 {
		lines = append(lines, m.renderMenuBar())
	}
	treeTop := len(lines) // the tree is left of the tabs, as in WebStorm
	lines = append(lines, m.renderTabs())
	if m.bannerHeight() > 0 {
		lines = append(lines, th.Banner.SGR()+view.Fit(" "+m.bannerText(), mw)+view.Reset)
	}
	edTop := len(lines)
	eh := m.editorHeight()
	lines = append(lines, m.renderEditor(eh)...)
	cx, cy := -1, -1
	if (m.focus == focusEditor || m.panel == nil || !m.panel.focused) && !m.tree.focused {
		at, col := d.cursorPlace(d.View.Wrap)
		cx = m.editorX() - m.treeWidth() + m.gutterWidth(d) + col - d.View.Left
		cy = edTop + d.distance(place{d.View.Top, d.View.Sub}, at, d.View.Wrap, eh)
		if cy < edTop+len(m.sticky(d, d.View, eh)) || cy >= edTop+eh {
			cx, cy = -1, -1
		}
	}
	if m.crumbsHeight() > 0 {
		lines = append(lines, m.renderCrumbs(mw))
	}
	if m.panel != nil {
		ph := m.panelHeight()
		title := " " + m.panel.title
		if m.panel.info != "" {
			title += "  " + m.panel.info
		}
		// A tool window: its name in bold, underlined in blue when it has
		// the focus, the rest of the title dimmed.
		hs := th.PanelHead
		if m.panel.focused {
			hs.Underline, hs.UL = true, th.TabUnder
			cx, cy = -1, -1
		}
		name := view.Fit(" "+m.panel.title+" ", min(mw, view.StringWidth(m.panel.title)+2))
		lines = append(lines, hs.SGR()+name+th.PanelDim.SGR()+view.Fit(strings.TrimPrefix(title, " "+m.panel.title), mw-view.StringWidth(name))+view.Reset)
		lines = append(lines, m.panel.list.Render(mw, ph-1, th)...)
	}
	if tw := m.treeWidth(); tw > 0 {
		// The side panel spans everything between the tabs and the status bar.
		tl := m.renderTree(len(lines) - treeTop)
		for i, l := range tl {
			lines[treeTop+i] = l + lines[treeTop+i]
		}
		if cx >= 0 {
			cx += tw
		}
	}
	lines = append(lines, m.renderStatus())
	if m.prompt == nil && m.picker == nil {
		m.renderSignature(lines, cx, cy)
		m.renderHover(lines, cx, cy)
		m.renderProblemPop(lines, cx, cy)
		m.renderPeek(lines, cx, cy)
		m.renderCompletion(lines, cx, cy)
	}
	if p := m.prompt; p != nil && p.inplace != nil && p.inplace == d && d.renaming != nil {
		if cx >= 0 {
			cx += d.renaming.cursorCol(d) - d.visualCol(d.Buf.Cursor.Line, d.Buf.Cursor.Col)
		}
	} else if p != nil {
		cx, cy = m.renderPrompt(lines, edTop, cy)
	}
	if m.picker != nil {
		cx, cy = m.renderPicker(lines, edTop, eh)
	}
	if m.menu.open {
		m.renderMenu(lines)
		cx, cy = -1, -1
	}
	return lines, cx, cy
}

// renderStatus draws the status bar as WebStorm does: where the file is
// on the left ("project › src › file"), messages after it, and the
// cursor, language, branch and servers on the right.
func (m *Model) renderStatus() string {
	th := m.theme
	d := m.doc()
	left := " " + filepath.Base(m.root)
	if d.Untitled() {
		left += " › untitled"
	} else {
		for _, p := range strings.Split(filepath.ToSlash(d.Path), "/") {
			left += " › " + p
		}
	}
	var flags []string
	if d.Buf.Dirty() {
		flags = append(flags, "[+]")
	}
	if d.Conflict {
		flags = append(flags, "[conflict]")
	}
	if d.Deleted {
		flags = append(flags, "[deleted on disk]")
	}
	if d.ReadOnly {
		flags = append(flags, "[RO]")
	}
	if !m.savedFlag.IsZero() && m.now().Sub(m.savedFlag) < 2*time.Second {
		flags = append(flags, "✓saved")
	}
	if len(flags) > 0 {
		left += " " + strings.Join(flags, " ")
	}
	parts := []string{strconv.Itoa(d.Buf.Cursor.Line+1) + ":" + strconv.Itoa(d.Buf.Cursor.Col+1), d.Lang.Name}
	if b := m.git.status.Branch; b != "" {
		parts = append(parts, "git:"+view.Fit(b, min(20, view.StringWidth(b))))
	}
	if s := m.lspStatus(d); s != "" {
		parts = append(parts, s)
	}
	if s := m.indexStatus(); s != "" {
		parts = append(parts, s)
	}
	right := strings.Join(parts, "   ") + " "
	msg := m.status
	if msg == "" {
		msg = m.diagnosticAtCursor()
	}
	if p := m.prompt; p != nil && p.inplace != nil {
		msg = p.input.Prompt + p.input.String() + "   " + p.info()
	}
	lw := view.StringWidth(left)
	rw := view.StringWidth(right)
	mid := m.width - lw - rw
	if mid < 0 {
		left = view.FitLeft(left, max(0, m.width-rw))
		lw = view.StringWidth(left)
		mid = m.width - lw - rw
	}
	ms := th.Status
	if m.statusErr {
		ms = th.StatusErr
	}
	return th.StatusDim.SGR() + left + ms.SGR() + view.Fit(view.Fit("   "+msg, max(0, mid-3)), max(0, mid)) + th.StatusDim.SGR() + view.Fit(right, m.width-lw-max(0, mid)) + view.Reset
}

// ---- opening and switching ---------------------------------------------

func (m *Model) findDoc(abs string) int {
	for i, d := range m.docs {
		if d.Abs == abs {
			return i
		}
	}
	return -1
}

// openAt opens path (switching to it when already open) and moves to the
// 1-based line/col when given. record=true adds the jump to navigation
// history.
func (m *Model) openAt(path string, line, col int, record bool) *Document {
	abs, err := filepath.Abs(path)
	if err != nil {
		m.setError(err.Error())
		return nil
	}
	if record {
		m.recordJump()
	}
	i := m.findDoc(abs)
	if i < 0 {
		d, err := openDocument(m.root, abs)
		if err != nil {
			m.setError(err.Error())
			return nil
		}
		// Replace a pristine untitled buffer.
		if len(m.docs) == 1 && m.docs[0].Untitled() && !m.docs[0].Buf.Dirty() {
			m.docs = m.docs[:0]
		}
		m.docs = append(m.docs, d)
		i = len(m.docs) - 1
		m.onDocOpened(d)
	}
	m.switchTo(i)
	d := m.docs[i]
	m.noteRecentFile(d.Abs)
	if line > 0 {
		c := col - 1
		if c < 0 {
			c = 0
		}
		d.Buf.Checkpoint()
		d.Buf.SetCursor(buffer.Pos{Line: line - 1, Col: c}, false)
		d.WantCol = -1
		m.centerCursor(d)
	}
	return d
}

// goToTab is switchTo for a tab the user chose: navigate back returns.
func (m *Model) goToTab(i int) {
	if i != m.active {
		m.recordJump()
	}
	m.switchTo(i)
}

func (m *Model) switchTo(i int) {
	if i == m.active || i < 0 || i >= len(m.docs) {
		m.active = max(0, min(i, len(m.docs)-1))
		return
	}
	prev := m.docs[m.active]
	m.lastDoc = prev
	m.active = i
	m.onSwitchAway(prev)
}

func (m *Model) closeDoc(i int) {
	d := m.docs[i]
	m.onDocClosed(d)
	m.docs = append(m.docs[:i], m.docs[i+1:]...)
	if m.active >= len(m.docs) {
		m.active = len(m.docs) - 1
	}
	if len(m.docs) == 0 {
		m.docs = append(m.docs, newUntitled())
		m.active = 0
	}
}

func itoa(i int) string { return strconv.Itoa(i) }

func plural(n int, s string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, s)
	}
	if strings.HasSuffix(s, "ch") || strings.HasSuffix(s, "s") || strings.HasSuffix(s, "x") {
		return fmt.Sprintf("%d %ses", n, s)
	}
	return fmt.Sprintf("%d %ss", n, s)
}

// ReportError shows an error in the status bar.
func (m *Model) ReportError(s string) { m.setError(s) }
