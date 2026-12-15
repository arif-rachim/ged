package main

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/arif-rachim/ged/internal/keymap"
)

// keytestModel shows every key event the terminal sends, decoded, so key
// support can be debugged per terminal. Press Ctrl+C twice to quit.
type keytestModel struct {
	lines  []string
	flags  string
	ctrlC  int
	shift  keymap.DoubleShiftDetector
	height int
}

func (k *keytestModel) Init() tea.Cmd { return nil }

func (k *keytestModel) add(s string) {
	k.lines = append(k.lines, s)
	if len(k.lines) > 500 {
		k.lines = k.lines[1:]
	}
}

func (k *keytestModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		k.height = msg.Height
	case tea.KeyboardEnhancementsMsg:
		var f []string
		if msg.SupportsKeyDisambiguation() {
			f = append(f, "disambiguate")
		}
		if msg.SupportsEventTypes() {
			f = append(f, "event-types")
		}
		if msg.SupportsAlternateKeys() {
			f = append(f, "alternate-keys")
		}
		if msg.SupportsAllKeysAsEscapeCodes() {
			f = append(f, "all-keys-as-escapes")
		}
		if msg.SupportsAssociatedText() {
			f = append(f, "associated-text")
		}
		k.flags = strings.Join(f, ", ")
		if k.flags == "" {
			k.flags = "none"
		}
		k.add("kitty keyboard flags: " + k.flags)
	case tea.KeyPressMsg:
		key := msg.Key()
		name := keymap.FromTea(key)
		extra := ""
		if k.shift.Press(key, timeNow()) {
			extra = "  => Double Shift"
		}
		k.add(fmt.Sprintf("press   %-22s code=%U text=%q mod=%v repeat=%v%s", name, key.Code, key.Text, key.Mod, key.IsRepeat, extra))
		if name == "ctrl+c" {
			k.ctrlC++
			if k.ctrlC >= 2 {
				return k, tea.Quit
			}
		} else {
			k.ctrlC = 0
		}
	case tea.KeyReleaseMsg:
		key := msg.Key()
		k.add(fmt.Sprintf("release %-22s code=%U", keymap.FromTea(key), key.Code))
	case tea.PasteMsg:
		k.add(fmt.Sprintf("paste   %q", msg.Content))
	case tea.FocusMsg:
		k.add("focus in")
	case tea.BlurMsg:
		k.add("focus out")
	}
	return k, nil
}

func (k *keytestModel) View() tea.View {
	h := k.height
	if h <= 0 {
		h = 24
	}
	head := "ged --keytest   press keys to see how they are decoded; Ctrl+C twice quits"
	flags := "kitty keyboard protocol: " + k.flags
	if k.flags == "" {
		flags = "kitty keyboard protocol: (waiting for terminal answer… none means unsupported)"
	}
	body := k.lines
	if n := h - 3; len(body) > n && n > 0 {
		body = body[len(body)-n:]
	}
	v := tea.NewView(ansi.Strip(head) + "\n" + flags + "\n\n" + strings.Join(body, "\n"))
	v.AltScreen = true
	v.ReportFocus = true
	v.KeyboardEnhancements.ReportEventTypes = true
	v.KeyboardEnhancements.ReportAllKeysAsEscapeCodes = true
	v.KeyboardEnhancements.ReportAlternateKeys = true
	v.KeyboardEnhancements.ReportAssociatedText = true
	return v
}

func runKeytest() error {
	_, err := tea.NewProgram(&keytestModel{}).Run()
	return err
}

func timeNow() time.Time { return time.Now() }
