package fileio

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteKeepsPermsAndRecreates(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.sh")
	os.WriteFile(p, []byte("old"), 0o755)
	if err := Write(p, []byte("new")); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(p)
	if fi.Mode().Perm() != 0o755 {
		t.Fatalf("perm = %v", fi.Mode())
	}
	if b, _ := os.ReadFile(p); string(b) != "new" {
		t.Fatalf("content %q", b)
	}
	os.Remove(p)
	if err := Write(p, []byte("again")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "again" {
		t.Fatalf("recreate %q", b)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("temp files left: %v", entries)
	}
}

func TestWriteSymlinkInPlace(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	link := filepath.Join(dir, "link.txt")
	os.WriteFile(target, []byte("x"), 0o644)
	os.Symlink(target, link)
	if err := Write(link, []byte("via link")); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("symlink replaced by a file")
	}
	if b, _ := os.ReadFile(target); string(b) != "via link" {
		t.Fatalf("target %q", b)
	}
}

func TestWriteHardlinkInPlace(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	os.WriteFile(a, []byte("x"), 0o644)
	if err := os.Link(a, b); err != nil {
		t.Skip("no hard links")
	}
	Write(a, []byte("both"))
	if got, _ := os.ReadFile(b); string(got) != "both" {
		t.Fatalf("hard link broken: %q", got)
	}
}

func TestFingerprint(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	os.WriteFile(p, []byte("abc"), 0o644)
	a := Take(p)
	if !a.Exists || a.Size != 3 || a.Hash != HashOf([]byte("abc")) {
		t.Fatalf("%+v", a)
	}
	if Take(filepath.Join(t.TempDir(), "none")).Exists {
		t.Fatal("missing file exists")
	}
}
