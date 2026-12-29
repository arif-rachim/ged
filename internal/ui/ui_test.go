package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestInput(t *testing.T) {
	var in Input
	for _, r := range "héllo" {
		in.Handle(tea.Key{Code: r, Text: string(r)})
	}
	in.Handle(tea.Key{Code: tea.KeyLeft})
	in.Handle(tea.Key{Code: tea.KeyBackspace})
	if in.String() != "hélo" || in.Cur != 3 {
		t.Fatalf("%q %d", in.String(), in.Cur)
	}
	if _, handled := in.Handle(tea.Key{Code: 's', Mod: tea.ModCtrl}); handled {
		t.Fatal("ctrl+s must not be handled by input")
	}
}

func TestListSkipsHeaders(t *testing.T) {
	var l List
	l.SetItems([]Item{{Label: "file.go", Header: true}, {Label: "a"}, {Label: "other.go", Header: true}, {Label: "b"}})
	if l.Selected().Label != "a" {
		t.Fatal("first selectable")
	}
	l.Move(1)
	if l.Selected().Label != "b" {
		t.Fatalf("move down skipped header: %v", l.Selected())
	}
	l.Move(-1)
	if l.Selected().Label != "a" {
		t.Fatal("move up")
	}
	l.Move(-1)
	if l.Selected().Label != "a" {
		t.Fatal("top clamp")
	}
}

func TestInputSelection(t *testing.T) {
	var in Input
	in.Set("one two")
	press := func(code rune, mod tea.KeyMod) { in.Handle(tea.Key{Code: code, Mod: mod}) }
	press(tea.KeyLeft, tea.ModShift)
	press(tea.KeyLeft, tea.ModShift)
	if in.Selected() != "wo" {
		t.Fatalf("%q", in.Selected())
	}
	in.Handle(tea.Key{Code: 'x', Text: "x"})
	if in.String() != "one tx" || in.Selected() != "" {
		t.Fatalf("%q %q", in.String(), in.Selected())
	}
	press(tea.KeyHome, tea.ModShift)
	press(tea.KeyRight, 0) // to the end of the selection
	if in.Cur != 6 || in.Selected() != "" {
		t.Fatalf("%d %q", in.Cur, in.Selected())
	}
	in.SelectAll()
	press(tea.KeyBackspace, 0)
	if in.String() != "" || in.Cur != 0 {
		t.Fatalf("%q", in.String())
	}
}
