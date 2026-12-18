//go:build !windows

package e2e

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/creack/pty"
)

// gedBin is the path of the ged binary built once by TestMain.
var gedBin, coverDir string

func TestMain(m *testing.M) {
	os.Exit(runMain(m))
}

func runMain(m *testing.M) int {
	dir, err := os.MkdirTemp("", "ged-e2e-bin")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	gedBin = filepath.Join(dir, "ged")
	_, here, _, _ := runtime.Caller(0)
	repo := filepath.Dir(filepath.Dir(here))
	args := []string{"build", "-o", gedBin}
	// GED_COVERDIR=folder measures what these tests reach; see doc.go.
	if coverDir = os.Getenv("GED_COVERDIR"); coverDir != "" {
		args = append(args, "-cover", "-coverpkg=./...")
	}
	build := exec.Command("go", append(args, "./cmd/ged")...)
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building ged: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

// Default terminal size for a session.
const (
	termW = 120
	termH = 36
)

// waitTimeout bounds every wait for the screen or a file to change.
var waitTimeout = 10 * time.Second

// Session is one running ged process attached to a pseudo terminal whose
// output is fed into a virtual terminal emulator, so tests read the screen
// exactly as a user would see it.
type Session struct {
	t    *testing.T
	Root string // project folder, also the working directory
	Home string // HOME of the process: config, state and backups live here
	cmd  *exec.Cmd
	pty  *os.File
	emu  *cvt.SafeEmulator
	done chan struct{}
	err  error

	mu      sync.Mutex
	exited  bool
	waitErr error
}

// Options configures a session.
type Options struct {
	// Root and Home reuse the folders of an earlier session (to test what
	// survives a restart). Empty means fresh temporary folders.
	Root, Home string
	Files      map[string]string // files to create under Root
	Args       []string          // arguments after the flags (files to open)
	Config     string            // contents of config.toml ("" = no config file)
	Env        []string          // extra environment variables
	// LeavePATH keeps the real PATH so language servers can be found.
	// By default PATH only holds system tool folders so no language
	// server starts and tests are deterministic.
	LeavePATH bool
	// InstallPrompt lets ged offer to install missing language servers.
	InstallPrompt bool
	// NoRoot leaves out -root: ged finds the project from its arguments
	// or the working directory (Root).
	NoRoot bool
	W, H   int
}

// Start creates a project folder, writes the files and launches ged.
func Start(t *testing.T, o Options) *Session {
	t.Helper()
	root := o.Root
	if root == "" {
		root = t.TempDir()
		// Resolve symlinks (macOS /var -> /private/var) so paths match ged's.
		if r, err := filepath.EvalSymlinks(root); err == nil {
			root = r
		}
	}
	for name, body := range o.Files {
		writeFile(t, filepath.Join(root, name), body)
	}
	home := o.Home
	if home == "" {
		home = tempHome(t)
	}
	cfgPath := filepath.Join(home, "config.toml")
	// Whether npm or go is on the machine must not change what tests see.
	if !o.InstallPrompt {
		o.Config = "install_prompt = false\n" + o.Config
	}
	writeFile(t, cfgPath, o.Config)
	w, h := o.W, o.H
	if w == 0 {
		w = termW
	}
	if h == 0 {
		h = termH
	}

	args := []string{"-config", cfgPath}
	if !o.NoRoot {
		args = append(args, "-root", root)
	}
	args = append(args, o.Args...)
	cmd := exec.Command(gedBin, args...)
	cmd.Dir = root
	path := "/usr/bin:/bin"
	if o.LeavePATH {
		path = os.Getenv("PATH")
	}
	cmd.Env = append([]string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".data"),
		"XDG_STATE_HOME=" + filepath.Join(home, ".state"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"PATH=" + path,
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"LANG=C.UTF-8",
	}, o.Env...)
	if coverDir != "" {
		cmd.Env = append(cmd.Env, "GOCOVERDIR="+coverDir)
	}
	if o.LeavePATH {
		if gp := os.Getenv("GOPATH"); gp != "" {
			cmd.Env = append(cmd.Env, "GOPATH="+gp)
		}
		if gc := os.Getenv("GOCACHE"); gc != "" {
			cmd.Env = append(cmd.Env, "GOCACHE="+gc)
		}
		if gm := os.Getenv("GOMODCACHE"); gm != "" {
			cmd.Env = append(cmd.Env, "GOMODCACHE="+gm)
		}
	}

	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(w), Rows: uint16(h)})
	if err != nil {
		t.Fatalf("start ged: %v", err)
	}
	s := &Session{t: t, Root: root, Home: home, cmd: cmd, pty: f, emu: cvt.NewSafeEmulator(w, h), done: make(chan struct{})}

	// Program output -> emulator.
	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, err := f.Read(buf)
			if n > 0 {
				s.emu.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	// Emulator replies (cursor position, colour queries...) -> program.
	go func() {
		buf := make([]byte, 1024)
		for {
			n, err := s.emu.Read(buf)
			if n > 0 {
				f.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		err := cmd.Wait()
		s.mu.Lock()
		s.exited, s.waitErr = true, err
		s.mu.Unlock()
		close(s.done)
	}()

	t.Cleanup(func() {
		if !s.Exited() && coverDir != "" { // counts are written on the way out
			cmd.Process.Signal(syscall.SIGTERM)
			select {
			case <-s.done:
			case <-time.After(5 * time.Second):
			}
		}
		if !s.Exited() {
			cmd.Process.Kill()
			<-s.done
		}
		f.Close()
		if t.Failed() {
			t.Logf("screen at end of test:\n%s", s.Screen())
		}
	})
	return s
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Path returns the absolute path of a project file.
func (s *Session) Path(name string) string { return filepath.Join(s.Root, name) }

// Exited reports whether ged has exited.
func (s *Session) Exited() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exited
}

// Lines returns the visible screen as plain text, one string per row,
// trailing spaces removed.
func (s *Session) Lines() []string {
	w, h := s.emu.Width(), s.emu.Height()
	out := make([]string, h)
	for y := 0; y < h; y++ {
		var b strings.Builder
		for x := 0; x < w; x++ {
			c := s.emu.CellAt(x, y)
			if c == nil {
				b.WriteByte(' ')
				continue
			}
			if c.Width == 0 && c.Content == "" {
				continue // tail of a wide character
			}
			if c.Content == "" {
				b.WriteByte(' ')
			} else {
				b.WriteString(c.Content)
			}
		}
		out[y] = strings.TrimRight(b.String(), " ")
	}
	return out
}

// Screen returns the visible screen as one string.
func (s *Session) Screen() string { return strings.Join(s.Lines(), "\n") }

// Send writes raw bytes to the terminal input, as typed keys.
func (s *Session) Send(seq string) {
	s.t.Helper()
	if _, err := s.pty.Write([]byte(seq)); err != nil {
		s.t.Fatalf("write to ged: %v", err)
	}
	// Give the input reader a moment so separate sends are decoded as
	// separate events. A lone ESC needs longer: the reader waits 50ms for
	// more bytes before deciding it is Esc and not the start of Alt+key.
	if seq == "\x1b" {
		time.Sleep(150 * time.Millisecond)
	} else {
		time.Sleep(30 * time.Millisecond)
	}
}

// Type types text one character at a time; "\n" is sent as Enter.
func (s *Session) Type(text string) {
	s.t.Helper()
	for _, r := range text {
		if r == '\n' {
			r = '\r'
		}
		s.Send(string(r))
	}
}

// Press sends named keys, such as "ctrl+s", "alt+f", "f1", "enter".
func (s *Session) Press(keys ...string) {
	s.t.Helper()
	for _, k := range keys {
		seq, ok := keySeq(k)
		if !ok {
			s.t.Fatalf("unknown key %q", k)
		}
		s.Send(seq)
	}
}

var namedKeys = map[string]string{
	"enter": "\r", "tab": "\t", "shift+tab": "\x1b[Z", "esc": "\x1b", "backspace": "\x7f",
	"space": " ",
	"up":    "\x1b[A", "down": "\x1b[B", "right": "\x1b[C", "left": "\x1b[D",
	"home": "\x1b[H", "end": "\x1b[F", "delete": "\x1b[3~", "pgup": "\x1b[5~", "pgdown": "\x1b[6~",
	"shift+up": "\x1b[1;2A", "shift+down": "\x1b[1;2B", "shift+right": "\x1b[1;2C", "shift+left": "\x1b[1;2D",
	"shift+end": "\x1b[1;2F", "shift+home": "\x1b[1;2H",
	"ctrl+home": "\x1b[1;5H", "ctrl+end": "\x1b[1;5F",
	"alt+enter": "\x1b\r", "alt+right": "\x1b[1;3C", "alt+left": "\x1b[1;3D",
	"alt+shift+right": "\x1b[1;4C", "alt+shift+left": "\x1b[1;4D",
	"ctrl+pgdown": "\x1b[6;5~", "ctrl+pgup": "\x1b[5;5~",
	"f1": "\x1bOP", "f2": "\x1bOQ", "f3": "\x1bOR", "f4": "\x1bOS",
	"shift+f3": "\x1b[1;2R", "shift+f6": "\x1b[17;2~",
	"f5": "\x1b[15~", "f6": "\x1b[17~", "f7": "\x1b[18~", "f8": "\x1b[19~",
	"f9": "\x1b[20~", "f10": "\x1b[21~", "f11": "\x1b[23~", "f12": "\x1b[24~",
	"alt+f1": "\x1b[1;3P", "alt+f7": "\x1b[18;3~",
	"shift+f2": "\x1b[1;2Q", "ctrl+f1": "\x1b[1;5P",
	"ctrl+space": "\x00", "alt+space": "\x1b ",
	"ctrl+/": "\x1f",
}

// keySeq returns the bytes a legacy xterm sends for a key.
func keySeq(k string) (string, bool) {
	if s, ok := namedKeys[k]; ok {
		return s, true
	}
	switch {
	case strings.HasPrefix(k, "ctrl+") && len(k) == 6:
		c := k[5]
		if c >= 'a' && c <= 'z' {
			return string(rune(c - 'a' + 1)), true
		}
	case strings.HasPrefix(k, "alt+") && len(k) == 5:
		return "\x1b" + k[4:], true
	}
	return "", false
}

// WaitFor waits until the screen contains text.
func (s *Session) WaitFor(text string) {
	s.t.Helper()
	s.waitScreen("text "+strconvQuote(text), func(scr string) bool { return strings.Contains(scr, text) })
}

// WaitGone waits until the screen no longer contains text.
func (s *Session) WaitGone(text string) {
	s.t.Helper()
	s.waitScreen("text to disappear "+strconvQuote(text), func(scr string) bool { return !strings.Contains(scr, text) })
}

// WaitMatch waits until the screen matches the regular expression.
func (s *Session) WaitMatch(expr string) []string {
	s.t.Helper()
	re := regexp.MustCompile(expr)
	var m []string
	s.waitScreen("match "+expr, func(scr string) bool {
		m = re.FindStringSubmatch(scr)
		return m != nil
	})
	return m
}

func strconvQuote(s string) string { return fmt.Sprintf("%q", s) }

func (s *Session) waitScreen(what string, ok func(string) bool) {
	s.t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for {
		if ok(s.Screen()) {
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("timed out waiting for %s", what)
		}
		if s.Exited() {
			s.t.Fatalf("ged exited (%v) while waiting for %s", s.waitErr, what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// WaitFile waits until the file on disk has exactly the given content.
func (s *Session) WaitFile(name, want string) {
	s.t.Helper()
	deadline := time.Now().Add(waitTimeout)
	var got string
	for {
		b, err := os.ReadFile(s.Path(name))
		got = string(b)
		if err == nil && got == want {
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("file %s: timed out waiting for content\nwant:\n%s\ngot:\n%s", name, want, got)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// ReadFile returns a project file's content.
func (s *Session) ReadFile(name string) string {
	s.t.Helper()
	b, err := os.ReadFile(s.Path(name))
	if err != nil {
		s.t.Fatal(err)
	}
	return string(b)
}

// WaitExit waits for ged to exit and returns its error.
func (s *Session) WaitExit() error {
	s.t.Helper()
	select {
	case <-s.done:
		return s.waitErr
	case <-time.After(waitTimeout):
		s.t.Fatalf("ged did not exit\n%s", s.Screen())
		return errors.New("timeout")
	}
}

// Click clicks the left mouse button at screen cell (x, y), counted from 0.
func (s *Session) Click(x, y int) {
	s.t.Helper()
	s.emu.SendMouse(uv.MouseClickEvent{X: x, Y: y, Button: uv.MouseLeft})
	time.Sleep(20 * time.Millisecond)
	s.emu.SendMouse(uv.MouseReleaseEvent{X: x, Y: y, Button: uv.MouseLeft})
	time.Sleep(30 * time.Millisecond)
}

// Move moves the mouse to cell (x, y) without a button.
func (s *Session) Move(x, y int) {
	s.t.Helper()
	s.emu.SendMouse(uv.MouseMotionEvent{X: x, Y: y, Button: uv.MouseNone})
	time.Sleep(30 * time.Millisecond)
}

// Resize changes the size of the terminal window.
func (s *Session) Resize(w, h int) {
	s.t.Helper()
	s.emu.Resize(w, h)
	if err := pty.Setsize(s.pty, &pty.Winsize{Cols: uint16(w), Rows: uint16(h)}); err != nil {
		s.t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
}

// Locate returns the screen cell where text first appears. Only rows
// without wide characters before the match are reliable.
func (s *Session) Locate(text string) (x, y int) {
	s.t.Helper()
	for y, l := range s.Lines() {
		if i := strings.Index(l, text); i >= 0 {
			return len([]rune(l[:i])), y
		}
	}
	s.t.Fatalf("%q is not on screen", text)
	return 0, 0
}

// tabChosen reports whether the tab called name is the chosen one of a
// popup: drawn on a lighter ground than the popup.
func (s *Session) tabChosen(name string) bool {
	for y, l := range s.Lines() {
		if i := strings.Index(l, " "+name+" "); i >= 0 {
			x := len([]rune(l[:i])) + 1
			c, p := s.emu.CellAt(x, y), s.emu.CellAt(x-2, y)
			return c != nil && p != nil && c.Style.Bg != nil && fmt.Sprint(c.Style.Bg) != fmt.Sprint(p.Style.Bg)
		}
	}
	return false
}

// WaitTab waits until the tab called name is the chosen one of a popup.
func (s *Session) WaitTab(name string) {
	s.t.Helper()
	s.waitScreen("tab "+name, func(string) bool { return s.tabChosen(name) })
}

// StatusBar returns the bottom row of the screen.
func (s *Session) StatusBar() string {
	l := s.Lines()
	return l[len(l)-1]
}

// WaitCursor waits until the status bar shows the cursor at line:col.
func (s *Session) WaitCursor(line, col int) {
	s.t.Helper()
	want := fmt.Sprintf(" %d:%d ", line, col)
	s.waitScreen("cursor at "+strings.TrimSpace(want), func(string) bool {
		return strings.Contains(s.StatusBar()+" ", want)
	})
}

// Kill stops ged the hard way, as a crash would.
func (s *Session) Kill() {
	s.t.Helper()
	s.cmd.Process.Kill()
	<-s.done
}

// waitBackup waits until a backup file exists under the state folder.
func (s *Session) waitBackup() {
	s.t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		found := false
		filepath.WalkDir(filepath.Join(s.Home, ".state", "ged", "backup"), func(p string, d os.DirEntry, err error) error {
			// Not the temporary file, which is renamed once it is complete.
			if err == nil && !d.IsDir() && filepath.Ext(p) == ".json" {
				found = true
			}
			return nil
		})
		if found {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	s.t.Fatal("no backup was written")
}

func execOutput(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	return string(out), err
}

// WaitFirstResult waits until a picker shows query in its input row and
// the first result row right below it contains want. Waiting for want
// alone is not enough: the unfiltered list may already contain it, and
// Enter would then pick whatever is first.
func (s *Session) WaitFirstResult(query, want string) {
	s.t.Helper()
	s.waitScreen(fmt.Sprintf("first result %q for %q", want, query), func(string) bool {
		ls := s.Lines()
		for i := 0; i+1 < len(ls); i++ {
			if strings.Contains(ls[i], "› "+query) {
				if i+2 < len(ls) && strings.Contains(ls[i+1], "───") {
					i++ // the line under the input of a picker
				}
				return strings.Contains(ls[i+1], want)
			}
		}
		return false
	})
}

// tempHome is t.TempDir for a HOME: language servers may still write caches
// there for a moment after ged has quit.
func tempHome(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "ged-home")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for i := 0; i < 20 && os.RemoveAll(dir) != nil; i++ {
			time.Sleep(100 * time.Millisecond)
		}
	})
	return dir
}
