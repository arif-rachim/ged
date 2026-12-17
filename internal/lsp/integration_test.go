package lsp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These tests start real language servers on the fixture projects in
// testdata/. Each is skipped when its server binary is not installed.

type fixture struct {
	t     *testing.T
	root  string
	c     *Client
	texts map[string]string
}

func startFixture(t *testing.T, spec, dir string, open map[string]string) *fixture {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test")
	}
	s := DefaultSpecs[spec]
	cmd, ok := s.Resolve()
	if !ok {
		t.Skipf("%s server not installed (%s)", spec, s.Install)
	}
	root, _ := filepath.Abs(filepath.Join("..", "..", "testdata", dir))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c, err := Start(ctx, StartOptions{Name: spec, Command: cmd, Root: root, InitOptions: s.InitOptions, Settings: s.Settings})
	if err != nil {
		t.Fatalf("start %v: %v", cmd, err)
	}
	t.Cleanup(c.Shutdown)
	f := &fixture{t: t, root: root, c: c, texts: map[string]string{}}
	for name, langID := range open {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		f.texts[name] = string(data)
		if err := c.DidOpen(f.uri(name), langID, 0, string(data)); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *fixture) uri(name string) string { return PathToURI(filepath.Join(f.root, name)) }

// pos finds the nth (0-based) occurrence of needle in file, plus offset
// runes, and converts it to an LSP position in the server's encoding.
func (f *fixture) pos(name, needle string, nth, offset int) Position {
	text := f.texts[name]
	idx := -1
	from := 0
	for i := 0; i <= nth; i++ {
		j := strings.Index(text[from:], needle)
		if j < 0 {
			f.t.Fatalf("%q #%d not in %s", needle, nth, name)
		}
		idx = from + j
		from = idx + len(needle)
	}
	before := text[:idx]
	line := strings.Count(before, "\n")
	lineText := []rune(strings.Split(text, "\n")[line])
	col := len([]rune(before[strings.LastIndex(before, "\n")+1:])) + offset
	return Position{Line: line, Character: ToLSPChar(lineText, col, f.c.Encoding)}
}

// retry polls fn until it succeeds; servers index in the background.
func (f *fixture) retry(what string, fn func(ctx context.Context) (bool, string)) {
	deadline := time.Now().Add(45 * time.Second)
	last := ""
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		ok, msg := fn(ctx)
		cancel()
		if ok {
			return
		}
		last = msg
		time.Sleep(500 * time.Millisecond)
	}
	f.t.Fatalf("%s: %s", what, last)
}

func (f *fixture) expectDefinition(file string, at Position, wantFile string, wantLine int) {
	f.retry("definition", func(ctx context.Context) (bool, string) {
		locs, err := f.c.Locations(ctx, "definition", f.uri(file), at)
		if err != nil {
			return false, err.Error()
		}
		for _, l := range locs {
			if filepath.Base(URIToPath(l.URI)) == wantFile && l.Range.Start.Line == wantLine {
				return true, ""
			}
		}
		return false, "got " + describe(locs)
	})
}

func (f *fixture) expectReferences(file string, at Position, atLeast int) {
	f.retry("references", func(ctx context.Context) (bool, string) {
		locs, err := f.c.References(ctx, f.uri(file), at)
		if err != nil {
			return false, err.Error()
		}
		if len(locs) >= atLeast {
			return true, ""
		}
		return false, "got " + describe(locs)
	})
}

func describe(locs []Location) string {
	var parts []string
	for _, l := range locs {
		parts = append(parts, filepath.Base(URIToPath(l.URI))+":"+itoa(l.Range.Start.Line))
	}
	return "[" + strings.Join(parts, " ") + "]"
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func TestIntegrationTypeScript(t *testing.T) {
	f := startFixture(t, "typescript", "ts", map[string]string{"src/main.ts": "typescript", "src/user.ts": "typescript"})
	at := f.pos("src/main.ts", "getUserById", 1, 2)
	f.expectDefinition("src/main.ts", at, "user.ts", 5)
	f.expectReferences("src/user.ts", f.pos("src/user.ts", "getUserById", 0, 1), 4)
}

func TestIntegrationPython(t *testing.T) {
	f := startFixture(t, "python", "python", map[string]string{"main.py": "python", "pkg/user.py": "python"})
	f.expectDefinition("main.py", f.pos("main.py", "get_user_by_id", 1, 2), "user.py", 3)
	f.expectReferences("pkg/user.py", f.pos("pkg/user.py", "get_user_by_id", 0, 1), 2)
}

func TestIntegrationGo(t *testing.T) {
	f := startFixture(t, "go", "go", map[string]string{"main.go": "go", "user.go": "go"})
	f.expectDefinition("main.go", f.pos("main.go", "GetUserByID", 0, 2), "user.go", 6)
	f.expectReferences("user.go", f.pos("user.go", "GetUserByID", 1, 1), 3)
	// Call hierarchy: GetUserByID is called by main and FindAll.
	f.retry("incoming calls", func(ctx context.Context) (bool, string) {
		items, err := f.c.PrepareCallHierarchy(ctx, f.uri("user.go"), f.pos("user.go", "GetUserByID", 1, 1))
		if err != nil || len(items) == 0 {
			return false, "prepare failed"
		}
		calls, err := f.c.IncomingCalls(ctx, items[0])
		if err != nil {
			return false, err.Error()
		}
		names := map[string]bool{}
		for _, c := range calls {
			names[c.From.Name] = true
		}
		return names["main"] && names["FindAll"], "callers " + itoa(len(calls))
	})
}

func TestIntegrationYAML(t *testing.T) {
	f := startFixture(t, "yaml", "yaml", map[string]string{"compose.yaml": "yaml"})
	// *base alias -> the node anchored by &base (its value starts on line 1).
	f.expectDefinition("compose.yaml", f.pos("compose.yaml", "*base", 0, 2), "compose.yaml", 1)
	if f.c.Has("referencesProvider") {
		f.expectReferences("compose.yaml", f.pos("compose.yaml", "&base", 0, 2), 1)
	}
}

func TestIntegrationBash(t *testing.T) {
	f := startFixture(t, "bash", "bash", map[string]string{"main.sh": "shellscript", "lib.sh": "shellscript"})
	f.expectDefinition("main.sh", f.pos("main.sh", "greet_user", 0, 2), "lib.sh", 2)
	f.expectReferences("main.sh", f.pos("main.sh", "greet_user", 0, 2), 2)
}

func TestIntegrationMarkdown(t *testing.T) {
	f := startFixture(t, "markdown", "markdown", map[string]string{"index.md": "markdown", "guide.md": "markdown"})
	f.expectDefinition("index.md", f.pos("index.md", "guide.md#setup", 0, 10), "guide.md", 2)
	f.expectReferences("guide.md", f.pos("guide.md", "Setup", 0, 1), 2)
}

func TestIntegrationTailwindHover(t *testing.T) {
	f := startFixture(t, "tailwind", "tailwind", map[string]string{"src/App.tsx": "typescriptreact"})
	at := f.pos("src/App.tsx", "p-4", 0, 1)
	f.retry("hover", func(ctx context.Context) (bool, string) {
		text, err := f.c.Hover(ctx, f.uri("src/App.tsx"), at)
		if err != nil {
			return false, err.Error()
		}
		return strings.Contains(text, "padding"), "hover " + text
	})
}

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
	if got := DefaultSpecs["go"].FindRoot(filepath.Join(dir, "mod", "a.go"), dir); got != dir {
		t.Fatalf("root %q", got)
	}
}
