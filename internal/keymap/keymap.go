// Package keymap parses key names and maps keys to command names.
package keymap

import (
	"fmt"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// DoubleShift is the pseudo key for two quick Shift presses.
const DoubleShift = "shift shift"

var modOrder = []string{"ctrl", "alt", "shift", "meta", "super", "hyper"}

var modAlias = map[string]string{
	"ctrl": "ctrl", "control": "ctrl", "c": "", // "c" alone is a letter; handled below
	"alt": "alt", "option": "alt", "opt": "alt",
	"shift": "shift", "meta": "meta", "super": "super", "cmd": "super", "win": "super", "hyper": "hyper",
}

var keyAlias = map[string]string{
	"return": "enter", "escape": "esc", "pageup": "pgup", "pagedown": "pgdown",
	"page_up": "pgup", "page_down": "pgdown", "del": "delete", "ins": "insert",
	"bs": "backspace", "arrowleft": "left", "arrowright": "right", "arrowup": "up",
	"arrowdown": "down", " ": "space", "spacebar": "space",
}

// Normalize turns a key description such as "Ctrl+Shift+F" or
// "shift+ctrl+f" into the canonical form "ctrl+shift+f". Letters are
// case-insensitive; Shift must be written out.
func Normalize(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("empty key")
	}
	ls := strings.ToLower(s)
	if ls == "shift shift" || ls == "double-shift" || ls == "doubleshift" || ls == "shift,shift" {
		return DoubleShift, nil
	}
	var parts []string
	if strings.HasSuffix(s, "++") { // "ctrl++"
		parts = append(strings.Split(strings.TrimSuffix(s, "++"), "+"), "+")
	} else if s == "+" {
		parts = []string{"+"}
	} else {
		parts = strings.Split(s, "+")
	}
	mods := map[string]bool{}
	key := ""
	for i, p := range parts {
		last := i == len(parts)-1
		lp := strings.ToLower(strings.TrimSpace(p))
		if !last {
			m, ok := modAlias[lp]
			if !ok || m == "" {
				return "", fmt.Errorf("unknown modifier %q in %q", p, s)
			}
			mods[m] = true
			continue
		}
		raw := p
		if raw == "" {
			return "", fmt.Errorf("missing key in %q", s)
		}
		key = strings.ToLower(raw)
		if a, ok := keyAlias[key]; ok {
			key = a
		}
	}
	var out []string
	for _, m := range modOrder {
		if mods[m] {
			out = append(out, m)
		}
	}
	out = append(out, key)
	return strings.Join(out, "+"), nil
}

// FromTea returns the canonical name of a decoded key event.
func FromTea(k tea.Key) string {
	s := k.Keystroke()
	n, err := Normalize(s)
	if err != nil {
		return s
	}
	return n
}

var displayName = map[string]string{"pgup": "PgUp", "pgdown": "PgDn"}

// Display formats a canonical key for humans ("Ctrl+Shift+F").
func Display(key string) string {
	if key == DoubleShift {
		return "Shift Shift"
	}
	parts := strings.Split(key, "+")
	if strings.HasSuffix(key, "++") {
		parts = append(strings.Split(strings.TrimSuffix(key, "++"), "+"), "+")
	}
	for i, p := range parts {
		if d, ok := displayName[p]; ok {
			parts[i] = d
		} else if len(p) == 1 {
			parts[i] = strings.ToUpper(p)
		} else if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "+")
}

// Keymap maps canonical key names to command names.
type Keymap struct {
	bindings map[string]string
}

// New returns an empty keymap.
func New() *Keymap { return &Keymap{bindings: map[string]string{}} }

// Bind maps key (any accepted spelling) to cmd. An empty cmd unbinds.
func (k *Keymap) Bind(key, cmd string) error {
	n, err := Normalize(key)
	if err != nil {
		return err
	}
	if cmd == "" {
		delete(k.bindings, n)
		return nil
	}
	k.bindings[n] = cmd
	return nil
}

// Lookup returns the command bound to a canonical key.
func (k *Keymap) Lookup(key string) (string, bool) {
	c, ok := k.bindings[key]
	return c, ok
}

// KeysFor returns the keys bound to cmd, sorted shortest first.
func (k *Keymap) KeysFor(cmd string) []string {
	var keys []string
	for key, c := range k.bindings {
		if c == cmd {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) < len(keys[j])
		}
		return keys[i] < keys[j]
	})
	return keys
}

// Bindings returns a copy of the table.
func (k *Keymap) Bindings() map[string]string {
	out := make(map[string]string, len(k.bindings))
	for a, b := range k.bindings {
		out[a] = b
	}
	return out
}

// DoubleShiftDetector recognises two Shift presses within Window with no
// other key between them. It needs a terminal that reports modifier keys on
// their own (kitty "report all keys as escape codes").
type DoubleShiftDetector struct {
	Window time.Duration
	last   time.Time
	armed  bool
}

// IsShift reports whether the key event is a bare Shift key.
func IsShift(k tea.Key) bool {
	return k.Code == tea.KeyLeftShift || k.Code == tea.KeyRightShift
}

// Press feeds a key press; it returns true when the press completes a
// double Shift.
func (d *DoubleShiftDetector) Press(k tea.Key, now time.Time) bool {
	if d.Window == 0 {
		d.Window = 300 * time.Millisecond
	}
	if !IsShift(k) {
		d.armed = false
		return false
	}
	if k.IsRepeat {
		return false
	}
	if d.armed && now.Sub(d.last) <= d.Window {
		d.armed = false
		return true
	}
	d.armed = true
	d.last = now
	return false
}
