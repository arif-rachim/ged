package bundle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type entry struct {
	name, body, link string
	typ              byte
	mode             int64
}

func makeTarGz(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: e.mode, Linkname: e.link, Size: int64(len(e.body))}
		if e.typ != tar.TypeReg {
			h.Size = 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if e.typ == tar.TypeReg {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestExtract(t *testing.T) {
	data := makeTarGz(t, []entry{
		{name: "./bin/", typ: tar.TypeDir, mode: 0o755},
		{name: "./bin/tool", typ: tar.TypeReg, mode: 0o755, body: "#!/bin/sh\necho hi\n"},
		{name: "./python/bin/python3.14", typ: tar.TypeReg, mode: 0o755, body: "py"},
		{name: "./python/bin/python3", typ: tar.TypeSymlink, link: "python3.14"},
	})
	dst := t.TempDir()
	if err := Extract(bytes.NewReader(data), dst); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(dst, "bin", "tool"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("tool lost its exec bit: %v", fi.Mode())
	}
	if runtime.GOOS != "windows" {
		b, err := os.ReadFile(filepath.Join(dst, "python", "bin", "python3"))
		if err != nil || string(b) != "py" {
			t.Errorf("symlink: %q %v", b, err)
		}
	}
}

func TestExtractRejectsEscapes(t *testing.T) {
	for _, e := range []entry{
		{name: "../evil", typ: tar.TypeReg, mode: 0o644, body: "x"},
		{name: "/abs", typ: tar.TypeReg, mode: 0o644, body: "x"},
		{name: "a/link", typ: tar.TypeSymlink, link: "../../etc/passwd"},
		{name: "a/link", typ: tar.TypeSymlink, link: "/etc/passwd"},
	} {
		if err := Extract(bytes.NewReader(makeTarGz(t, []entry{e})), t.TempDir()); err == nil {
			t.Errorf("%s -> %s: want an error", e.name, e.link)
		}
	}
}

func TestSetupUnpacksOnceAndAddsToPath(t *testing.T) {
	oldP, oldM := payload, manifest
	t.Cleanup(func() { payload, manifest = oldP, oldM })
	payload = makeTarGz(t, []entry{{name: "bin/x", typ: tar.TypeReg, mode: 0o755, body: "x"}})
	manifest = "node v1\npython 3\n"
	t.Setenv("PATH", "/usr/bin")

	data := t.TempDir()
	os.MkdirAll(filepath.Join(data, "bundle", "oldbuild"), 0o755)
	calls := 0
	dir, err := Setup(data, func() { calls++ })
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("notify called %d times", calls)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "x")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(data, "bundle", "oldbuild")); !os.IsNotExist(err) {
		t.Error("the old bundle was not removed")
	}
	path := filepath.SplitList(os.Getenv("PATH"))
	if path[0] != "/usr/bin" || !strings.Contains(os.Getenv("PATH"), filepath.Join(dir, "bin")) {
		t.Errorf("PATH = %q", os.Getenv("PATH"))
	}
	if _, err := Setup(data, func() { calls++ }); err != nil || calls != 1 {
		t.Errorf("second Setup unpacked again (calls=%d, err=%v)", calls, err)
	}
	if n := strings.Count(os.Getenv("PATH"), filepath.Join(dir, "bin")); n != 1 {
		t.Errorf("bin is on PATH %d times", n)
	}
}

func TestSetupWithoutBundle(t *testing.T) {
	oldP := payload
	t.Cleanup(func() { payload = oldP })
	payload = nil
	if dir, err := Setup(t.TempDir(), nil); dir != "" || err != nil {
		t.Errorf("got %q, %v", dir, err)
	}
}

func TestOwns(t *testing.T) {
	old := active
	t.Cleanup(func() { active = old })
	active = ""
	if Owns("/x/bin/tsgo") {
		t.Error("no bundle owns nothing")
	}
	active = filepath.Join("/data", "bundle", "abc")
	if !Owns(filepath.Join(active, "bin", "tsgo")) || Owns(filepath.Join("/data", "bundle", "abcd", "bin", "tsgo")) {
		t.Error("wrong owner check")
	}
}
