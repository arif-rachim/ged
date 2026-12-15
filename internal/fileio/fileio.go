// Package fileio reads and safely writes files and fingerprints them so the
// editor can recognise its own writes.
package fileio

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Fingerprint identifies one version of a file on disk.
type Fingerprint struct {
	Exists  bool
	Size    int64
	ModTime time.Time
	Hash    [32]byte
}

// Stat returns size and mtime only (cheap).
func Stat(path string) Fingerprint {
	fi, err := os.Stat(path)
	if err != nil {
		return Fingerprint{}
	}
	return Fingerprint{Exists: true, Size: fi.Size(), ModTime: fi.ModTime()}
}

// Take returns a full fingerprint including the content hash.
func Take(path string) Fingerprint {
	data, err := os.ReadFile(path)
	if err != nil {
		return Fingerprint{}
	}
	fp := Stat(path)
	fp.Hash = sha256.Sum256(data)
	return fp
}

// Of returns the fingerprint for content that is about to be (or was just)
// written to path.
func Of(path string, data []byte) Fingerprint {
	fp := Stat(path)
	fp.Hash = sha256.Sum256(data)
	return fp
}

// SameStat compares size and mtime.
func (f Fingerprint) SameStat(g Fingerprint) bool {
	return f.Exists == g.Exists && f.Size == g.Size && f.ModTime.Equal(g.ModTime)
}

// HashOf hashes data.
func HashOf(data []byte) [32]byte { return sha256.Sum256(data) }

// Write saves data to path safely: write to a temp file in the same
// directory, fsync, then rename over the original keeping its permissions.
// Symlinks and hard-linked files are written in place so the link survives.
// A missing file (deleted on disk) is recreated.
func Write(path string, data []byte) error {
	perm := fs.FileMode(0o644)
	lfi, lerr := os.Lstat(path)
	if lerr == nil {
		perm = lfi.Mode().Perm()
		if lfi.Mode()&fs.ModeSymlink != 0 || linkCount(lfi) > 1 {
			return writeInPlace(path, data, perm)
		}
	} else if !errors.Is(lerr, fs.ErrNotExist) {
		return lerr
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".ged-*")
	if err != nil {
		// Directory not writable for new files: try in place.
		return writeInPlace(path, data, perm)
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func writeInPlace(path string, data []byte, perm fs.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}


// IsReadOnly reports whether the current user cannot write path.
func IsReadOnly(path string) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	if fi.Mode().Perm()&0o222 == 0 {
		return true
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return errors.Is(err, fs.ErrPermission)
	}
	f.Close()
	return false
}
