package app

import (
	"errors"
	"strconv"
	"strings"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/keymap"
	"github.com/arif-rachim/ged/internal/ui"
)

func (m *Model) registerCommands() {
	r := m.cmds
	do := func(f func()) func() error { return func() error { f(); return nil } }

	// File and app.
	r.Register("new-file", "New file", do(m.newFile))
	r.Register("open-folder", "Open Folder…", do(m.openFolderPicker))
	r.Register("recent-projects", "Recent Projects…", do(m.recentProjectsPicker))
	r.Register("run", "Run…", do(m.pickTask))
	r.Register("run-at-cursor", "Run test or script at cursor", do(m.runAtCursor))
	r.Register("rerun", "Run again", do(m.rerun))
	r.Register("stop-task", "Stop", do(m.stopTask))
	r.Register("show-run", "Show output of the last run", do(m.showRun))
	r.Register("next-problem", "Next problem", do(func() { m.gotoProblem(1) }))
	r.Register("show-error-description", "Show error description", do(m.showErrorDescription))
	r.Register("prev-problem", "Previous problem", do(func() { m.gotoProblem(-1) }))
	r.Register("split-right", "Split editor", do(m.splitRight))
	r.Register("unsplit", "Close split", do(m.unsplit))
	r.Register("switch-pane", "Split, or go to the other side", do(m.switchPane))
	r.Register("toggle-inlay-hints", "Show or hide inlay hints", do(m.toggleInlayHints))
	r.Register("toggle-usage-counts", "Show or hide usage counts", do(m.toggleUsageCounts))
	r.Register("toggle-breadcrumbs", "Show or hide breadcrumbs", do(m.toggleBreadcrumbs))
	r.Register("toggle-soft-wrap", "Soft wrap long lines", do(m.toggleSoftWrap))
	r.Register("quick-definition", "Quick definition", do(m.quickDefinition))
	r.Register("fold", "Fold block", do(func() { m.foldLine(m.doc().Buf.Cursor.Line) }))
	r.Register("unfold", "Unfold block", do(func() { m.unfoldLine(m.doc().Buf.Cursor.Line) }))
	r.Register("fold-all", "Fold all", do(m.foldAll))
	r.Register("unfold-all", "Unfold all", do(func() { m.doc().folds.set(nil) }))
	r.Register("git-commit", "Commit", do(m.commitDialog))
	r.Register("git-diff", "Show changes in this file", do(m.gitDiffFile))
	r.Register("git-log", "Commits", do(func() { m.gitLog(false) }))
	r.Register("git-file-log", "Commits of this file", do(func() { m.gitLog(true) }))
	r.Register("git-blame", "Show or hide authors (blame)", do(m.toggleBlame))
	r.Register("show-change", "Show change at cursor", do(m.showChange))
	r.Register("revert-change", "Revert change at cursor", do(m.revertChange))
	r.Register("next-change", "Next change", do(func() { m.gotoChange(1) }))
	r.Register("prev-change", "Previous change", do(func() { m.gotoChange(-1) }))
	r.Register("rename-file", "Rename or move file", do(func() { m.renameFilePrompt(m.targetPath()) }))
	r.Register("delete-file", "Delete file", do(func() { m.deleteFileAsk(m.targetPath()) }))
	r.Register("undo-file-operation", "Undo rename or delete of a file", do(m.undoFileOperation))
	r.Register("local-history", "Local history", do(m.showHistory))
	r.Register("toggle-bookmark", "Set or remove bookmark", do(m.toggleBookmark))
	r.Register("show-bookmarks", "Bookmarks", do(m.showBookmarks))
	r.Register("show-project-problems", "Show problems in project", do(m.showProjectProblems))
	r.Register("show-todos", "Show TODO and FIXME", do(m.showTodos))
	r.Register("save", "Save", m.saveActive)
	r.Register("save-all", "Save all", do(m.saveAll))
	r.Register("quit", "Quit", do(m.requestQuit))
	r.Register("close-tab", "Close tab", do(m.closeActive))
	r.Register("close-other-tabs", "Close other tabs", do(m.closeOtherTabs))
	r.Register("next-tab", "Next tab", do(func() { m.nextTab(1) }))
	r.Register("prev-tab", "Previous tab", do(func() { m.nextTab(-1) }))
	r.Register("move-tab-left", "Move tab left", do(func() { m.moveTab(-1) }))
	r.Register("move-tab-right", "Move tab right", do(func() { m.moveTab(1) }))
	r.Register("switch-tab", "Recent files and open tabs", do(m.switchTabPicker))
	r.Register("reload-from-disk", "Reload file from disk", do(m.reloadActive))

	// Editing.
	r.Register("undo", "Undo", do(func() {
		if !m.doc().Buf.Undo() {
			m.setStatus("Nothing to undo")
		}
	}))
	r.Register("redo", "Redo", do(func() {
		if !m.doc().Buf.Redo() {
			m.setStatus("Nothing to redo")
		}
	}))
	r.Register("copy", "Copy", do(func() { m.copySelection(false) }))
	r.Register("cut", "Cut", do(func() { m.copySelection(true) }))
	r.Register("paste", "Paste", do(m.paste))
	r.Register("select-all", "Select all", do(func() {
		b := m.doc().Buf
		b.Checkpoint()
		b.Anchor = buffer.Pos{}
		b.Cursor = b.End()
	}))
	r.Register("duplicate-line", "Duplicate line or selection", do(m.duplicateLine))
	r.Register("move-lines-up", "Move line up", do(func() { m.moveLines(-1) }))
	r.Register("move-lines-down", "Move line down", do(func() { m.moveLines(1) }))
	r.Register("extend-selection", "Extend selection", do(m.extendSelection))
	r.Register("shrink-selection", "Shrink selection", do(m.shrinkSelection))
	r.Register("select-next-occurrence", "Add cursor at next occurrence", do(func() { m.selectNext(false) }))
	r.Register("unselect-occurrence", "Remove last cursor", do(m.unselectLast))
	r.Register("select-all-occurrences", "Add cursors at all occurrences", do(func() { m.selectNext(true) }))
	r.Register("add-caret-above", "Add cursor above", do(func() { m.addCaretLine(-1) }))
	r.Register("add-caret-below", "Add cursor below", do(func() { m.addCaretLine(1) }))
	r.Register("goto-bracket", "Go to matching bracket", do(m.gotoBracket))
	r.Register("complete-statement", "Complete statement", do(m.completeStatement))
	r.Register("surround-with", "Surround with…", do(m.surroundWith))
	r.Register("join-lines", "Join lines", do(m.joinLines))
	r.Register("toggle-case", "Upper/lower case", do(m.toggleCase))
	r.Register("paste-from-history", "Paste from history…", do(m.pasteFromHistory))
	r.Register("toggle-comment", "Comment/uncomment line", do(m.toggleComment))
	r.Register("newline", "New line", do(m.newline))
	r.Register("backspace", "Delete previous character", do(func() { m.withTagPair(m.backspace) }))
	r.Register("delete", "Delete next character", do(func() { m.withTagPair(m.deleteForward) }))
	r.Register("delete-word-left", "Delete previous word", do(func() { m.deleteWord(true) }))
	r.Register("delete-word-right", "Delete next word", do(func() { m.deleteWord(false) }))
	r.Register("indent", "Indent", do(m.indent))
	r.Register("unindent", "Unindent", do(m.unindent))
	r.Register("escape", "Escape", do(m.escape))

	// Movement.
	moves := []struct {
		name string
		mo   motion
	}{
		{"left", mLeft}, {"right", mRight}, {"up", mUp}, {"down", mDown},
		{"word-left", mWordLeft}, {"word-right", mWordRight}, {"home", mHome}, {"end", mEnd},
		{"page-up", mPageUp}, {"page-down", mPageDown}, {"doc-start", mDocStart}, {"doc-end", mDocEnd},
	}
	for _, mv := range moves {
		mo := mv.mo
		title := strings.ReplaceAll(mv.name, "-", " ")
		r.Register("move-"+mv.name, "Move "+title, do(func() { m.move(mo, false) }))
		r.Register("select-"+mv.name, "Select "+title, do(func() { m.move(mo, true) }))
	}
	r.Register("page-up", "Page up", do(func() { m.move(mPageUp, false) }))
	r.Register("page-down", "Page down", do(func() { m.move(mPageDown, false) }))

	// Search and navigation.
	r.Register("goto-line", "Go to line[:column]", do(m.gotoLinePrompt))
	r.Register("find", "Find in file", do(func() { m.openFind(false) }))
	r.Register("replace", "Replace in file", do(func() { m.openFind(true) }))
	r.Register("next-result", "Next result", do(func() { m.stepResult(1) }))
	r.Register("prev-result", "Previous result", do(func() { m.stepResult(-1) }))
	r.Register("nav-back", "Navigate back", do(m.navBack))
	r.Register("nav-forward", "Navigate forward", do(m.navForward))
	r.Register("find-in-files", "Find in files", do(func() { m.openProjectSearch(false) }))
	r.Register("replace-in-files", "Replace in files", do(func() { m.openProjectSearch(true) }))
	r.Register("undo-replace-in-files", "Undo last replace in files", do(m.undoReplaceInFiles))

	// Code intelligence.
	r.Register("goto-definition", "Go to definition", do(m.gotoDefinition))
	r.Register("goto-implementation", "Go to implementation", do(func() { m.gotoRelated("implementation", "implementations") }))
	r.Register("goto-type", "Go to type definition", do(func() { m.gotoRelated("typeDefinition", "type definition") }))
	r.Register("show-actions", "Fix or refactor (show actions)", do(m.showActions))
	r.Register("parameter-info", "Parameter info", do(m.showSignature))
	r.Register("reformat", "Reformat code", do(m.reformat))
	r.Register("fix-eslint", "Fix with ESLint", do(m.fixWithEslint))
	r.Register("find-usages", "Find usages", do(m.findUsages))
	r.Register("show-callers", "Call hierarchy (who calls this)", do(m.showCallers))
	r.Register("rename-symbol", "Rename symbol", do(m.renameSymbol))
	r.Register("hover", "Show hover info", do(m.hover))
	r.Register("complete", "Show completion suggestions", do(m.triggerCompletion))
	r.Register("show-diagnostics", "Show problems in file", do(m.showDiagnostics))
	r.Register("install-servers", "Install language servers", do(m.showServers))
	r.Register("restart-servers", "Restart language servers", do(m.restartServers))

	// Search Everywhere family.
	r.Register("search-everywhere", "Search Everywhere", do(func() { m.openEverywhere(tabAll, "") }))
	r.Register("goto-file", "Go to file", do(func() { m.openEverywhere(tabFiles, "") }))
	r.Register("goto-class", "Go to class", do(func() { m.openEverywhere(tabClasses, "") }))
	r.Register("goto-symbol", "Go to symbol", do(func() { m.openEverywhere(tabSymbols, "") }))
	r.Register("command-palette", "Find action", do(func() { m.openEverywhere(tabActions, "") }))
	r.Register("file-structure", "File structure", do(m.fileStructure))
	r.Register("toggle-libraries", "Toggle library results", do(m.toggleLibraries))

	// Project tree.
	r.Register("toggle-project-tree", "Project tree (show/focus/hide)", do(m.toggleProjectTree))
	r.Register("reveal-in-project-tree", "Select opened file in project tree", do(func() { m.revealInTree(true) }))

	// Help.
	r.Register("show-menu", "Menu bar", do(m.toggleMenu))
	r.Register("show-shortcuts", "Keyboard shortcuts", do(m.showShortcuts))
}

