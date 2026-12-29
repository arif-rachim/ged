// Package clip reads and writes the clipboard of the desktop ged runs on.
package clip

import (
	"errors"
	"time"
)

// ErrNone means there is no clipboard that ged can reach by itself: a remote
// machine, or a Linux desktop without wl-clipboard, xclip or xsel.
var ErrNone = errors.New("no clipboard")

// timeout bounds a clipboard program that hangs.
const timeout = 2 * time.Second

// System is the clipboard of the desktop.
type System struct{}

// Read returns the text on the clipboard.
func (System) Read() (string, error) { return read() }

// Write puts text on the clipboard.
func (System) Write(text string) error { return write(text) }
