package app

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/arif-rachim/ged/internal/run"
	"github.com/arif-rachim/ged/internal/ui"
)

// Running package.json scripts, programs and tests. Nothing starts without
// the user asking for it. The output goes to a panel, where Enter on a line
// that names a file opens it.

const maxRunLines = 10000

// task is something that can be run.
type task struct {
	name string
	dir  string
	args []string
}

type (
	runLinesMsg struct {
		id    int
		lines []string
	}
	runExitMsg struct {
		id  int
		err error
	}
)

type runState struct {
	id      int
	last    *task
	proc    *run.Process
	panel   *panel
	started time.Time
	next    *task // starts when the running one has ended
}

// nearest is the closest folder from dir up to the project that has one of
// the files.
func (m *Model) nearest(dir string, names ...string) string {
	for within(m.root, dir) {
		for _, n := range names {
			if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
				return dir
			}
		}
		dir = filepath.Dir(dir)
	}
	return ""
}

func (m *Model) fileDir() string {
	if d := m.doc(); !d.Untitled() {
		return filepath.Dir(d.Abs)
	}
	return m.root
}

// packageManager goes by the lock file, here or further up (workspaces).
func (m *Model) packageManager(dir string) string {
	for within(m.root, dir) {
		for _, x := range [][2]string{{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"}, {"package-lock.json", "npm"}} {
			if _, err := os.Stat(filepath.Join(dir, x[0])); err == nil {
				return x[1]
			}
		}
		dir = filepath.Dir(dir)
	}
	return "npm"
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

func (m *Model) scriptTask(dir, name string) task {
	pm := m.packageManager(dir)
	return task{pm + " run " + name, dir, []string{pm, "run", name}}
}

// tasks are what the project offers, the things at the cursor first.
func (m *Model) tasks() []task {
	var out []task
	seen := map[string]bool{}
	add := func(t task) {
		if key := t.dir + "\x00" + strings.Join(t.args, "\x00"); !seen[key] {
			seen[key] = true
			out = append(out, t)
		}
	}
	d := m.doc()
	if t, ok := m.taskAt(d, d.Buf.Cursor.Line); ok {
		add(t)
	}
	if t, ok := m.fileTask(d); ok {
		add(t)
	}
	here := m.fileDir()
	for _, dir := range []string{m.nearest(here, "package.json"), m.root} {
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
			add(m.scriptTask(dir, n))
		}
	}
	for _, dir := range []string{m.nearest(here, "go.mod"), m.root} {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); dir != "" && err == nil {
			add(task{"go test ./...", dir, []string{"go", "test", "./..."}})
			add(task{"go build ./...", dir, []string{"go", "build", "./..."}})
		}
	}
	if dir := m.nearest(here, "pyproject.toml", "pytest.ini", "setup.py", "setup.cfg", "requirements.txt"); dir != "" {
		add(task{"pytest", dir, []string{m.python(dir), "-m", "pytest"}})
	}
	return out
}

