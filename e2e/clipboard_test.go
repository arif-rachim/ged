//go:build !windows

package e2e

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Copy and paste with other programs: an xclip that keeps the clipboard in
// a file stands for the desktop.
func TestClipboardOfTheDesktop(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("would use the real clipboard")
	}
	bin := t.TempDir()
	clip := filepath.Join(bin, "clip")
	script := "#!/bin/sh\nif [ \"$1\" = -in ]; then cat > '" + clip + ".new'; exec mv '" + clip + ".new' '" + clip + "'; fi\nexec cat '" + clip + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "xclip"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	set := func(text string) { writeFile(t, clip, text) }
	want := func(text string) {
		t.Helper()
		var got []byte
		for range 100 {
			if got, _ = os.ReadFile(clip); string(got) == text {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("clipboard %q, want %q", got, text)
	}
	s := Start(t, Options{
		Files: map[string]string{"a.txt": "one\nneedle\n"}, Args: []string{"a.txt"},
		Env: []string{"PATH=" + bin + ":/usr/bin:/bin", "DISPLAY=:0", "WAYLAND_DISPLAY=", "SSH_CONNECTION=", "SSH_TTY="},
	})
	s.waitActive("a.txt")

	set("from the browser\n")
	s.Send("\x16!") // Ctrl+V and a letter right after it
	s.Save("a.txt", "from the browser\n!one\nneedle\n")

	set("needle")
	s.Press("ctrl+f")
	s.WaitFor("Find")
	s.Press("ctrl+v")
	s.WaitFor("› needle")
	s.WaitCursor(3, 7)
	set("")
	s.Press("ctrl+c")
	want("needle")
	s.Press("esc")

	set("a.txt")
	s.Press("alt+n")
	s.Press("ctrl+v")
	s.WaitFor("› a.txt")
	s.Press("esc")

	set("needle")
	s.Press("alt+f")
	s.WaitFor("Find in files")
	s.Press("ctrl+v")
	s.WaitFor("3:1  needle")
	s.Press("esc")

	s.Press("ctrl+home", "ctrl+c")
	want("from the browser\n")
}