func (m *Model) escape() {
	b := m.doc().Buf
	switch {
	case m.doc().blockSel() != nil:
		m.doc().block = nil
	case b.HasSelection():
		b.Checkpoint()
		b.Anchor = b.Cursor
	case m.panel != nil:
		m.panel = nil
		m.focus = focusEditor
	case m.find.active:
		m.find.active = false
	default:
		m.status = ""
	}
}

func (m *Model) gotoLinePrompt() {
	d := m.doc()
	m.openPrompt(&prompt{
		input: ui.Input{Prompt: "Go to line[:column]: "},
		onSubmit: func(s string) {
			m.closePrompt()
			line, col, err := parseLineCol(s)
			if err != nil {
				m.setError(err.Error())
				return
			}
			m.recordJump()
			d.Buf.Checkpoint()
			d.Buf.SetCursor(buffer.Pos{Line: line - 1, Col: max(0, col-1)}, false)
			d.WantCol = -1
			m.centerCursor(d)
		},
	})
}

// parseLineCol parses "120" or "120:15" (1-based).
func parseLineCol(s string) (int, int, error) {
	s = strings.TrimSpace(s)
	parts := strings.SplitN(s, ":", 2)
	line, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || line < 1 {
		return 0, 0, errors.New("invalid line: " + s)
	}
	col := 1
	if len(parts) == 2 && strings.TrimSpace(parts[1]) != "" {
		col, err = strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || col < 1 {
			return 0, 0, errors.New("invalid column: " + s)
		}
	}
	return line, col, nil
}

// keyHint returns the key of cmd to show: the shortest one this terminal can
// send, if there is a choice.
func (m *Model) keyHint(cmd string) string {
	keys := m.keys.KeysFor(cmd)
	if len(keys) == 0 {
		return ""
	}
	for _, k := range keys {
		if !m.unreliableKey(k) {
			return keymap.Display(k)
		}
	}
	return keymap.Display(keys[0])
}

// unreliableKey reports keys that terminals without the kitty protocol
// cannot tell from others, such as Ctrl+Tab from Tab.
func (m *Model) unreliableKey(k string) bool {
	if m.kitty {
		return false
	}
	switch k {
	case "ctrl+tab", "ctrl+shift+tab", "alt+[", "alt+]", keymap.DoubleShift:
		return true
	}
	return strings.HasPrefix(k, "ctrl+shift+") && len(k) == len("ctrl+shift+a")
}

// CommandTitles lists everything that can be run, title by name, for tests.
func (m *Model) CommandTitles() map[string]string {
	out := map[string]string{}
	for _, c := range m.cmds.All() {
		out[c.Name] = c.Title
	}
	return out
}