func (m *Model) python(dir string) string {
	for within(m.root, dir) {
		for _, p := range []string{".venv/bin/python", "venv/bin/python", ".venv/Scripts/python.exe", "venv/Scripts/python.exe"} {
			p = filepath.Join(dir, filepath.FromSlash(p))
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		dir = filepath.Dir(dir)
	}
	if _, err := exec.LookPath("python3"); err != nil {
		return "python"
	}
	return "python3"
}

var (
	goTestRe = regexp.MustCompile(`^func ((Test|Benchmark|Fuzz|Example)\w*)\(`)
	goMainRe = regexp.MustCompile(`^func main\(\)`)
	jsTestRe = regexp.MustCompile("^\\s*(?:it|test|describe)(?:\\.(?:only|concurrent|sequential))?\\(\\s*(?:'((?:[^'\\\\]|\\\\.)*)'|\"((?:[^\"\\\\]|\\\\.)*)\"|`([^`$]*)`)")
	pyTestRe = regexp.MustCompile(`^\s*(?:async\s+)?def (test\w*)\(`)
	pyClsRe  = regexp.MustCompile(`^\s*class (Test\w*)\b`)
	scriptRe = regexp.MustCompile(`^\s*"([^"\\]+)"\s*:\s*"`)
)

func isJSTest(p string) bool {
	b := filepath.Base(p)
	return strings.Contains(b, ".test.") || strings.Contains(b, ".spec.") || strings.Contains(filepath.ToSlash(p), "/__tests__/")
}

// jsRunner returns the test program of the package that file is in.
func (m *Model) jsRunner(file string) (dir string, args []string) {
	dir = m.nearest(filepath.Dir(file), "package.json")
	if dir == "" {
		return "", nil
	}
	p := readPackage(dir)
	has := func(n string) bool { return p.Deps[n] != nil || p.DevDeps[n] != nil }
	bin := func(n string) string {
		for up := dir; within(m.root, up); up = filepath.Dir(up) {
			if b := filepath.Join(up, "node_modules", ".bin", n); lookable(b) {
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

func lookable(p string) bool { _, err := exec.LookPath(p); return err == nil }

// taskAt is the test, main function or script that starts on a line.
func (m *Model) taskAt(d *Document, line int) (task, bool) {
	if d.Untitled() || line >= d.Buf.LineCount() {
		return task{}, false
	}
	text := d.Buf.LineString(line)
	dir, base := filepath.Dir(d.Abs), filepath.Base(d.Abs)
	switch {
	case base == "package.json":
		if f := scriptRe.FindStringSubmatch(text); f != nil {
			for _, n := range m.scriptsOf(d) {
				if n == f[1] && m.inScripts(d, line) {
					return m.scriptTask(dir, n), true
				}
			}
		}
	case strings.HasSuffix(base, "_test.go"):
		if f := goTestRe.FindStringSubmatch(text); f != nil && f[1] != "TestMain" {
			args := []string{"go", "test", "-v", "-run", "^" + f[1] + "$", "."}
			if f[2] == "Benchmark" {
				args = []string{"go", "test", "-run", "^$", "-bench", "^" + f[1] + "$", "."}
			}
			return task{f[1], dir, args}, true
		}
	case strings.HasSuffix(base, ".go"):
		if goMainRe.MatchString(text) && strings.Contains(d.Buf.Text(), "package main") {
			return task{"go run .", dir, []string{"go", "run", "."}}, true
		}
	case isJSTest(d.Abs):
		if f := jsTestRe.FindStringSubmatch(text); f != nil {
			if root, args := m.jsRunner(d.Abs); root != "" {
				name := f[1] + f[2] + f[3]
				return task{name, root, append(args, relPath(root, d.Abs), "-t", regexp.QuoteMeta(name))}, true
			}
		}
	case strings.HasSuffix(base, ".py"):
		f := pyTestRe.FindStringSubmatch(text)
		if f == nil {
			f = pyClsRe.FindStringSubmatch(text)
		}
		if f == nil || !(strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py")) {
			return task{}, false
		}
		root := m.pythonRoot(dir)
		id := filepath.ToSlash(relPath(root, d.Abs))
		for _, l := range d.ancestors(line) {
			if c := pyClsRe.FindStringSubmatch(d.Buf.LineString(l)); c != nil {
				id += "::" + c[1]
			}
		}
		return task{f[1], root, []string{m.python(dir), "-m", "pytest", id + "::" + f[1]}}, true
	}
	return task{}, false
}

func (m *Model) pythonRoot(dir string) string {
	if r := m.nearest(dir, "pyproject.toml", "pytest.ini", "setup.py", "setup.cfg", "requirements.txt"); r != "" {
		return r
	}
	return m.root
}

// fileTask runs all tests of a file.
func (m *Model) fileTask(d *Document) (task, bool) {
	if d.Untitled() {
		return task{}, false
	}
	dir, base := filepath.Dir(d.Abs), filepath.Base(d.Abs)
	switch {
	case strings.HasSuffix(base, "_test.go"):
		return task{"go test (this folder)", dir, []string{"go", "test", "."}}, true
	case isJSTest(d.Abs):
		if root, args := m.jsRunner(d.Abs); root != "" {
			return task{base, root, append(args, relPath(root, d.Abs))}, true
		}
	case strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py"):
		root := m.pythonRoot(dir)
		return task{base, root, []string{m.python(dir), "-m", "pytest", filepath.ToSlash(relPath(root, d.Abs))}}, true
	}
	return task{}, false
}

// scriptsOf reads the names from the text in the editor.
func (m *Model) scriptsOf(d *Document) []string {
	var p packageFile
	_ = json.Unmarshal([]byte(d.Buf.Text()), &p)
	var out []string
	for n := range p.Scripts {
		if n != "" && n[0] != '-' {
			out = append(out, n)
		}
	}
	return out
}

// inScripts reports whether a line of package.json is inside "scripts".
func (m *Model) inScripts(d *Document, line int) bool {
	a := d.ancestors(line)
	return len(a) == 2 && strings.HasPrefix(strings.TrimSpace(d.Buf.LineString(a[1])), `"scripts"`)
}

// runMark reports lines with a run button.
func (m *Model) runMark(d *Document, line int) bool {
	if d.Untitled() || line >= d.Buf.LineCount() {
		return false
	}
	base := filepath.Base(d.Abs)
	if base != "package.json" && !strings.HasSuffix(base, ".go") && !strings.HasSuffix(base, ".py") && !isJSTest(d.Abs) {
		return false
	}
	key := runMarkKey{d.Buf.Version(), d.Abs}
	if d.runMarks.key != key {
		d.runMarks = runMarks{key: key, lines: map[int]bool{}}
	}
	is, known := d.runMarks.lines[line]
	if !known {
		_, is = m.taskAt(d, line)
		d.runMarks.lines[line] = is
	}
	return is
}

type runMarkKey struct {
	version int
	abs     string
}

// runMarks remembers the answers for the lines drawn so far.
type runMarks struct {
	key   runMarkKey
	lines map[int]bool
}

// ---- commands ---------------------------------------------------------------------

func (m *Model) pickTask() {
	list := m.tasks()
	if len(list) == 0 {
		m.setStatus("Nothing to run: no package.json scripts, Go module or Python project found")
		return
	}
	p := &picker{title: "Run"}
	p.input.Prompt = "› "
	p.query = func(q string, _ int) {
		var items []ui.Item
		for _, t := range list {
			if !strings.Contains(strings.ToLower(t.name), strings.ToLower(q)) {
				continue
			}
			dir := relPath(m.root, t.dir)
			if dir == "." {
				dir = ""
			}
			items = append(items, ui.Item{Badge: "▶", Label: t.name, Detail: dir, Data: t})
		}
		p.list.SetItems(items)
	}
	p.accept = func(it *ui.Item, _ bool) {
		if t, ok := it.Data.(task); ok {
			m.startTask(t)
		}
	}
	m.openPicker(p)
}

// runAtCursor runs the test around the cursor, else offers the list.
func (m *Model) runAtCursor() {
	d := m.doc()
	for l := d.Buf.Cursor.Line; l >= 0; l-- {
		if t, ok := m.taskAt(d, l); ok {
			f, _ := d.foldFrom(l)
			if l == d.Buf.Cursor.Line || f.end+1 >= d.Buf.Cursor.Line {
				m.startTask(t)
				return
			}
		}
	}
	m.pickTask()
}

func (m *Model) rerun() {
	if m.run.last == nil {
		m.pickTask()
		return
	}
	m.startTask(*m.run.last)
}

func (m *Model) stopTask() {
	if m.run.proc == nil {
		m.setStatus("Nothing is running")
		return
	}
	m.run.next = nil
	m.run.proc.Stop()
	m.setStatus("Stopping…")
}

func (m *Model) startTask(t task) {
	r := &m.run
	if r.proc != nil { // a dev server: the new one may need its port
		r.next = &t
		r.proc.Stop()
		m.setStatus("Stopping " + r.last.name + " first…")
		return
	}
	m.saveAll()
	r.id++
	id := r.id
	r.last = &t
	r.started = m.now()
	p := &panel{title: "Run: " + t.name, focused: true, info: "running…"}
	p.list.SetItems([]ui.Item{{Label: "$ " + strings.Join(t.args, " "), Detail: relPath(m.root, t.dir)}})
	p.accept = func(it *ui.Item) {
		if f, ok := it.Data.(resultTarget); ok {
			m.jumpTo(f)
		}
	}
	p.onKey = func(key string) bool {
		if key == "ctrl+c" && r.proc != nil && r.id == id {
			m.stopTask()
			return true
		}
		return false
	}
	r.panel, m.panel = p, p
	m.focus = focusPanel
	m.tree.focused = false
	proc, err := run.Start(t.dir, t.args,
		func(l []string) { m.send(runLinesMsg{id, l}) },
		func(err error) { m.send(runExitMsg{id, err}) })
	if err != nil {
		p.info = "not started"
		if errors.Is(err, exec.ErrNotFound) {
			err = errors.New(t.args[0] + " is not installed")
		}
		m.setError(err.Error())
		return
	}
	r.proc = proc
	m.setStatus(m.keyHint("stop-task") + " stops it, " + m.keyHint("rerun") + " runs it again")
}

func (m *Model) showRun() {
	if m.run.panel == nil {
		m.pickTask()
		return
	}
	m.run.panel.focused = true
	m.panel = m.run.panel
	m.focus = focusPanel
}

func (m *Model) onRunLines(msg runLinesMsg) {
	r := &m.run
	if msg.id != r.id {
		return
	}
	l := &r.panel.list
	follow := l.Sel >= len(l.Items)-1
	for _, s := range msg.lines {
		it := ui.Item{Label: s}
		if t, ok := fileInLine(s, r.last.dir, m.root); ok {
			it.Data = t
		}
		l.Items = append(l.Items, it)
	}
	if cut := len(l.Items) - maxRunLines; cut > 0 {
		l.Items = append([]ui.Item(nil), l.Items[cut:]...)
		l.Sel, l.Top = max(0, l.Sel-cut), max(0, l.Top-cut)
	}
	if follow {
		l.Sel = len(l.Items) - 1
	}
}

func (m *Model) onRunExit(msg runExitMsg) {
	r := &m.run
	if msg.id != r.id || r.proc == nil {
		return
	}
	stopped := r.proc.Stopped()
	r.proc = nil
	took := m.now().Sub(r.started).Round(100 * time.Millisecond).String()
	var bad *exec.ExitError
	switch {
	case stopped:
		r.panel.info = "stopped after " + took
	case msg.err == nil:
		r.panel.info = "✓ done in " + took
	case errors.As(msg.err, &bad):
		r.panel.info = "✗ failed in " + took + " (exit code " + strconv.Itoa(bad.ExitCode()) + ")"
	default:
		r.panel.info = "✗ " + msg.err.Error()
	}
	if next := r.next; next != nil {
		r.next = nil
		m.startTask(*next)
		return
	}
	if !stopped && msg.err != nil {
		m.setError(r.last.name + " failed")
	} else {
		m.setStatus(r.last.name + ": " + r.panel.info)
	}
}

var (
	fileLineRe = regexp.MustCompile(`((?:[A-Za-z]:)?[\w@./\\+\-\[\]()]*[\w\])]\.[A-Za-z]\w{0,5})(?::(\d+)(?::(\d+))?|\((\d+),(\d+)\))`)
	pyFileRe   = regexp.MustCompile(`File "([^"]+)", line (\d+)`)
)

// fileInLine finds "file:12:3", "file(12,3)" or Python's form in a line of
// output. Only files that exist count.
func fileInLine(s, dir, root string) (resultTarget, bool) {
	try := func(name, line, col string) (resultTarget, bool) {
		l, _ := strconv.Atoi(line)
		c, _ := strconv.Atoi(col)
		for _, base := range []string{dir, root} {
			p := name
			if !filepath.IsAbs(p) {
				p = filepath.Join(base, p)
			}
			if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
				return resultTarget{abs: p, line: max(0, l-1), col: max(0, c-1)}, true
			}
		}
		return resultTarget{}, false
	}
	if f := pyFileRe.FindStringSubmatch(s); f != nil {
		return try(f[1], f[2], "")
	}
	for _, f := range fileLineRe.FindAllStringSubmatch(s, 4) {
		name := strings.TrimLeft(f[1], "(")
		if t, ok := try(name, f[2]+f[4], f[3]+f[5]); ok {
			return t, true
		}
	}
	return resultTarget{}, false
}

// runItems offer what starts on a line in its context menu.
func (m *Model) runItems(d *Document, line int) []menuItem {
	if t, ok := m.taskAt(d, line); ok {
		return []menuItem{{label: "Run " + shorten(t.name, 30), run: func() { m.startTask(t) }}}
	}
	return nil
}
