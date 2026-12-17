//go:build unix

package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func collect(t *testing.T, script string, during func(*Process)) (string, error) {
	t.Helper()
	var out []string
	exit := make(chan error, 1)
	p, err := Start(t.TempDir(), []string{"sh", "-c", script}, func(l []string) { out = append(out, l...) }, func(err error) { exit <- err })
	if err != nil {
		t.Fatal(err)
	}
	if during != nil {
		during(p)
	}
	select {
	case err := <-exit:
		return strings.Join(out, "\n"), err
	case <-time.After(10 * time.Second):
		t.Fatal("no end")
	}
	return "", nil
}

func TestOutput(t *testing.T) {
	out, err := collect(t, `printf 'a\tb\n\033[31mred\033[0m\r\n10%%\r20%%\rdone\nlast'; echo err >&2; exit 3`, nil)
	if out != "a    b\nred\ndone\nlasterr" || err == nil || !strings.Contains(err.Error(), "3") {
		t.Fatalf("%q %v", out, err)
	}
	if _, err := Start(t.TempDir(), []string{"no-such-program-x"}, nil, nil); err == nil {
		t.Fatal("no error")
	}
	// Something left in the background does not hold the result back.
	start := time.Now()
	if _, err := collect(t, `sleep 8 & echo x`, nil); err != nil || time.Since(start) > 5*time.Second {
		t.Fatalf("%v after %v", err, time.Since(start))
	}
}

func TestStopEndsChildren(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "alive")
	_, err := collect(t, `(sleep 1; touch `+mark+`) & wait`, func(p *Process) {
		time.Sleep(200 * time.Millisecond)
		p.Stop()
		if !p.Stopped() {
			t.Error("not marked")
		}
	})
	if err == nil {
		t.Fatal("ended well?")
	}
	time.Sleep(1200 * time.Millisecond)
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("the child went on")
	}
	// One that ignores the polite way.
	start := time.Now()
	collect(t, `trap '' TERM; while :; do sleep 0.1; done`, func(p *Process) { time.Sleep(100 * time.Millisecond); p.Stop() })
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v", d)
	}
}
