// Package run starts a program for the editor and streams its output.
package run

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/ansi"
)

const (
	batchTime = 50 * time.Millisecond
	maxLine   = 4096
)

// Process is a running program.
type Process struct {
	cmd     *exec.Cmd
	mu      sync.Mutex
	done    bool
	stopped bool
}

// Start runs args in dir. onLines gets the output in batches, as plain
// text; onExit is called once, after the last of them.
func Start(dir string, args []string, onLines func([]string), onExit func(error)) (*Process, error) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	// Colours and progress bars are for terminals.
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "FORCE_COLOR=0", "TERM=dumb")
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = w, w
	ownGroup(cmd)
	err = cmd.Start()
	w.Close()
	if err != nil {
		r.Close()
		return nil, err
	}
	p := &Process{cmd: cmd}
	lines := make(chan string, 256)
	go func() {
		defer close(lines)
		read(r, lines)
	}()
	waited := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		p.mu.Lock()
		p.done = true
		p.mu.Unlock()
		// A program left behind may keep the pipe open for ever.
		time.AfterFunc(time.Second, func() { r.Close() })
		waited <- err
	}()
	go func() {
		batch(lines, onLines)
		onExit(<-waited)
	}()
	return p, nil
}

func read(r io.Reader, out chan<- string) {
	br := bufio.NewReaderSize(r, maxLine)
	for {
		b, more, err := br.ReadLine()
		if err != nil {
			return
		}
		s := string(b)
		for more && err == nil { // the rest of a very long line
			_, more, err = br.ReadLine()
		}
		out <- clean(s)
	}
}

// clean removes escape sequences, and what a progress bar overwrote.
func clean(s string) string {
	s = strings.TrimRight(ansi.Strip(s), "\r")
	if i := strings.LastIndexByte(s, '\r'); i >= 0 {
		s = s[i+1:]
	}
	return strings.ReplaceAll(s, "\t", "    ")
}

func batch(in <-chan string, out func([]string)) {
	for l := range in {
		lines := []string{l}
		t := time.After(batchTime)
	collect:
		for len(lines) < 1000 {
			select {
			case l, ok := <-in:
				if !ok {
					break collect
				}
				lines = append(lines, l)
			case <-t:
				break collect
			}
		}
		out(lines)
	}
}

// Stop ends the program and the ones it started: politely first, and for
// good after two seconds.
func (p *Process) Stop() {
	p.mu.Lock()
	again := p.stopped
	p.stopped = true
	p.mu.Unlock()
	p.signal(again)
	if !again {
		time.AfterFunc(2*time.Second, func() { p.signal(true) })
	}
}

// Kill ends it at once.
func (p *Process) Kill() { p.signal(true) }

func (p *Process) signal(kill bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.done {
		endGroup(p.cmd, kill)
	}
}

// Stopped reports whether Stop was called.
func (p *Process) Stopped() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stopped
}
