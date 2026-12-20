package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/arif-rachim/ged/internal/langs"
	"github.com/arif-rachim/ged/internal/langs/kit"
	"github.com/arif-rachim/ged/internal/run"
	"github.com/arif-rachim/ged/internal/ui"
)

// Running package.json scripts, programs and tests. Nothing starts without
// the user asking for it. The output goes to a panel, where Enter on a line
// that names a file opens it.

const maxRunLines = 10000

// task is something that can be run. What each language offers is in
// internal/langs.
type task = kit.Task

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
	return kit.Nearest(m.projectView(), dir, names...)
}

func (m *Model) fileDir() string {
	if d := m.doc(); !d.Untitled() {
		return filepath.Dir(d.Abs)
	}
	return m.root
}

// project is the open project as the language packages see it.
func (m *Model) projectView() kit.Project { return projectView{m} }

type projectView struct{ m *Model }

func (p projectView) Root() string { return p.m.root }

// docFile is an open document as the language packages see it.
type docFile struct{ d *Document }

func (f docFile) Path() string             { return f.d.Abs }
func (f docFile) LineCount() int           { return f.d.Buf.LineCount() }
func (f docFile) Line(i int) string        { return f.d.Buf.LineString(i) }
func (f docFile) Text() string             { return f.d.Buf.Text() }
func (f docFile) Ancestors(line int) []int { return f.d.ancestors(line) }

// tasks are what the project offers, the things at the cursor first.
func (m *Model) tasks() []task {
	var out []task
	seen := map[string]bool{}
	add := func(t task) {
		if key := t.Dir + "\x00" + strings.Join(t.Args, "\x00"); !seen[key] {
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
	for _, t := range langs.ProjectTasks(m.projectView(), m.fileDir()) {
		add(t)
	}
	return out
}

// taskAt is the test, main function or script that starts on a line.
func (m *Model) taskAt(d *Document, line int) (task, bool) {
	if d.Untitled() || line >= d.Buf.LineCount() {
		return task{}, false
	}
	return langs.TaskAt(m.projectView(), docFile{d}, line)
}

// fileTask runs all tests of a file.
func (m *Model) fileTask(d *Document) (task, bool) {
	if d.Untitled() {
		return task{}, false
	}
	return langs.FileTask(m.projectView(), docFile{d})
}

// runMark reports lines with a run button.
func (m *Model) runMark(d *Document, line int) bool {
	if d.Untitled() || line >= d.Buf.LineCount() {
		return false
	}
	if !langs.RunMarks(d.Abs) {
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
			if !strings.Contains(strings.ToLower(t.Name), strings.ToLower(q)) {
				continue
			}
			dir := relPath(m.root, t.Dir)
			if dir == "." {
				dir = ""
			}
			items = append(items, ui.Item{Badge: "▶", Label: t.Name, Detail: dir, Data: t})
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
	// Like PyCharm's Ctrl+Shift+F10: the file itself (a script, or all its
	// tests) when nothing at the cursor runs.
	if t, ok := m.fileTask(d); ok {
		m.startTask(t)
		return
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
		m.setStatus("Stopping " + r.last.Name + " first…")
		return
	}
	m.saveAll()
	r.id++
	id := r.id
	r.last = &t
	r.started = m.now()
	p := &panel{title: "Run: " + t.Name, focused: true, info: "running…"}
	p.list.SetItems([]ui.Item{{Label: "$ " + strings.Join(t.Args, " "), Detail: relPath(m.root, t.Dir)}})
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
	proc, err := run.Start(t.Dir, t.Args,
		func(l []string) { m.send(runLinesMsg{id, l}) },
		func(err error) { m.send(runExitMsg{id, err}) })
	if err != nil {
		p.info = "not started"
		if errors.Is(err, exec.ErrNotFound) {
			err = errors.New(t.Args[0] + " is not installed")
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
		if t, ok := fileInLine(s, r.last.Dir, m.root); ok {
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
		m.setError(r.last.Name + " failed")
	} else {
		m.setStatus(r.last.Name + ": " + r.panel.info)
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
		return []menuItem{{label: "Run " + shorten(t.Name, 30), run: func() { m.startTask(t) }}}
	}
	return nil
}
