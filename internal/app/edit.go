package app

import (
	"strings"
	"unicode/utf8"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/view"
)

// ---- text input -------------------------------------------------------------

var closers = map[string]string{"(": ")", "[": "]", "{": "}", "\"": "\"", "'": "'", "`": "`"}

// insertTyped inserts typed text, merging consecutive keystrokes into one
// undo step. It auto-closes brackets and types over closing ones.
func (m *Model) insertTyped(s string) {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	b := d.Buf
	if bs := d.blockSel(); bs != nil {
		m.blockReplace(d, bs, s)
		return
	}
	if b.HasSelection() {
		b.Checkpoint()
		b.BeginGroup("")
		sel := b.Selection()
		// Wrap the selection in brackets/quotes.
		if c, ok := closers[s]; ok {
			text := b.TextRange(sel)
			end := b.Replace(sel, s+text+c)
			b.SetCursor(buffer.Pos{Line: end.Line, Col: end.Col - 1}, false)
			b.Anchor = buffer.Pos{Line: sel.Start.Line, Col: sel.Start.Col + 1}
			b.Checkpoint()
			return
		}
		b.Delete(sel)
		b.SetCursor(sel.Start, false)
	}
	b.BeginGroup("type")
	cur := b.Cursor
	line := b.Line(cur.Line)
	next := ""
	if cur.Col < len(line) {
		next = string(line[cur.Col])
	}
	// Type over an auto-inserted closer.
	if utf8.RuneCountInString(s) == 1 && next == s && strings.Contains(")]}\"'`", s) {
		b.SetCursor(buffer.Pos{Line: cur.Line, Col: cur.Col + 1}, false)
		return
	}
	end := b.Insert(cur, s)
	if c, ok := closers[s]; ok && m.shouldAutoClose(d, cur, s, next) {
		b.Insert(end, c)
	}
	b.SetCursor(end, false)
	d.WantCol = -1
}

func (m *Model) shouldAutoClose(d *Document, at buffer.Pos, open, next string) bool {
	if d.Lang == lang.Text || d.Lang == lang.Markdown {
		return false
	}
	if next != "" && !strings.ContainsAny(next, " \t)]};,") {
		return false
	}
	if open == "'" || open == "\"" || open == "`" {
		// Not after a word character (it's an apostrophe or a closing quote).
		if at.Col > 0 {
			prev := d.Buf.Line(at.Line)[at.Col-1]
			if prev == '_' || prev >= '0' && prev <= '9' || prev >= 'a' && prev <= 'z' || prev >= 'A' && prev <= 'Z' || prev == '\\' {
				return false
			}
		}
	}
	return true
}

