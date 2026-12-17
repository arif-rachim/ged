package keymap

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"Ctrl+Shift+F":     "ctrl+shift+f",
		"shift+ctrl+f":     "ctrl+shift+f",
		"Ctrl+F":           "ctrl+f",
		"ctrl+alt+shift+n": "ctrl+alt+shift+n",
		"Alt+Shift+Ctrl+N": "ctrl+alt+shift+n",
		"F12":              "f12",
		"PageUp":           "pgup",
		"Escape":           "esc",
		"alt+[":            "alt+[",
		"ctrl++":           "ctrl++",
		"Option+Space":     "alt+space",
		"double-shift":     DoubleShift,
	}
	for in, want := range cases {
		got, err := Normalize(in)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := Normalize("foo+x"); err == nil {
		t.Error("expected error for unknown modifier")
	}
}

func TestFromTea(t *testing.T) {
	cases := []struct {
		k    tea.Key
		want string
	}{
		{tea.Key{Code: 'f', Mod: tea.ModCtrl | tea.ModShift}, "ctrl+shift+f"},
		{tea.Key{Code: 'f', Mod: tea.ModCtrl}, "ctrl+f"},
		{tea.Key{Code: tea.KeyF12, Mod: tea.ModCtrl}, "ctrl+f12"},
		{tea.Key{Code: tea.KeyLeft, Mod: tea.ModCtrl | tea.ModAlt}, "ctrl+alt+left"},
		{tea.Key{Code: '[', Mod: tea.ModAlt}, "alt+["},
		{tea.Key{Code: tea.KeySpace, Mod: tea.ModAlt}, "alt+space"},
		{tea.Key{Code: tea.KeyF3, Mod: tea.ModShift}, "shift+f3"},
		{tea.Key{Code: tea.KeyEnter}, "enter"},
		{tea.Key{Code: tea.KeyPgDown}, "pgdown"},
	}
	for _, c := range cases {
		if got := FromTea(c.k); got != c.want {
			t.Errorf("FromTea(%+v) = %q want %q", c.k, got, c.want)
		}
	}
}

func TestKeymapLookupAndRebind(t *testing.T) {
	k := Default()
	if c, _ := k.Lookup("ctrl+shift+f"); c != "find-in-files" {
		t.Errorf("ctrl+shift+f -> %q", c)
	}
	if c, _ := k.Lookup("alt+f"); c != "find-in-files" {
		t.Errorf("alt+f -> %q", c)
	}
	if c, _ := k.Lookup(DoubleShift); c != "search-everywhere" {
		t.Errorf("double shift -> %q", c)
	}
	_ = k.Bind("Ctrl+F", "")
	if _, ok := k.Lookup("ctrl+f"); ok {
		t.Error("unbind failed")
	}
	keys := k.KeysFor("goto-definition")
	if len(keys) != 2 || keys[0] != "f12" {
		t.Errorf("KeysFor = %v", keys)
	}
	if Display("ctrl+pgdown") != "Ctrl+PgDn" {
		t.Error(Display("ctrl+pgdown"))
	}
	if Display("ctrl+shift+f") != "Ctrl+Shift+F" {
		t.Error(Display("ctrl+shift+f"))
	}
}

func TestDoubleShift(t *testing.T) {
	var d DoubleShiftDetector
	t0 := time.Unix(0, 0)
	shift := tea.Key{Code: tea.KeyLeftShift, Mod: tea.ModShift}
	if d.Press(shift, t0) {
		t.Fatal("single press fired")
	}
	if !d.Press(shift, t0.Add(200*time.Millisecond)) {
		t.Fatal("double press not detected")
	}
	// Too slow.
	d.Press(shift, t0.Add(time.Second))
	if d.Press(shift, t0.Add(time.Second+400*time.Millisecond)) {
		t.Fatal("slow press fired")
	}
	// Another key in between.
	d.Press(shift, t0.Add(3*time.Second))
	d.Press(tea.Key{Code: 'a'}, t0.Add(3*time.Second+50*time.Millisecond))
	if d.Press(shift, t0.Add(3*time.Second+100*time.Millisecond)) {
		t.Fatal("fired with key in between")
	}
}
