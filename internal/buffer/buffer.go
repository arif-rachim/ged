// Package buffer stores the text of one document, its cursor and selection,
// and its undo/redo history. It knows nothing about the UI or LSP; other
// packages learn about edits by subscribing to Change events.
package buffer

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Pos is a position in the buffer: zero-based line and rune column.
type Pos struct {
	Line int
	Col  int
}

// Less reports whether p comes before q.
func (p Pos) Less(q Pos) bool {
	if p.Line != q.Line {
		return p.Line < q.Line
	}
	return p.Col < q.Col
}

// Range is a half-open span [Start, End).
type Range struct {
	Start Pos
	End   Pos
}

// Ordered returns the range with Start <= End.
func (r Range) Ordered() Range {
	if r.End.Less(r.Start) {
		return Range{r.End, r.Start}
	}
	return r
}

// Empty reports whether the range covers nothing.
func (r Range) Empty() bool { return r.Start == r.End }

// Change describes one primitive edit: the text between Start and OldEnd was
// replaced by NewText, which now ends at NewEnd.
type Change struct {
	Start   Pos
	OldEnd  Pos
	NewEnd  Pos
	OldText string
	NewText string
	Version int
}

type edit struct {
	start   Pos
	oldText string
	newText string
}

type group struct {
	id           int
	kind         string
	edits        []edit
	cursorBefore Pos
	anchorBefore Pos
	cursorAfter  Pos
	last         time.Time
}

// MergeWindow is how long a pause in typing may be before a new undo group
// starts.
var MergeWindow = time.Second

// Buffer holds lines of text plus cursor, selection and history.
type Buffer struct {
	lines [][]rune

	// Cursor is where edits happen. Anchor is the other end of the
	// selection; when Anchor == Cursor there is no selection.
	Cursor Pos
	Anchor Pos

	// CRLF records that the file used "\r\n" line endings.
	CRLF bool

	version   int
	listeners []func(Change)

	undo     []*group
	redo     []*group
	open     *group
	nextID   int
	saved    int
	applying bool
	held     bool // Grouped is running
	now      func() time.Time
}

// New creates a buffer holding text. "\r\n" endings are normalised to "\n"
// and remembered in CRLF.
func New(text string) *Buffer {
	b := &Buffer{now: time.Now}
	b.setText(text)
	return b
}

