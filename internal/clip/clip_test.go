//go:build !windows

package clip

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	for _, c := range []struct {
		name, goos, env, have, want string
	}{
		{"mac", "darwin", "", "pbcopy pbpaste", "pbpaste"},
		{"wayland", "linux", "WAYLAND_DISPLAY DISPLAY", "wl-copy wl-paste xclip", "wl-paste"},
		{"wayland without wl-clipboard", "linux", "WAYLAND_DISPLAY DISPLAY", "xclip", "xclip"},
		{"x11 with xsel", "linux", "DISPLAY", "xsel", "xsel"},
		{"wsl", "linux", "WSL_DISTRO_NAME", "clip.exe powershell.exe", "powershell.exe"},
		{"no display", "linux", "", "xclip xsel", ""},
		{"nothing installed", "linux", "DISPLAY", "", ""},
		{"ssh to a mac", "darwin", "SSH_CONNECTION", "pbcopy pbpaste", ""},
		{"ssh with X11 forwarding", "linux", "SSH_CONNECTION DISPLAY", "xclip", "xclip"},
	} {
		in := func(list string) func(string) bool {
			return func(s string) bool { return strings.Contains(" "+list+" ", " "+s+" ") }
		}
		env := func(k string) string {
			if in(c.env)(k) {
				return "1"
			}
			return ""
		}
		got, ok := find(c.goos, env, in(c.have))
		if ok != (c.want != "") || ok && got.paste[0] != c.want {
			t.Errorf("%s: %v %v, want %q", c.name, got.paste, ok, c.want)
		}
	}
}

func TestReadWrite(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("would use the real clipboard")
	}
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = -in ]; then exec cat > '" + dir + "/clip'; fi\nexec cat '" + dir + "/clip'\n"
	if err := os.WriteFile(filepath.Join(dir, "xclip"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	t.Setenv("DISPLAY", ":0")
	for _, k := range []string{"WAYLAND_DISPLAY", "SSH_CONNECTION", "SSH_TTY"} {
		t.Setenv(k, "")
	}
	want := "héllo 世界\n  two\n"
	if err := (System{}).Write(want); err != nil {
		t.Fatal(err)
	}
	if got, err := (System{}).Read(); err != nil || got != want {
		t.Fatalf("%q %v", got, err)
	}
	os.WriteFile(filepath.Join(dir, "clip"), []byte{0x89, 'P', 'N', 'G', 0}, 0o644)
	if got, err := (System{}).Read(); err != nil || got != "" {
		t.Fatalf("a picture: %q %v", got, err)
	}
}

func TestUTF16(t *testing.T) {
	if got := utf16le("aé😀"); got != "\xff\xfea\x00\xe9\x00\x3d\xd8\x00\xde" {
		t.Fatalf("%q", got)
	}
}
