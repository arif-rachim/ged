//go:build !windows

package clip

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// tool is a pair of programs that read and write the clipboard.
type tool struct {
	paste, copy []string
	// utf16 is set when copy wants UTF-16 with a byte order mark.
	utf16 bool
}

var (
	mac     = tool{paste: []string{"pbpaste"}, copy: []string{"pbcopy"}}
	wayland = tool{paste: []string{"wl-paste", "--no-newline", "--type", "text"}, copy: []string{"wl-copy"}}
	xclip   = tool{paste: []string{"xclip", "-out", "-selection", "clipboard"}, copy: []string{"xclip", "-in", "-selection", "clipboard"}}
	xsel    = tool{paste: []string{"xsel", "--output", "--clipboard"}, copy: []string{"xsel", "--input", "--clipboard"}}
	termux  = tool{paste: []string{"termux-clipboard-get"}, copy: []string{"termux-clipboard-set"}}
	// Both use the console's code page unless told otherwise.
	wsl = tool{
		paste: []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
			"[Console]::OutputEncoding=[Text.Encoding]::UTF8; [Console]::Out.Write((Get-Clipboard -Raw))"},
		copy:  []string{"clip.exe"},
		utf16: true,
	}
)

// find picks the programs for this machine.
func find(goos string, env func(string) string, has func(string) bool) (tool, bool) {
	display := env("WAYLAND_DISPLAY") != "" || env("DISPLAY") != ""
	if (env("SSH_CONNECTION") != "" || env("SSH_TTY") != "") && !display {
		return tool{}, false // this machine's clipboard is not the user's
	}
	if goos == "darwin" {
		return mac, has("pbpaste") && has("pbcopy")
	}
	var ts []tool
	if env("WAYLAND_DISPLAY") != "" {
		ts = append(ts, wayland)
	}
	if env("DISPLAY") != "" {
		ts = append(ts, xclip, xsel)
	}
	if env("WSL_DISTRO_NAME") != "" {
		ts = append(ts, wsl)
	}
	for _, t := range append(ts, termux) {
		if has(t.paste[0]) && has(t.copy[0]) {
			return t, true
		}
	}
	return tool{}, false
}

func current() (tool, error) {
	t, ok := find(runtime.GOOS, os.Getenv, func(name string) bool {
		_, err := exec.LookPath(name)
		return err == nil
	})
	if !ok {
		return t, ErrNone
	}
	return t, nil
}

func command(ctx context.Context, args []string) *exec.Cmd {
	c := exec.CommandContext(ctx, args[0], args[1:]...)
	c.WaitDelay = timeout / 4
	if runtime.GOOS == "darwin" {
		c.Env = append(os.Environ(), "LC_CTYPE=UTF-8") // else not every letter survives
	}
	return c
}

func read() (string, error) {
	t, err := current()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := command(ctx, t.paste).Output()
	if err != nil {
		return "", err
	}
	if s := string(out); utf8.ValidString(s) && !strings.Contains(s, "\x00") {
		return s, nil
	}
	return "", nil // a picture or the like
}

func write(text string) error {
	t, err := current()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := command(ctx, t.copy)
	if t.utf16 {
		text = utf16le(text)
	}
	c.Stdin = strings.NewReader(text)
	return c.Run()
}

func utf16le(s string) string {
	b := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return string(b)
}
