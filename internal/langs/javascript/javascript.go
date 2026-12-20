// Package javascript is ged's JavaScript and TypeScript support (JS, JSX,
// TS, TSX): the TypeScript server, Prettier, ESLint, package.json scripts,
// Jest/Vitest and the live templates. New WebStorm-like features go here.
package javascript

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/langs/kit"
	"github.com/arif-rachim/ged/internal/lsp"
)

var family = []*lang.Language{lang.JavaScript, lang.JSX, lang.TypeScript, lang.TSX}

// Support is JavaScript/TypeScript's entry in internal/langs.
var Support = &kit.Support{
	Name:  "JavaScript / TypeScript",
	Langs: family,
	Servers: []*lsp.Spec{{
		Name:  "typescript",
		Title: "JavaScript / TypeScript",
		Short: "JS/JSX/TS/TSX",
		Commands: [][]string{
			{"tsgo", "--lsp", "--stdio"},
			{"typescript-language-server", "--stdio"},
			{"vtsls", "--stdio"},
		},
		RootMarkers:    rootMarkers,
		InitOptionsFor: tsserverOptions,
		Install:        "npm i -g @typescript/native-preview  (or: npm i -g typescript@6 typescript-language-server)",
		Packages:       lsp.Packages{Npm: []string{"@typescript/native-preview"}},
		VersionArgs:    []string{"--version"},
	}, refactorServer},
	Templates: []kit.TemplateSet{
		{Key: "jsx", Langs: []*lang.Language{lang.JSX, lang.TSX}, Items: map[string]string{
			"rfc": "export function ${1:Component}($2) {\n\treturn (\n\t\t$0\n\t);\n}",
			"us":  "const [${1:value}, ${2:setValue}] = useState($3);$0",
			"ue":  "useEffect(() => {\n\t$0\n}, [$1]);",
		}},
		{Key: "javascript", Langs: family, Items: map[string]string{
			"log":   "console.log($1);$0",
			"fn":    "function ${1:name}($2) {\n\t$0\n}",
			"af":    "($1) => {\n\t$0\n}",
			"if":    "if ($1) {\n\t$0\n}",
			"ife":   "if ($1) {\n\t$2\n} else {\n\t$0\n}",
			"fori":  "for (let ${1:i} = 0; i < ${2:n}; i++) {\n\t$0\n}",
			"forof": "for (const ${1:item} of ${2:items}) {\n\t$0\n}",
			"try":   "try {\n\t$1\n} catch (${2:err}) {\n\t$0\n}",
			"imp":   "import { $2 } from \"$1\";$0",
			"cl":    "class ${1:Name} {\n\tconstructor($2) {\n\t\t$0\n\t}\n}",
			"prom":  "new Promise((resolve, reject) => {\n\t$0\n})",
			"desc":  "describe(\"$1\", () => {\n\t$0\n});",
			"it":    "it(\"$1\", () => {\n\t$0\n});",
		}},
	},
	Formatter:    kit.Prettier,
	TaskAt:       taskAt,
	FileTask:     fileTask,
	ProjectTasks: projectTasks,
	RunMarks: func(path string) bool {
		return filepath.Base(path) == "package.json" || IsTest(path)
	},
}

// ESLint is the project's ESLint, set up to print the fixed file as JSON.
func ESLint(p kit.Project, file string, l *lang.Language) *kit.Tool {
	if !Support.Has(l) {
		return nil
	}
	if b, dir := kit.LocalBin(p, file, "node_modules", ".bin", "eslint"); b != "" {
		return &kit.Tool{Name: "ESLint", Args: []string{b, "--stdin", "--stdin-filename", file, "--fix-dry-run", "--format", "json"}, Dir: dir}
	}
	return nil
}

