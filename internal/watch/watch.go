// Package watch reports changed files. It watches parent directories (so
// atomic rename-saves and delete-then-recreate are seen), debounces events
// and delivers them in batches.
package watch

import (
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Watcher batches file-system events.
type Watcher struct {
	fs       *fsnotify.Watcher
	deliver  func(paths []string)
	debounce time.Duration

	mu      sync.Mutex
	dirs    map[string]int  // watched directory -> refcount
	files   map[string]bool // individually tracked files
	project map[string]bool // directories watched for all files
	pending map[string]bool
	timer   *time.Timer
	closed  bool
}

// New starts a watcher. deliver is called from a goroutine with a batch of
// absolute paths after debounce of quiet time.
func New(debounce time.Duration, deliver func(paths []string)) (*Watcher, error) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{
		fs: fw, deliver: deliver, debounce: debounce,
		dirs: map[string]int{}, files: map[string]bool{}, project: map[string]bool{}, pending: map[string]bool{},
	}
	go w.loop()
	return w, nil
}

func (w *Watcher) loop() {
	for {
		select {
		case ev, ok := <-w.fs.Events:
			if !ok {
				return
			}
			if ev.Op == fsnotify.Chmod {
				continue
			}
			w.event(ev.Name)
		case _, ok := <-w.fs.Errors:
			if !ok {
				return
			}
		}
	}
}

func (w *Watcher) event(name string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	dir := filepath.Dir(name)
	if !w.files[name] && !w.project[dir] {
		return
	}
	w.pending[name] = true
	if w.timer == nil {
		w.timer = time.AfterFunc(w.debounce, w.flush)
	} else {
		w.timer.Reset(w.debounce)
	}
}

func (w *Watcher) flush() {
	w.mu.Lock()
	paths := make([]string, 0, len(w.pending))
	for p := range w.pending {
		paths = append(paths, p)
	}
	w.pending = map[string]bool{}
	w.timer = nil
	closed := w.closed
	w.mu.Unlock()
	if len(paths) > 0 && !closed {
		w.deliver(paths)
	}
}

func (w *Watcher) addDir(dir string) error {
	if w.dirs[dir] == 0 {
		if err := w.fs.Add(dir); err != nil {
			return err
		}
	}
	w.dirs[dir]++
	return nil
}

func (w *Watcher) removeDir(dir string) {
	w.dirs[dir]--
	if w.dirs[dir] <= 0 {
		delete(w.dirs, dir)
		_ = w.fs.Remove(dir)
	}
}

// AddFile starts tracking one file by watching its directory.
func (w *Watcher) AddFile(path string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.files[path] {
		return nil
	}
	if err := w.addDir(filepath.Dir(path)); err != nil {
		return err
	}
	w.files[path] = true
	return nil
}

// RemoveFile stops tracking a file.
func (w *Watcher) RemoveFile(path string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.files[path] {
		return
	}
	delete(w.files, path)
	w.removeDir(filepath.Dir(path))
}

// AddDir reports every file change directly inside dir (not recursive).
func (w *Watcher) AddDir(dir string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.project[dir] {
		return nil
	}
	if err := w.addDir(dir); err != nil {
		return err
	}
	w.project[dir] = true
	return nil
}

// Close stops the watcher.
func (w *Watcher) Close() error {
	w.mu.Lock()
	w.closed = true
	if w.timer != nil {
		w.timer.Stop()
	}
	w.mu.Unlock()
	return w.fs.Close()
}
