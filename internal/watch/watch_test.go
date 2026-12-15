package watch

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func collect(t *testing.T) (*Watcher, chan []string) {
	ch := make(chan []string, 10)
	w, err := New(50*time.Millisecond, func(p []string) { sort.Strings(p); ch <- p })
	if err != nil {
		t.Skip("fsnotify unavailable:", err)
	}
	t.Cleanup(func() { w.Close() })
	return w, ch
}

func wait(t *testing.T, ch chan []string) []string {
	select {
	case p := <-ch:
		return p
	case <-time.After(3 * time.Second):
		t.Fatal("no event")
		return nil
	}
}

func TestAtomicRenameDetected(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "a.txt")
	os.WriteFile(f, []byte("1"), 0o644)
	w, ch := collect(t)
	w.AddFile(f)
	tmp := filepath.Join(dir, ".a.tmp")
	os.WriteFile(tmp, []byte("2"), 0o644)
	os.Rename(tmp, f)
	got := wait(t, ch)
	if len(got) != 1 || got[0] != f {
		t.Fatalf("got %v", got)
	}
}

func TestBatching(t *testing.T) {
	dir := t.TempDir()
	w, ch := collect(t)
	var files []string
	for i := 0; i < 50; i++ {
		f := filepath.Join(dir, "f"+string(rune('a'+i%26))+string(rune('a'+i/26))+".txt")
		os.WriteFile(f, []byte("x"), 0o644)
		w.AddFile(f)
		files = append(files, f)
	}
	time.Sleep(150 * time.Millisecond)
	// drain creation events (none expected since files were added after)
	select {
	case <-ch:
	default:
	}
	for _, f := range files {
		os.WriteFile(f, []byte("changed"), 0o644)
	}
	got := wait(t, ch)
	if len(got) != 50 {
		t.Fatalf("batch has %d paths", len(got))
	}
}

func TestUntrackedIgnored(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "a.txt")
	w, ch := collect(t)
	w.AddFile(f)
	os.WriteFile(filepath.Join(dir, "other.txt"), []byte("x"), 0o644)
	select {
	case p := <-ch:
		t.Fatalf("unexpected %v", p)
	case <-time.After(200 * time.Millisecond):
	}
}