// PackageManager goes by the lock file, here or further up (workspaces).
func PackageManager(p kit.Project, dir string) string {
	for kit.Within(p.Root(), dir) {
		for _, x := range [][2]string{{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"}, {"package-lock.json", "npm"}} {
			if _, err := os.Stat(filepath.Join(dir, x[0])); err == nil {
				return x[1]
			}
		}
		dir = filepath.Dir(dir)
	}
	return "npm"
}

// InstallTask adds a package to the package.json nearest to dir; ok is
// false when there is none.
func InstallTask(p kit.Project, dir, name string, dev bool) (t kit.Task, ok bool) {
	dir = kit.Nearest(p, dir, "package.json")
	if dir == "" {
		return t, false
	}
	pm := PackageManager(p, dir)
	args := []string{pm, "add"}
	if pm == "npm" {
		args = []string{pm, "install"}
	}
	if dev {
		args = append(args, "-D")
	}
	return kit.Task{Name: "install " + name, Dir: dir, Args: append(args, name)}, true
}

type packageFile struct {
	Scripts map[string]string `json:"scripts"`
	Deps    map[string]any    `json:"dependencies"`
	DevDeps map[string]any    `json:"devDependencies"`
}

func readPackage(dir string) (p packageFile) {
	if data, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		_ = json.Unmarshal(data, &p)
	}
	return p
}

func scriptTask(p kit.Project, dir, name string) kit.Task {
	pm := PackageManager(p, dir)
	return kit.Task{Name: pm + " run " + name, Dir: dir, Args: []string{pm, "run", name}}
}

var (
	testRe   = regexp.MustCompile("^\\s*(?:it|test|describe)(?:\\.(?:only|concurrent|sequential))?\\(\\s*(?:'((?:[^'\\\\]|\\\\.)*)'|\"((?:[^\"\\\\]|\\\\.)*)\"|`([^`$]*)`)")
	scriptRe = regexp.MustCompile(`^\s*"([^"\\]+)"\s*:\s*"`)
)

// IsTest reports Jest/Vitest test files.
func IsTest(p string) bool {
	b := filepath.Base(p)
	return strings.Contains(b, ".test.") || strings.Contains(b, ".spec.") || strings.Contains(filepath.ToSlash(p), "/__tests__/")
}

// testRunner returns the test program of the package that file is in.
func testRunner(p kit.Project, file string) (dir string, args []string) {
	dir = kit.Nearest(p, filepath.Dir(file), "package.json")
	if dir == "" {
		return "", nil
	}
	pkg := readPackage(dir)
	has := func(n string) bool { return pkg.Deps[n] != nil || pkg.DevDeps[n] != nil }
	bin := func(n string) string {
		for up := dir; kit.Within(p.Root(), up); up = filepath.Dir(up) {
			if b := filepath.Join(up, "node_modules", ".bin", n); kit.Lookable(b) {
				return b
			}
		}
		return n
	}
	switch {
	case has("vitest"):
		return dir, []string{bin("vitest"), "run"}
	case has("jest"):
		return dir, []string{bin("jest")}
	}
	return "", nil
}

// taskAt is the package.json script or the test that starts on line.
func taskAt(p kit.Project, f kit.File, line int) (kit.Task, bool) {
	text := f.Line(line)
	dir, base := filepath.Dir(f.Path()), filepath.Base(f.Path())
	switch {
	case base == "package.json":
		if m := scriptRe.FindStringSubmatch(text); m != nil {
			for _, n := range scriptsOf(f) {
				if n == m[1] && inScripts(f, line) {
					return scriptTask(p, dir, n), true
				}
			}
		}
	case IsTest(f.Path()):
		if m := testRe.FindStringSubmatch(text); m != nil {
			if root, args := testRunner(p, f.Path()); root != "" {
				name := m[1] + m[2] + m[3]
				return kit.Task{Name: name, Dir: root, Args: append(args, rel(root, f.Path()), "-t", regexp.QuoteMeta(name))}, true
			}
		}
	}
	return kit.Task{}, false
}

func fileTask(p kit.Project, f kit.File) (kit.Task, bool) {
	if IsTest(f.Path()) {
		if root, args := testRunner(p, f.Path()); root != "" {
			return kit.Task{Name: filepath.Base(f.Path()), Dir: root, Args: append(args, rel(root, f.Path()))}, true
		}
	}
	return kit.Task{}, false
}

// projectTasks are the scripts of the nearest package.json and the root's.
func projectTasks(p kit.Project, here string) []kit.Task {
	var out []kit.Task
	for _, dir := range []string{kit.Nearest(p, here, "package.json"), p.Root()} {
		if dir == "" {
			continue
		}
		var names []string
		for n := range readPackage(dir).Scripts {
			if n != "" && n[0] != '-' {
				names = append(names, n)
			}
		}
		sort.Strings(names)
		for _, n := range names {
			out = append(out, scriptTask(p, dir, n))
		}
	}
	return out
}

