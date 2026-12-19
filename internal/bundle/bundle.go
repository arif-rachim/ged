// Package bundle unpacks the Python, Node.js and language servers that a
// "full" build of ged carries inside its own binary, and puts them on PATH.
//
// The payload is a tar.gz made by scripts/bundle.sh:
//
//	bin/      launchers for the language servers, gopls, marksman, ruff
//	node/     Node.js (node, npm)
//	python/   Python (python-build-standalone)
//	servers/  the npm packages of the language servers
//
// It is unpacked once per payload into DataDir/bundle/<id>. Its folders go at
// the end of PATH, so programs the user installed still win.
package bundle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Present reports whether this binary carries a bundle.
func Present() bool { return len(payload) > 0 }

// Manifest lists what the bundle holds, one "name version" per line.
func Manifest() string { return strings.TrimSpace(manifest) }

// id names the folder of this payload; a new build gets a new folder.
func id() string {
	sum := sha256.Sum256([]byte(manifest))
	return hex.EncodeToString(sum[:6])
}

// Setup unpacks the bundle under dataDir when needed and adds its folders
// to PATH. notify is called before a (slow) first unpack. It returns the
// bundle folder, or "" for a build without one.
func Setup(dataDir string, notify func()) (string, error) {
	if !Present() {
		return "", nil
	}
	base := filepath.Join(dataDir, "bundle")
	dir := filepath.Join(base, id())
	if _, err := os.Stat(filepath.Join(dir, ".complete")); err != nil {
		if notify != nil {
			notify()
		}
		if err := unpack(payload, base, dir); err != nil {
			return "", err
		}
		removeOld(base, filepath.Base(dir))
	}
	AddToPath(dir)
	active = dir
	return dir, nil
}

// active is the bundle folder in use, "" without one.
var active string

// Owns reports whether the program at path came with the bundle.
func Owns(path string) bool {
	return active != "" && strings.HasPrefix(path, active+string(filepath.Separator))
}

// unpack extracts into a temporary folder next to dir, then renames it, so
// a cut-off unpack never looks complete.
func unpack(data []byte, base, dir string) error {
	if err := os.MkdirAll(base, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(base, ".unpack-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := Extract(bytes.NewReader(data), tmp); err != nil {
		return fmt.Errorf("unpacking the bundled tools: %w", err)
	}
	if err := os.WriteFile(filepath.Join(tmp, ".complete"), []byte(manifest), 0o644); err != nil {
		return err
	}
	_ = os.RemoveAll(dir) // an old, incomplete unpack
	if err := os.Rename(tmp, dir); err != nil {
		// Another ged may have unpacked it at the same time.
		if _, serr := os.Stat(filepath.Join(dir, ".complete")); serr == nil {
			return nil
		}
		return err
	}
	return nil
}

// removeOld deletes the bundles of earlier builds (best effort; a running
// older ged keeps the files it has open on Unix).
func removeOld(base, keep string) {
	entries, _ := os.ReadDir(base)
	for _, e := range entries {
		if e.IsDir() && e.Name() != keep && !strings.HasPrefix(e.Name(), ".unpack-") {
			_ = os.RemoveAll(filepath.Join(base, e.Name()))
		}
	}
}

// Extract writes a tar.gz stream into dst. Entries may not leave dst.
func Extract(r io.Reader, dst string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.FromSlash(strings.TrimPrefix(h.Name, "./"))
		if name == "" || name == "." {
			continue
		}
		if !filepath.IsLocal(name) {
			return fmt.Errorf("bad path in bundle: %s", h.Name)
		}
		p := filepath.Join(dst, name)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := writeFile(p, tr, h.FileInfo().Mode().Perm()); err != nil {
				return err
			}
		case tar.TypeSymlink:
			target := filepath.FromSlash(h.Linkname)
			if filepath.IsAbs(target) || !filepath.IsLocal(filepath.Join(filepath.Dir(name), target)) {
				return fmt.Errorf("bad link in bundle: %s -> %s", h.Name, h.Linkname)
			}
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(target, p); err != nil {
				return err
			}
		case tar.TypeLink:
			src := filepath.FromSlash(h.Linkname)
			if !filepath.IsLocal(src) {
				return fmt.Errorf("bad link in bundle: %s -> %s", h.Name, h.Linkname)
			}
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := os.Link(filepath.Join(dst, src), p); err != nil {
				return err
			}
		}
	}
}

func writeFile(p string, r io.Reader, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm|0o200)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// Dirs are the folders of a bundle that hold programs.
func Dirs(dir string) []string {
	if runtime.GOOS == "windows" {
		return []string{
			filepath.Join(dir, "bin"),
			filepath.Join(dir, "node"),
			filepath.Join(dir, "python"),
			filepath.Join(dir, "python", "Scripts"),
		}
	}
	return []string{
		filepath.Join(dir, "bin"),
		filepath.Join(dir, "node", "bin"),
		filepath.Join(dir, "python", "bin"),
	}
}

// AddToPath appends the bundle's folders to PATH, for ged and every program
// it starts.
func AddToPath(dir string) {
	parts := filepath.SplitList(os.Getenv("PATH"))
	have := map[string]bool{}
	for _, p := range parts {
		have[p] = true
	}
	for _, d := range Dirs(dir) {
		if !have[d] {
			parts = append(parts, d)
		}
	}
	os.Setenv("PATH", strings.Join(parts, string(os.PathListSeparator)))
}