func (b *Buffer) setText(text string) {
	if strings.Contains(text, "\r\n") {
		b.CRLF = true
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	parts := strings.Split(text, "\n")
	b.lines = make([][]rune, len(parts))
	for i, p := range parts {
		b.lines[i] = []rune(p)
	}
}

// SetClock replaces the clock used for undo grouping (tests).
func (b *Buffer) SetClock(now func() time.Time) { b.now = now }

// Subscribe registers fn to be called after every primitive edit.
func (b *Buffer) Subscribe(fn func(Change)) { b.listeners = append(b.listeners, fn) }

// Version increases on every edit.
func (b *Buffer) Version() int { return b.version }

// LineCount returns the number of lines (always at least 1).
func (b *Buffer) LineCount() int { return len(b.lines) }

// Line returns line i as runes. The slice must not be modified.
func (b *Buffer) Line(i int) []rune {
	if i < 0 || i >= len(b.lines) {
		return nil
	}
	return b.lines[i]
}

// LineString returns line i as a string.
func (b *Buffer) LineString(i int) string { return string(b.Line(i)) }

// LineLen returns the rune length of line i.
func (b *Buffer) LineLen(i int) int { return len(b.Line(i)) }

// Text returns the whole content with "\n" line endings.
func (b *Buffer) Text() string {
	var sb strings.Builder
	n := 0
	for _, l := range b.lines {
		n += len(l) + 1
	}
	sb.Grow(n)
	for i, l := range b.lines {
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(string(l))
	}
	return sb.String()
}

// DiskText returns the content with the file's original line endings.
func (b *Buffer) DiskText() string {
	t := b.Text()
	if b.CRLF {
		t = strings.ReplaceAll(t, "\n", "\r\n")
	}
	return t
}

// Clamp moves p inside the buffer.
func (b *Buffer) Clamp(p Pos) Pos {
	if p.Line < 0 {
		return Pos{0, 0}
	}
	if p.Line >= len(b.lines) {
		last := len(b.lines) - 1
		return Pos{last, len(b.lines[last])}
	}
	if p.Col < 0 {
		p.Col = 0
	}
	if p.Col > len(b.lines[p.Line]) {
		p.Col = len(b.lines[p.Line])
	}
	return p
}

// End returns the position after the last character.
func (b *Buffer) End() Pos {
	last := len(b.lines) - 1
	return Pos{last, len(b.lines[last])}
}

// TextRange returns the text inside r.
func (b *Buffer) TextRange(r Range) string {
	r = r.Ordered()
	s, e := b.Clamp(r.Start), b.Clamp(r.End)
	if s.Line == e.Line {
		return string(b.lines[s.Line][s.Col:e.Col])
	}
	var sb strings.Builder
	sb.WriteString(string(b.lines[s.Line][s.Col:]))
	for i := s.Line + 1; i < e.Line; i++ {
		sb.WriteByte('\n')
		sb.WriteString(string(b.lines[i]))
	}
	sb.WriteByte('\n')
	sb.WriteString(string(b.lines[e.Line][:e.Col]))
	return sb.String()
}

// HasSelection reports whether a non-empty selection exists.
func (b *Buffer) HasSelection() bool { return b.Anchor != b.Cursor }

// Selection returns the ordered selection range.
func (b *Buffer) Selection() Range { return Range{b.Anchor, b.Cursor}.Ordered() }

// SetCursor moves the cursor. When extend is false the selection collapses.
func (b *Buffer) SetCursor(p Pos, extend bool) {
	p = b.Clamp(p)
	b.Cursor = p
	if !extend {
		b.Anchor = p
	}
}

// ---- editing -------------------------------------------------------------

// BeginGroup starts a new undo group of the given kind, unless the open
// group has the same non-empty kind and the last edit was less than
// MergeWindow ago. Typing uses this to merge keystrokes into one undo step.
// Callers must call Checkpoint before moving the cursor so that a move
// always ends the group.
func (b *Buffer) BeginGroup(kind string) {
	if b.held {
		return
	}
	now := b.now()
	if g := b.open; g != nil && kind != "" && g.kind == kind &&
		now.Sub(g.last) < MergeWindow && !b.HasSelection() {
		return
	}
	b.Checkpoint()
	b.nextID++
	b.open = &group{id: b.nextID, kind: kind, cursorBefore: b.Cursor, anchorBefore: b.Anchor, last: now}
}

// Checkpoint closes the open undo group so the next edit starts a new one.
func (b *Buffer) Checkpoint() {
	if b.open == nil || b.held {
		return
	}
	if len(b.open.edits) > 0 {
		b.open.cursorAfter = b.Cursor
		b.undo = append(b.undo, b.open)
	}
	b.open = nil
}

// Grouped runs fn with all its edits in one undo group of the given kind,
// whatever groups fn itself begins or ends.
func (b *Buffer) Grouped(kind string, fn func()) {
	b.BeginGroup(kind)
	outer := b.held
	b.held = true
	defer func() { b.held = outer }()
	fn()
}

// Replace replaces r with text and returns the end of the inserted text.
// The cursor is not moved; callers place it.
func (b *Buffer) Replace(r Range, text string) Pos {
	r = r.Ordered()
	r.Start, r.End = b.Clamp(r.Start), b.Clamp(r.End)
	old := b.TextRange(r)
	if old == text {
		return r.End
	}
	if !b.applying {
		if b.open == nil {
			b.BeginGroup("")
		}
		b.open.edits = append(b.open.edits, edit{start: r.Start, oldText: old, newText: text})
		b.open.last = b.now()
		b.redo = nil
	}
	return b.rawReplace(r, text)
}

// Insert inserts text at p.
func (b *Buffer) Insert(p Pos, text string) Pos { return b.Replace(Range{p, p}, text) }

// Delete removes r and returns the removed text.
func (b *Buffer) Delete(r Range) string {
	old := b.TextRange(r)
	b.Replace(r, "")
	return old
}

func (b *Buffer) rawReplace(r Range, text string) Pos {
	old := b.TextRange(r)
	head := b.lines[r.Start.Line][:r.Start.Col]
	tail := b.lines[r.End.Line][r.End.Col:]
	parts := strings.Split(text, "\n")
	newLines := make([][]rune, len(parts))
	for i, p := range parts {
		newLines[i] = []rune(p)
	}
	last := len(newLines) - 1
	endCol := len(newLines[last])
	if last == 0 {
		endCol += len(head)
	}
	first := make([]rune, 0, len(head)+len(newLines[0]))
	first = append(first, head...)
	first = append(first, newLines[0]...)
	newLines[0] = first
	lastLine := make([]rune, 0, len(newLines[last])+len(tail))
	lastLine = append(lastLine, newLines[last]...)
	lastLine = append(lastLine, tail...)
	newLines[last] = lastLine

	// Splice newLines over lines[Start.Line .. End.Line].
	n := r.End.Line - r.Start.Line + 1
	if len(newLines) == n {
		copy(b.lines[r.Start.Line:], newLines)
	} else {
		rest := append([][]rune(nil), b.lines[r.End.Line+1:]...)
		b.lines = append(b.lines[:r.Start.Line], newLines...)
		b.lines = append(b.lines, rest...)
	}
	end := Pos{r.Start.Line + last, endCol}
	b.version++
	ch := Change{Start: r.Start, OldEnd: r.End, NewEnd: end, OldText: old, NewText: text, Version: b.version}
	for _, fn := range b.listeners {
		fn(ch)
	}
	return end
}

// endOf returns where text ends when inserted at start.
func endOf(start Pos, text string) Pos {
	nl := strings.Count(text, "\n")
	if nl == 0 {
		return Pos{start.Line, start.Col + utf8.RuneCountInString(text)}
	}
	return Pos{start.Line + nl, utf8.RuneCountInString(text[strings.LastIndexByte(text, '\n')+1:])}
}

// CanUndo reports whether there is something to undo.
func (b *Buffer) CanUndo() bool { return len(b.undo) > 0 || (b.open != nil && len(b.open.edits) > 0) }

// Undo reverts the last group. It returns false when there is nothing to undo.
func (b *Buffer) Undo() bool {
	b.Checkpoint()
	if len(b.undo) == 0 {
		return false
	}
	g := b.undo[len(b.undo)-1]
	b.undo = b.undo[:len(b.undo)-1]
	b.applying = true
	for i := len(g.edits) - 1; i >= 0; i-- {
		e := g.edits[i]
		b.rawReplace(Range{e.start, endOf(e.start, e.newText)}, e.oldText)
	}
	b.applying = false
	b.redo = append(b.redo, g)
	b.Cursor, b.Anchor = b.Clamp(g.cursorBefore), b.Clamp(g.anchorBefore)
	return true
}

// Redo re-applies the last undone group.
func (b *Buffer) Redo() bool {
	b.Checkpoint()
	if len(b.redo) == 0 {
		return false
	}
	g := b.redo[len(b.redo)-1]
	b.redo = b.redo[:len(b.redo)-1]
	b.applying = true
	for _, e := range g.edits {
		b.rawReplace(Range{e.start, endOf(e.start, e.oldText)}, e.newText)
	}
	b.applying = false
	b.undo = append(b.undo, g)
	b.Cursor = b.Clamp(g.cursorAfter)
	b.Anchor = b.Cursor
	return true
}

func (b *Buffer) state() int {
	if b.open != nil && len(b.open.edits) > 0 {
		return b.open.id
	}
	if len(b.undo) == 0 {
		return 0
	}
	return b.undo[len(b.undo)-1].id
}

// Dirty reports whether the content differs from the last saved state.
func (b *Buffer) Dirty() bool { return b.state() != b.saved }

// MarkSaved records the current state as saved.
func (b *Buffer) MarkSaved() {
	b.Checkpoint()
	b.saved = b.state()
}

// MarkDirty forces the buffer to count as modified (e.g. restored backups).
func (b *Buffer) MarkDirty() { b.saved = -1 }

// Reload replaces the whole content with text as one undoable step, keeps
// the cursor on the same line (clamped) and marks the buffer saved.
func (b *Buffer) Reload(text string) {
	if strings.Contains(text, "\r\n") {
		b.CRLF = true
		text = strings.ReplaceAll(text, "\r\n", "\n")
	} else if strings.Contains(text, "\n") {
		b.CRLF = false
	}
	cur := b.Cursor
	b.Checkpoint()
	b.BeginGroup("reload")
	b.Replace(Range{Pos{0, 0}, b.End()}, text)
	b.Cursor, b.Anchor = b.Clamp(cur), b.Clamp(cur)
	b.MarkSaved()
}
