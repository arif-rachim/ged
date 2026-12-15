// Package backup stores hot backups of modified buffers for crash recovery.
package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/arif-rachim/ged/internal/fileio"
)

// Entry is one backed-up buffer.
type Entry struct {
	Path    string    `json:"path"` // absolute path of the original file
	Text    string    `json:"text"`
	Line    int       `json:"line"`
	Col     int       `json:"col"`
	Time    time.Time `json:"time"`
	HotExit bool      `json:"hot_exit"` // saved by a hot exit: restore silently
}

// Store is a directory of backups keyed by file path.
type Store struct {
	Dir string
}

// New returns a store in dir (created on first write).
func New(dir string) *Store { return &Store{Dir: dir} }

func (s *Store) file(path string) string {
	h := sha256.Sum256([]byte(path))
	return filepath.Join(s.Dir, hex.EncodeToString(h[:12])+".json")
}

// Write saves e atomically.
func (s *Store) Write(e Entry) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return fileio.Write(s.file(e.Path), data)
}

// Read returns the backup for path, or nil when there is none.
func (s *Store) Read(path string) (*Entry, error) {
	data, err := os.ReadFile(s.file(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var e Entry
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// Delete removes the backup for path.
func (s *Store) Delete(path string) {
	_ = os.Remove(s.file(path))
}

// List returns every backup.
func (s *Store) List() []Entry {
	ents, _ := os.ReadDir(s.Dir)
	var out []Entry
	for _, de := range ents {
		if filepath.Ext(de.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.Dir, de.Name()))
		if err != nil {
			continue
		}
		var e Entry
		if json.Unmarshal(data, &e) == nil {
			out = append(out, e)
		}
	}
	return out
}