// scriptsOf reads the names from the text in the editor.
func scriptsOf(f kit.File) []string {
	var pkg packageFile
	_ = json.Unmarshal([]byte(f.Text()), &pkg)
	var out []string
	for n := range pkg.Scripts {
		if n != "" && n[0] != '-' {
			out = append(out, n)
		}
	}
	return out
}

// inScripts reports whether a line of package.json is inside "scripts".
func inScripts(f kit.File, line int) bool {
	a := f.Ancestors(line)
	return len(a) == 2 && strings.HasPrefix(strings.TrimSpace(f.Line(a[1])), `"scripts"`)
}

// rel is like the editor's relative paths: unchanged when outside root.
func rel(root, path string) string {
	if r, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return path
}

// rootMarkers say where a JavaScript or TypeScript project starts.
var rootMarkers = []string{"tsconfig.json", "jsconfig.json", "package.json"}

// tsLangs are the LSP language IDs of the family.
var tsLangs = []string{"javascript", "javascriptreact", "typescript", "typescriptreact"}

// refactorServer is TypeScript's own tsserver (typescript-language-server
// with TypeScript 6), used next to tsgo only for the refactorings tsgo
// does not offer yet (Extract to function, Convert to template string,
// Move to a new file, ...). It starts only when a tsserver is found and
// the file's own server is not this one already.
var refactorServer = &lsp.Spec{
	Name:      "typescript-refactor",
	Title:     "TypeScript refactorings",
	Short:     "JS/TS refactorings",
	Commands:  [][]string{{"typescript-language-server", "--stdio"}},
	Secondary: true,
	Also:      tsLangs,
	RootFor: func(file, projectRoot string, _ []string) string {
		return (&lsp.Spec{RootMarkers: rootMarkers}).FindRoot(file, projectRoot)
	},
	OnlyActions:    []string{"refactor"},
	Install:        "npm i -g typescript-language-server typescript@6",
	Packages:       lsp.Packages{Npm: []string{"typescript-language-server", "typescript@6"}},
	VersionArgs:    []string{"--version"},
	InitOptionsFor: tsserverOptions,
	CanRun: func(root string, cmd []string) bool {
		return workspaceTSServer(root) != "" || TSServer(cmd) != ""
	},
}

// tsserverOptions tell typescript-language-server where tsserver is when
// the project has none (TypeScript 7 is a native program without it).
func tsserverOptions(root string, cmd []string) any {
	if len(cmd) == 0 || !strings.HasPrefix(filepath.Base(cmd[0]), "typescript-language-server") || workspaceTSServer(root) != "" {
		return nil
	}
	if p := TSServer(cmd); p != "" {
		return map[string]any{"tsserver": map[string]any{"path": p}}
	}
	return nil
}

// workspaceTSServer is the project's own tsserver.js, or "".
func workspaceTSServer(root string) string {
	if root == "" {
		return ""
	}
	p := filepath.Join(root, "node_modules", "typescript", "lib", "tsserver.js")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

// TSServer finds a tsserver.js installed with the program cmd[0]: next to
// it in the same node_modules (ged's own install, a global npm install, the
// full build's servers folder).
func TSServer(cmd []string) string {
	if len(cmd) == 0 {
		return ""
	}
	exe, err := filepath.EvalSymlinks(cmd[0])
	if err != nil {
		exe = cmd[0]
	}
	rel := filepath.Join("typescript", "lib", "tsserver.js")
	dir := filepath.Dir(exe)
	for range 6 {
		for _, c := range []string{
			filepath.Join(dir, rel),
			filepath.Join(dir, "node_modules", rel),
			filepath.Join(dir, "lib", "node_modules", rel),
			filepath.Join(dir, "servers", "node_modules", rel),
		} {
			if _, err := os.Stat(c); err == nil {
				return c
			}
		}
		if dir == filepath.Dir(dir) {
			break
		}
		dir = filepath.Dir(dir)
	}
	return ""
}
