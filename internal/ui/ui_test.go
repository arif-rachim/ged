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
