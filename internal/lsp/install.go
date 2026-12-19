package lsp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ged can install most servers into its own data folder, one folder per
// server. Nothing is installed globally, and a server on PATH always wins.

// Packages names what each package tool installs for a server.
type Packages struct {
	Npm []string
	Uv  string // Python tool package
	Go  string
}

// installDirs are the folders below Dir where installed programs end up.
func (s *Spec) installDirs() []string {
	if s.Dir == "" {
		return nil
	}
	return []string{filepath.Join(s.Dir, "node_modules", ".bin"), filepath.Join(s.Dir, "bin")}
}

// resolveInstalled finds a command among the programs ged installed.
func (s *Spec) resolveInstalled() ([]string, bool) {
	for _, c := range s.Commands {
		if len(c) == 0 || filepath.Base(c[0]) != c[0] {
			continue
		}
		for _, dir := range s.installDirs() {
			if p, err := exec.LookPath(filepath.Join(dir, c[0])); err == nil {
				return append([]string{p}, c[1:]...), true
			}
		}
	}
	return nil, false
}

// Managed reports whether the server in use is one ged installed.
func (s *Spec) Managed() bool {
	cmd, ok := s.Resolve()
	return ok && strings.HasPrefix(cmd[0], s.Dir+string(filepath.Separator)) && s.Dir != ""
}

// installCommand returns the command that installs the server and extra
// environment for it, using the first package tool that is present.
func (s *Spec) installCommand() (args, env []string, ok bool) {
	has := func(tool string) bool { _, err := exec.LookPath(tool); return err == nil }
	bin := filepath.Join(s.Dir, "bin")
	switch p := s.Packages; {
	case s.Dir == "":
	case len(p.Npm) > 0 && has("npm"):
		// Install scripts are not needed by any of these packages.
		args = []string{"npm", "install", "--prefix", s.Dir, "--ignore-scripts", "--no-audit", "--no-fund", "--loglevel=error"}
		for _, n := range p.Npm {
			args = append(args, n+"@latest")
		}
	case p.Uv != "" && has("uv"):
		args = []string{"uv", "tool", "install", "--upgrade", p.Uv}
		env = []string{"UV_TOOL_DIR=" + filepath.Join(s.Dir, "tools"), "UV_TOOL_BIN_DIR=" + bin}
	case p.Go != "" && has("go"):
		args = []string{"go", "install", p.Go + "@latest"}
		env = []string{"GOBIN=" + bin}
	}
	return args, env, args != nil
}

// CanInstall reports whether InstallServer has what it needs.
func (s *Spec) CanInstall() bool {
	_, _, ok := s.installCommand()
	return ok
}

// InstallTool names the program that installs the server ("npm").
func (s *Spec) InstallTool() string {
	args, _, ok := s.installCommand()
	if !ok {
		return ""
	}
	return args[0]
}

// Needs names the package tools that could install the server; "" when it
// has to be installed by hand.
func (s *Spec) Needs() string {
	var out []string
	if len(s.Packages.Npm) > 0 {
		out = append(out, "npm")
	}
	if s.Packages.Uv != "" {
		out = append(out, "uv")
	}
	if s.Packages.Go != "" {
		out = append(out, "go")
	}
	return strings.Join(out, " or ")
}

var installLocks sync.Map // folder -> *sync.Mutex

// InstallServer installs the latest version into Dir, or updates it.
func (s *Spec) InstallServer(ctx context.Context) error {
	args, env, ok := s.installCommand()
	if !ok {
		return errors.New("install it by hand: " + s.Install)
	}
	// Servers may share a folder.
	lock, _ := installLocks.LoadOrStore(s.Dir, &sync.Mutex{})
	lock.(*sync.Mutex).Lock()
	defer lock.(*sync.Mutex).Unlock()
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	// Not the project folder: its .npmrc or go.mod must not take part.
	cmd.Dir = s.Dir
	cmd.Env = append(os.Environ(), env...)
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return fmt.Errorf("%s took too long or was cancelled", args[0])
	}
	if err != nil {
		return fmt.Errorf("%s: %s", args[0], failureLine(string(out), err))
	}
	if _, ok := s.resolveInstalled(); !ok {
		return fmt.Errorf("%s finished, but %s is not there", args[0], s.Commands[0][0])
	}
	for _, name := range s.Warm {
		// Some helpers fetch their program on first use (ShellCheck): do
		// that now, or the first file opened gets nothing from them. The
		// server still works without them.
		if p := s.InstalledBin(name); p != "" {
			warm := exec.CommandContext(ctx, p, "--version")
			warm.Dir, warm.WaitDelay = s.Dir, 2*time.Second
			_ = warm.Run()
		}
	}
	return nil
}

// failureLine picks the line of a tool's output that says what went wrong.
func failureLine(out string, err error) string {
	last := ""
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		msg, isNpm := strings.CutPrefix(l, "npm error ")
		if isNpm && !strings.HasPrefix(msg, "code ") && !strings.HasPrefix(msg, "errno ") && !strings.HasPrefix(msg, "syscall ") {
			return msg
		}
		if l != "" {
			last = l
		}
	}
	if last == "" {
		return err.Error()
	}
	return last
}
