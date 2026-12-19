package javascript

import (
	"os"
	"path/filepath"
	"testing"
)

func touch(t *testing.T, p string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, nil, 0o755); err != nil {
		t.Fatal(err)
	}
}

// tsserver.js is found next to typescript-language-server however it was
// installed, and the project's own TypeScript wins.
func TestTSServer(t *testing.T) {
	dir := t.TempDir()
	// ged's own install and npm -g: node_modules/.bin links into the package.
	touch(t, filepath.Join(dir, "a", "node_modules", "typescript-language-server", "lib", "cli.mjs"))
	touch(t, filepath.Join(dir, "a", "node_modules", "typescript", "lib", "tsserver.js"))
	os.MkdirAll(filepath.Join(dir, "a", "node_modules", ".bin"), 0o755)
	link := filepath.Join(dir, "a", "node_modules", ".bin", "typescript-language-server")
	os.Symlink("../typescript-language-server/lib/cli.mjs", link)
	if got := TSServer([]string{link}); got != filepath.Join(dir, "a", "node_modules", "typescript", "lib", "tsserver.js") {
		t.Errorf("npm: %q", got)
	}
	// The full build: bin/ launchers beside servers/node_modules.
	touch(t, filepath.Join(dir, "b", "bin", "typescript-language-server"))
	touch(t, filepath.Join(dir, "b", "servers", "node_modules", "typescript", "lib", "tsserver.js"))
	if got := TSServer([]string{filepath.Join(dir, "b", "bin", "typescript-language-server")}); got != filepath.Join(dir, "b", "servers", "node_modules", "typescript", "lib", "tsserver.js") {
		t.Errorf("bundle: %q", got)
	}
	// TypeScript 7 has no tsserver.js.
	touch(t, filepath.Join(dir, "c", "bin", "typescript-language-server"))
	if got := TSServer([]string{filepath.Join(dir, "c", "bin", "typescript-language-server")}); got != "" {
		t.Errorf("none: %q", got)
	}
	cmd := []string{link, "--stdio"}
	if tsserverOptions(filepath.Join(dir, "proj"), cmd) == nil {
		t.Error("a project without TypeScript gets ged's")
	}
	touch(t, filepath.Join(dir, "proj", "node_modules", "typescript", "lib", "tsserver.js"))
	if o := tsserverOptions(filepath.Join(dir, "proj"), cmd); o != nil {
		t.Errorf("the project's own TypeScript wins: %v", o)
	}
	if tsserverOptions(dir, []string{"/x/tsgo", "--lsp"}) != nil {
		t.Error("only for typescript-language-server")
	}
}
