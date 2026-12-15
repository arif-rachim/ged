package buffer

import (
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestInsertDeleteMultiline(t *testing.T) {
	b := New("hello\nworld")
	end := b.Insert(Pos{0, 5}, ",\nbig")
	if end != (Pos{1, 3}) {
		t.Fatalf("end = %v", end)
	}
	if got := b.Text(); got != "hello,\nbig\nworld" {
		t.Fatalf("text = %q", got)
	}
	old := b.Delete(Range{Pos{0, 5}, Pos{2, 0}})
	if old != ",\nbig\n" {
		t.Fatalf("old = %q", old)
	}
	if got := b.Text(); got != "helloworld" {
		t.Fatalf("text = %q", got)
	}
}

func TestUnicodeColumns(t *testing.T) {
	b := New("a😀漢b")
	if b.LineLen(0) != 4 {
		t.Fatalf("len = %d", b.LineLen(0))
	}
	b.Insert(Pos{0, 2}, "x")
	if b.Text() != "a😀x漢b" {
		t.Fatalf("got %q", b.Text())
	}
}

func TestUndoRedoGrouping(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	b := New("")
	b.SetClock(c.now)
	typ := func(s string) {
		for _, r := range s {
			b.BeginGroup("type")
			b.Cursor = b.Insert(b.Cursor, string(r))
			b.Anchor = b.Cursor
			c.t = c.t.Add(100 * time.Millisecond)
		}
	}
	typ("abc")
	c.t = c.t.Add(2 * time.Second) // pause: new group
	typ("def")
	if b.Text() != "abcdef" {
		t.Fatal(b.Text())
	}
	b.Undo()
	if b.Text() != "abc" || b.Cursor != (Pos{0, 3}) {
		t.Fatalf("after undo %q %v", b.Text(), b.Cursor)
	}
	b.Undo()
	if b.Text() != "" {
		t.Fatalf("after 2nd undo %q", b.Text())
	}
	if b.Undo() {
		t.Fatal("undo on empty history")
	}
	b.Redo()
	b.Redo()
	if b.Text() != "abcdef" || b.Cursor != (Pos{0, 6}) {
		t.Fatalf("after redo %q %v", b.Text(), b.Cursor)
	}
	// A new edit clears redo.
	b.Undo()
	b.Checkpoint()
	b.BeginGroup("")
	b.Insert(Pos{0, 3}, "X")
	if b.Redo() {
		t.Fatal("redo should be empty")
	}
}

func TestCheckpointSplitsGroups(t *testing.T) {
	b := New("")
	b.BeginGroup("type")
	b.Cursor = b.Insert(b.Cursor, "a")
	b.Checkpoint() // e.g. cursor moved
	b.BeginGroup("type")
	b.Cursor = b.Insert(b.Cursor, "b")
	b.Undo()
	if b.Text() != "a" {
		t.Fatalf("got %q", b.Text())
	}
}

func TestDirty(t *testing.T) {
	b := New("x")
	if b.Dirty() {
		t.Fatal("new buffer dirty")
	}
	b.Insert(Pos{0, 1}, "y")
	if !b.Dirty() {
		t.Fatal("not dirty after edit")
	}
	b.MarkSaved()
	if b.Dirty() {
		t.Fatal("dirty after save")
	}
	b.Undo()
	if !b.Dirty() {
		t.Fatal("undo past save should be dirty")
	}
	b.Redo()
	if b.Dirty() {
		t.Fatal("redo back to saved state should be clean")
	}
}

func TestChangeEvents(t *testing.T) {
	b := New("abc\ndef")
	var got []Change
	b.Subscribe(func(c Change) { got = append(got, c) })
	b.Replace(Range{Pos{0, 1}, Pos{1, 1}}, "Z")
	if len(got) != 1 {
		t.Fatal("no event")
	}
	c := got[0]
	if c.Start != (Pos{0, 1}) || c.OldEnd != (Pos{1, 1}) || c.NewEnd != (Pos{0, 2}) || c.OldText != "bc\nd" || c.NewText != "Z" {
		t.Fatalf("bad change %+v", c)
	}
	b.Undo()
	if len(got) != 2 || got[1].NewText != "bc\nd" {
		t.Fatalf("undo event %+v", got)
	}
}

func TestCRLFAndReload(t *testing.T) {
	b := New("a\r\nb\r\n")
	if !b.CRLF || b.Text() != "a\nb\n" || b.DiskText() != "a\r\nb\r\n" {
		t.Fatalf("crlf handling: %q", b.Text())
	}
	b.SetCursor(Pos{1, 1}, false)
	b.Reload("one\ntwo\nthree")
	if b.Dirty() || b.Cursor != (Pos{1, 1}) || b.Text() != "one\ntwo\nthree" {
		t.Fatalf("reload: dirty=%v cursor=%v", b.Dirty(), b.Cursor)
	}
	b.Undo()
	if b.Text() != "a\nb\n" {
		t.Fatalf("reload undo: %q", b.Text())
	}
}

func TestWordMovement(t *testing.T) {
	b := New("  foo.barBaz(x)  ")
	cases := []struct {
		from Pos
		fn   func(Pos) Pos
		want int
	}{
		{Pos{0, 0}, b.WordRight, 5},
		{Pos{0, 5}, b.WordRight, 6},
		{Pos{0, 6}, b.WordRight, 12},
		{Pos{0, 12}, b.WordLeft, 6},
		{Pos{0, 6}, b.WordLeft, 5},
		{Pos{0, 5}, b.WordLeft, 2},
		{Pos{0, 7}, b.SmartHome, 2},
		{Pos{0, 2}, b.SmartHome, 0},
	}
	for i, c := range cases {
		if got := c.fn(c.from); got.Col != c.want {
			t.Errorf("case %d: got %d want %d", i, got.Col, c.want)
		}
	}
}
