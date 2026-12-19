package lsp

import (
	"os"
	"path/filepath"
	"testing"
)

// The tests that start real language servers are in internal/langs, where
// the servers are defined.

func TestTailwindRootDetection(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "testdata"))
	app := filepath.Join(root, "tailwind", "src", "App.tsx")
	if got := TailwindRoot(app, root, nil); got != filepath.Join(root, "tailwind") {
		t.Fatalf("tailwind root %q", got)
	}
	ts := filepath.Join(root, "ts", "src", "main.ts")
	if got := TailwindRoot(ts, filepath.Join(root, "ts"), nil); got != "" {
		t.Fatalf("ts fixture has no tailwind: %q", got)
	}
	// v4: a CSS file importing tailwindcss.
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "src"), 0o755)
	os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0o644)
	os.WriteFile(filepath.Join(dir, "src", "app.css"), []byte(`@import "tailwindcss";`), 0o644)
	if got := TailwindRoot(filepath.Join(dir, "src", "x.tsx"), dir, nil); got != dir {
		t.Fatalf("v4 root %q", got)
	}
}

func TestFindRootGoWorkBeatsGoMod(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "mod"), 0o755)
	os.WriteFile(filepath.Join(dir, "go.work"), []byte("go 1.22"), 0o644)
	os.WriteFile(filepath.Join(dir, "mod", "go.mod"), []byte("module x"), 0o644)
	if got := (&Spec{RootMarkers: []string{"go.work", "go.mod"}}).FindRoot(filepath.Join(dir, "mod", "a.go"), dir); got != dir {
		t.Fatalf("root %q", got)
	}
}