// insertBlock inserts pasted or multi-line text as one undo step.
func (m *Model) insertBlock(s string) {
	d := m.doc()
	if m.readOnlyGuard(d) || s == "" {
		return
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if m.blockPaste(d, s) {
		return
	}
	b := d.Buf
	b.Checkpoint()
	b.BeginGroup("")
	if b.HasSelection() {
		sel := b.Selection()
		b.Delete(sel)
		b.SetCursor(sel.Start, false)
	}
	end := b.Insert(b.Cursor, s)
	b.SetCursor(end, false)
	b.Checkpoint()
	d.WantCol = -1
}

func (m *Model) readOnlyGuard(d *Document) bool {
	if d.ReadOnly {
		m.setError("File is read-only")
		return true
	}
	return false
}

// newline inserts a line break with auto-indent.
func (m *Model) newline() {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	b := d.Buf
	b.Checkpoint()
	b.BeginGroup("")
	if b.HasSelection() {
		sel := b.Selection()
		b.Delete(sel)
		b.SetCursor(sel.Start, false)
	}
	cur := b.Cursor
	line := b.Line(cur.Line)
	indent := b.LeadingWhitespace(cur.Line)
	if cur.Col < len(indent) {
		indent = indent[:cur.Col]
	}
	before := strings.TrimRight(string(line[:cur.Col]), " \t")
	after := string(line[cur.Col:])
	extra := ""
	if before != "" {
		last := before[len(before)-1]
		if last == '{' || last == '[' || last == '(' ||
			(last == ':' && (d.Lang == lang.Python || d.Lang == lang.YAML)) {
			extra = d.Indent.Unit()
		}
	}
	// Drop trailing spaces before the break.
	if trimmed := len([]rune(before)); trimmed < cur.Col && strings.TrimSpace(string(line[:cur.Col])) != "" {
		b.Delete(buffer.Range{Start: buffer.Pos{Line: cur.Line, Col: trimmed}, End: cur})
		cur.Col = trimmed
	}
	text := "\n" + indent + extra
	closing := strings.TrimLeft(after, " \t")
	if extra != "" && closing != "" && strings.ContainsRune(")]}", rune(closing[0])) {
		// Put the closer on its own line: {|} -> {\n\t|\n}
		end := b.Insert(cur, text)
		b.Insert(end, "\n"+indent)
		b.SetCursor(end, false)
	} else {
		end := b.Insert(cur, text)
		b.SetCursor(end, false)
	}
	b.Checkpoint()
	d.WantCol = -1
}

func (m *Model) backspace() {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	b := d.Buf
	if s := d.blockSel(); s != nil {
		m.blockDelete(d, s, true)
		return
	}
	if b.HasSelection() {
		m.deleteSelection()
		return
	}
	cur := b.Cursor
	if cur == (buffer.Pos{}) {
		return
	}
	b.BeginGroup("backspace")
	line := b.Line(cur.Line)
	start := b.Left(cur)
	// In leading spaces: delete back to the previous indent stop.
	if !d.Indent.UseTabs && cur.Col > 0 && strings.TrimLeft(string(line[:cur.Col]), " ") == "" {
		w := d.Indent.TabWidth
		n := cur.Col % w
		if n == 0 {
			n = w
		}
		start = buffer.Pos{Line: cur.Line, Col: cur.Col - n}
	} else if cur.Col > 0 && cur.Col < len(line) {
		// Remove an empty auto-closed pair.
		if c, ok := closers[string(line[cur.Col-1])]; ok && string(line[cur.Col]) == c {
			b.Delete(buffer.Range{Start: start, End: buffer.Pos{Line: cur.Line, Col: cur.Col + 1}})
			b.SetCursor(start, false)
			return
		}
	}
	b.Delete(buffer.Range{Start: start, End: cur})
	b.SetCursor(start, false)
	d.WantCol = -1
}

func (m *Model) deleteForward() {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	b := d.Buf
	if s := d.blockSel(); s != nil {
		m.blockDelete(d, s, false)
		return
	}
	if b.HasSelection() {
		m.deleteSelection()
		return
	}
	b.BeginGroup("delete")
	b.Delete(buffer.Range{Start: b.Cursor, End: b.Right(b.Cursor)})
}

func (m *Model) deleteSelection() {
	b := m.doc().Buf
	b.Checkpoint()
	b.BeginGroup("")
	sel := b.Selection()
	b.Delete(sel)
	b.SetCursor(sel.Start, false)
	b.Checkpoint()
}

func (m *Model) deleteWord(left bool) {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	b := d.Buf
	if s := d.blockSel(); s != nil && s.wide() {
		m.blockDelete(d, s, left)
		return
	}
	if b.HasSelection() {
		m.deleteSelection()
		return
	}
	b.Checkpoint()
	b.BeginGroup("")
	if left {
		p := b.WordLeft(b.Cursor)
		b.Delete(buffer.Range{Start: p, End: b.Cursor})
		b.SetCursor(p, false)
	} else {
		b.Delete(buffer.Range{Start: b.Cursor, End: b.WordRight(b.Cursor)})
	}
	b.Checkpoint()
}

// selectedLines returns the first and last line touched by the selection
// (or the cursor line).
func selectedLines(b *buffer.Buffer) (int, int) {
	if !b.HasSelection() {
		return b.Cursor.Line, b.Cursor.Line
	}
	s := b.Selection()
	last := s.End.Line
	if s.End.Col == 0 && last > s.Start.Line {
		last--
	}
	return s.Start.Line, last
}

func (m *Model) indent() {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	b := d.Buf
	if s := d.blockSel(); s != nil {
		m.blockReplace(d, s, d.Indent.Unit())
		return
	}
	if len(d.carets()) == 0 && d.caretState.live == nil && (m.snippetTab(1) || m.expandTemplate() || m.expandPostfix()) {
		return
	}
	if !b.HasSelection() {
		b.BeginGroup("type")
		unit := d.Indent.Unit()
		if !d.Indent.UseTabs {
			vc := view.VisualCol(b.Line(b.Cursor.Line), b.Cursor.Col, d.Indent.TabWidth)
			unit = strings.Repeat(" ", d.Indent.TabWidth-vc%d.Indent.TabWidth)
		}
		end := b.Insert(b.Cursor, unit)
		b.SetCursor(end, false)
		return
	}
	m.shiftLines(true)
}

func (m *Model) unindent() {
	if m.readOnlyGuard(m.doc()) {
		return
	}
	if m.doc().caretState.live == nil && m.snippetTab(-1) {
		return
	}
	m.shiftLines(false)
}

func (m *Model) shiftLines(in bool) {
	d := m.doc()
	b := d.Buf
	first, last := selectedLines(b)
	cur, anc := b.Cursor, b.Anchor
	b.Checkpoint()
	b.BeginGroup("")
	unit := d.Indent.Unit()
	for l := first; l <= last; l++ {
		delta := 0
		if in {
			if b.LineLen(l) == 0 {
				continue
			}
			b.Insert(buffer.Pos{Line: l, Col: 0}, unit)
			delta = utf8.RuneCountInString(unit)
		} else {
			line := b.Line(l)
			n := 0
			if len(line) > 0 && line[0] == '\t' {
				n = 1
			} else {
				for n < len(line) && n < d.Indent.TabWidth && line[n] == ' ' {
					n++
				}
			}
			if n == 0 {
				continue
			}
			b.Delete(buffer.Range{Start: buffer.Pos{Line: l, Col: 0}, End: buffer.Pos{Line: l, Col: n}})
			delta = -n
		}
		if cur.Line == l {
			cur.Col = max(0, cur.Col+delta)
		}
		if anc.Line == l {
			anc.Col = max(0, anc.Col+delta)
		}
	}
	b.Cursor, b.Anchor = b.Clamp(cur), b.Clamp(anc)
	b.Checkpoint()
}

func (m *Model) duplicateLine() {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	b := d.Buf
	b.Checkpoint()
	b.BeginGroup("")
	if b.HasSelection() {
		sel := b.Selection()
		text := b.TextRange(sel)
		end := b.Insert(sel.End, text)
		b.Anchor = sel.End
		b.Cursor = end
	} else {
		l := b.Cursor.Line
		b.Insert(buffer.Pos{Line: l, Col: b.LineLen(l)}, "\n"+b.LineString(l))
		b.SetCursor(buffer.Pos{Line: l + 1, Col: b.Cursor.Col}, false)
	}
	b.Checkpoint()
}

func lineComment(l *lang.Language) string {
	switch l {
	case lang.Python, lang.YAML, lang.Bash, lang.Makefile, lang.Env:
		return "#"
	case lang.JavaScript, lang.JSX, lang.TypeScript, lang.TSX, lang.Go, lang.JSONC, lang.SCSS:
		return "//"
	}
	return ""
}

func (m *Model) toggleComment() {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	tok := lineComment(d.Lang)
	if tok == "" {
		m.setStatus("No line comment for " + d.Lang.Name)
		return
	}
	b := d.Buf
	first, last := selectedLines(b)
	all := true
	minInd := -1
	for l := first; l <= last; l++ {
		s := b.LineString(l)
		t := strings.TrimLeft(s, " \t")
		if t == "" {
			continue
		}
		if !strings.HasPrefix(t, tok) {
			all = false
		}
		if ind := utf8.RuneCountInString(s) - utf8.RuneCountInString(t); minInd < 0 || ind < minInd {
			minInd = ind
		}
	}
	if minInd < 0 {
		return
	}
	b.Checkpoint()
	b.BeginGroup("")
	for l := first; l <= last; l++ {
		s := b.LineString(l)
		t := strings.TrimLeft(s, " \t")
		if t == "" {
			continue
		}
		ind := utf8.RuneCountInString(s) - utf8.RuneCountInString(t)
		if all {
			n := utf8.RuneCountInString(tok)
			if strings.HasPrefix(t[len(tok):], " ") {
				n++
			}
			b.Delete(buffer.Range{Start: buffer.Pos{Line: l, Col: ind}, End: buffer.Pos{Line: l, Col: ind + n}})
		} else {
			b.Insert(buffer.Pos{Line: l, Col: minInd}, tok+" ")
		}
	}
	b.Cursor, b.Anchor = b.Clamp(b.Cursor), b.Clamp(b.Anchor)
	b.Checkpoint()
}

// ---- clipboard ----------------------------------------------------------------

func (m *Model) copySelection(cut bool) {
	d := m.doc()
	b := d.Buf
	if m.blockCopy(d, cut) {
		return
	}
	var text string
	if b.HasSelection() {
		text = b.TextRange(b.Selection())
		if cut && !m.readOnlyGuard(d) {
			m.deleteSelection()
		}
	} else {
		// No selection: copy/cut the whole line (WebStorm behaviour).
		l := b.Cursor.Line
		text = b.LineString(l) + "\n"
		if cut && !m.readOnlyGuard(d) {
			b.Checkpoint()
			b.BeginGroup("")
			if l < b.LineCount()-1 {
				b.Delete(buffer.Range{Start: buffer.Pos{Line: l}, End: buffer.Pos{Line: l + 1}})
			} else if l > 0 {
				b.Delete(buffer.Range{Start: buffer.Pos{Line: l - 1, Col: b.LineLen(l - 1)}, End: buffer.Pos{Line: l, Col: b.LineLen(l)}})
			} else {
				b.Delete(buffer.Range{Start: buffer.Pos{}, End: buffer.Pos{Col: b.LineLen(0)}})
			}
			b.SetCursor(buffer.Pos{Line: l, Col: 0}, false)
			b.Checkpoint()
		}
	}
	m.setClipboard(text, "")
}

func (m *Model) paste() {
	if m.clipboard == "" {
		return
	}
	d := m.doc()
	b := d.Buf
	if d.blockSel() == nil && m.clipboard != m.blockClip && strings.HasSuffix(m.clipboard, "\n") && !b.HasSelection() && strings.Count(m.clipboard, "\n") == 1 {
		// Whole-line paste goes above the current line.
		if m.readOnlyGuard(d) {
			return
		}
		b.Checkpoint()
		b.BeginGroup("")
		l := b.Cursor.Line
		b.Insert(buffer.Pos{Line: l}, m.clipboard)
		b.SetCursor(buffer.Pos{Line: l + 1, Col: b.Cursor.Col}, false)
		b.Checkpoint()
		return
	}
	m.insertBlock(m.clipboard)
}

// ---- movement -------------------------------------------------------------------

type motion int

const (
	mLeft motion = iota
	mRight
	mUp
	mDown
	mWordLeft
	mWordRight
	mHome
	mEnd
	mPageUp
	mPageDown
	mDocStart
	mDocEnd
)

func (m *Model) move(mo motion, extend bool) {
	d := m.doc()
	b := d.Buf
	d.block = nil
	b.Checkpoint()
	cur := b.Cursor
	// Collapsing a selection with Left/Right jumps to its edge.
	if !extend && b.HasSelection() && (mo == mLeft || mo == mRight) {
		sel := b.Selection()
		if mo == mLeft {
			b.SetCursor(sel.Start, false)
		} else {
			b.SetCursor(sel.End, false)
		}
		d.WantCol = -1
		return
	}
	vertical := false
	var p buffer.Pos
	switch mo {
	case mLeft:
		p = b.Left(cur)
	case mRight:
		p = b.Right(cur)
	case mWordLeft:
		p = b.WordLeft(cur)
	case mWordRight:
		p = b.WordRight(cur)
	case mHome:
		p = b.SmartHome(cur)
	case mEnd:
		p = buffer.Pos{Line: cur.Line, Col: b.LineLen(cur.Line)}
	case mDocStart:
		p = buffer.Pos{}
	case mDocEnd:
		p = b.End()
	case mUp, mDown, mPageUp, mPageDown:
		vertical = true
		n := 1
		if mo == mPageUp || mo == mPageDown {
			n = max(1, m.editorHeight()-1)
		}
		if mo == mUp || mo == mPageUp {
			n = -n
		}
		if w := d.View.Wrap; w > 0 {
			p = m.moveWrapped(n, w)
			if mo == mPageUp || mo == mPageDown {
				d.scrollRows(&d.View, n)
			}
			break
		}
		if d.WantCol < 0 {
			d.WantCol = view.VisualCol(b.Line(cur.Line), cur.Col, d.Indent.TabWidth)
		}
		line := d.step(cur.Line, n)
		switch {
		case d.folds.row(cur.Line)+n < 0:
			p = buffer.Pos{}
		case line >= b.LineCount():
			l := d.step(b.LineCount()-1, 0) // the end may be folded away
			p = buffer.Pos{Line: l, Col: b.LineLen(l)}
		default:
			p = buffer.Pos{Line: line, Col: view.RuneColAt(b.Line(line), d.WantCol, d.Indent.TabWidth)}
		}
		if mo == mPageUp || mo == mPageDown {
			d.View.Top = min(d.step(d.View.Top, n), b.LineCount()-1)
		}
	}
	if !vertical {
		d.WantCol = -1
	}
	b.SetCursor(p, extend)
}
