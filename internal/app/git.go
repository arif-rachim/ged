package app

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/diff"
	"github.com/arif-rachim/ged/internal/git"
	"github.com/arif-rachim/ged/internal/ui"
	"github.com/arif-rachim/ged/internal/view"
)

// Git: coloured files in the tree, changed lines beside the text, commit,
// blame and history.

const (
	gitMarkDelay = 150 * time.Millisecond
	gitPoll      = 3 * time.Second
	blameWidth   = 24
	logEntries   = 500
	patchLines   = 20000
)

// change is a group of lines that differ from the last commit.
type change struct {
	line int      // first line in the buffer, 0-based
	n    int      // lines in the buffer; 0: lines were deleted before line
	old  []string // what was there
}

type gitMarks struct {
	key     gitMarksKey
	changes []change
}

type gitMarksKey struct {
	doc     *Document
	abs     string
	version int
	gen     int
}

type gitState struct {
	repo           *git.Repo
	status         git.Status
	running, again bool
	stamp          string // times of the files that change with a commit
	polled         time.Time
	gen            int               // counts commits and checkouts
	base           map[string]string // files as in the last commit
	none           map[string]bool   // files that are not in it
	marks          map[*Document]gitMarks
	want           gitMarksKey
	seq            int
	draft          string // commit message typed so far
	skip           map[string]bool
	committing     bool
}

type blameState struct {
	lines   []git.BlameLine
	key     gitMarksKey
	seq     int
	waiting bool
}

type (
	gitOpenedMsg struct{ repo *git.Repo }
	gitStatusMsg struct {
		status git.Status
		stamp  string
		err    error
	}
	gitMarksTick struct{ seq int }
	gitMarksMsg  struct {
		key     gitMarksKey
		base    string
		ok      bool
		changes []change
	}
	gitDialogMsg struct {
		status git.Status
		err    error
	}
	gitCommitMsg struct {
		short string
		n     int
		err   error
	}
	gitLogMsg struct {
		title string
		list  []git.Entry
		file  bool
		err   error
	}
	gitPatchMsg struct {
		title, text string
		err         error
	}
	gitBlameTick struct {
		doc *Document
		seq int
	}
	gitBlameMsg struct {
		key   gitMarksKey
		lines []git.BlameLine
		err   error
	}
)

func (m *Model) initGit() {
	m.git = &gitState{base: map[string]string{}, none: map[string]bool{}, marks: map[*Document]gitMarks{}, skip: map[string]bool{}}
}

// openRepo looks for the repository of the project.
func (m *Model) openRepo() tea.Msg { return gitOpenedMsg{git.Open(m.root)} }

func gitStamp(r *git.Repo) string {
	var sb strings.Builder
	for _, f := range []string{"HEAD", "index", "logs/HEAD"} {
		if fi, err := os.Stat(filepath.Join(r.Dir, f)); err == nil {
			sb.WriteString(strconv.FormatInt(fi.ModTime().UnixNano(), 36) + "/")
		}
	}
	return sb.String()
}

// refreshGit reads the status again; calls during a run cause one more.
func (m *Model) refreshGit() {
	g := m.git
	if g.repo == nil {
		return
	}
	if g.running {
		g.again = true
		return
	}
	g.running, g.again = true, false
	repo := g.repo
	m.cmd(func() tea.Msg {
		stamp := gitStamp(repo)
		s, err := repo.Status()
		return gitStatusMsg{s, stamp, err}
	})
}

// tickGit notices commits and checkouts made outside of ged.
func (m *Model) tickGit(now time.Time) {
	g := m.git
	if g.repo == nil || now.Sub(g.polled) < gitPoll {
		return
	}
	g.polled = now
	if gitStamp(g.repo) != g.stamp {
		m.refreshGit()
	}
}

func (m *Model) handleGitMsg(msg tea.Msg) bool {
	g := m.git
	switch msg := msg.(type) {
	case gitOpenedMsg:
		g.repo = msg.repo
		m.refreshGit()
	case gitStatusMsg:
		g.running = false
		g.stamp = msg.stamp
		if msg.err == nil {
			m.setGitStatus(msg.status)
		}
		if g.again {
			m.refreshGit()
		}
	case gitMarksTick:
		if msg.seq == g.seq {
			m.computeMarks()
		}
	case gitMarksMsg:
		if msg.key.gen != g.gen {
			break
		}
		if msg.ok {
			g.base[msg.key.abs] = msg.base
		} else {
			g.none[msg.key.abs] = true
		}
		if msg.key == g.want {
			g.marks[msg.key.doc] = gitMarks{msg.key, msg.changes}
		}
	case gitDialogMsg:
		m.onCommitDialog(msg)
	case gitCommitMsg:
		m.onCommitted(msg)
	case gitLogMsg:
		m.onGitLog(msg)
	case gitPatchMsg:
		m.onPatch(msg)
	case gitBlameTick:
		if b := msg.doc.blame; b != nil && b.seq == msg.seq {
			m.requestBlame(msg.doc)
		}
	case gitBlameMsg:
		m.onBlame(msg)
	default:
		return false
	}
	return true
}

func (m *Model) setGitStatus(s git.Status) {
	g := m.git
	if s.Head != g.status.Head {
		g.gen++
		clear(g.base)
		clear(g.none)
	}
	g.status = s
}

// noRepo reports that there is nothing to do, with a reason.
func (m *Model) noRepo() bool {
	if m.git.repo == nil {
		m.setStatus("The project is not in a Git repository (or git is not installed)")
		return true
	}
	return false
}

// ---- changed lines -----------------------------------------------------------

// updateGit runs after every message and is cheap when nothing changed.
func (m *Model) updateGit() {
	g, d := m.git, m.doc()
	if g.repo == nil || d.Untitled() {
		return
	}
	key := gitMarksKey{d, d.Abs, d.Buf.Version(), g.gen}
	if key != g.want {
		fresh := key.doc != g.want.doc || key.gen != g.want.gen
		g.want = key
		g.seq++
		if fresh {
			m.computeMarks()
		} else {
			seq := g.seq
			m.cmd(tea.Tick(gitMarkDelay, func(time.Time) tea.Msg { return gitMarksTick{seq} }))
		}
	}
	if b := d.blame; b != nil && b.key != key {
		b.key = key
		b.seq++
		seq := b.seq
		m.cmd(tea.Tick(2*gitMarkDelay, func(time.Time) tea.Msg { return gitBlameTick{d, seq} }))
	}
}

func (m *Model) computeMarks() {
	g := m.git
	key := g.want
	if g.none[key.abs] {
		delete(g.marks, key.doc)
		return
	}
	base, known := g.base[key.abs]
	text, repo := key.doc.Buf.Text(), g.repo
	m.cmd(func() tea.Msg {
		ok := known
		if !known {
			base, ok = repo.Show("HEAD", key.abs)
		}
		msg := gitMarksMsg{key: key, base: base, ok: ok}
		if ok {
			msg.changes = changesBetween(base, text)
		}
		return msg
	})
}

// changesBetween groups the differences of text from base.
func changesBetween(base, text string) []change {
	var out []change
	var c *change
	next := 0 // line in text
	for _, l := range diff.Lines(base, text) {
		if l.Op == diff.Equal {
			c = nil
			next = l.B
			continue
		}
		if c == nil {
			out = append(out, change{line: next})
			c = &out[len(out)-1]
		}
		if l.Op == diff.Insert {
			c.n++
			next = l.B
		} else {
			c.old = append(c.old, l.Text)
		}
	}
	return out
}

// changeMarks is the bar between the line numbers and the text.
func (m *Model) changeMarks(d *Document) map[int]view.GutterMark {
	cs := m.git.marks[d].changes
	if len(cs) == 0 {
		return nil
	}
	out := map[int]view.GutterMark{}
	for _, c := range cs {
		switch {
		case c.n == 0 && c.line == 0:
			out[0] = view.GutterMark{Char: '▔', Style: m.theme.GitDeleted}
		case c.n == 0:
			if _, ok := out[c.line-1]; !ok {
				out[c.line-1] = view.GutterMark{Char: '▁', Style: m.theme.GitDeleted}
			}
		default:
			st := m.theme.GitModified
			if len(c.old) == 0 {
				st = m.theme.GitAdded
			}
			for i := range c.n {
				out[c.line+i] = view.GutterMark{Char: '▎', Style: st}
			}
		}
	}
	return out
}

// currentChanges are up to date even right after typing.
func (m *Model) currentChanges(d *Document) []change {
	if base, ok := m.git.base[d.Abs]; ok {
		return changesBetween(base, d.Buf.Text())
	}
	return nil
}

func (c change) contains(line int) bool {
	if c.n == 0 {
		return line == c.line-1 || line == c.line
	}
	return line >= c.line && line < c.line+c.n
}

func (m *Model) changeAt(d *Document, line int) (change, bool) {
	cs := m.currentChanges(d)
	for _, c := range cs { // the line itself before a deletion next to it
		if c.n > 0 && c.contains(line) {
			return c, true
		}
	}
	for _, c := range cs {
		if c.contains(line) {
			return c, true
		}
	}
	return change{}, false
}

func (m *Model) gotoChange(dir int) {
	if m.noRepo() {
		return
	}
	d := m.doc()
	cs := m.currentChanges(d)
	cur := d.Buf.Cursor.Line
	for i := range cs {
		c := cs[i]
		if dir < 0 {
			c = cs[len(cs)-1-i]
		}
		line := min(c.line, d.Buf.LineCount()-1)
		if (dir > 0 && line > cur) || (dir < 0 && c.line+max(0, c.n-1) < cur && line < cur) {
			m.recordJump()
			d.Buf.SetCursor(buffer.Pos{Line: line}, false)
			d.WantCol = -1
			m.centerCursor(d)
			return
		}
	}
	if len(cs) == 0 {
		m.setStatus("No changes since the last commit")
	} else if dir > 0 {
		m.setStatus("No more changes below")
	} else {
		m.setStatus("No more changes above")
	}
}

// revertChange puts back what the last commit has for the lines at the
// cursor. It is an edit, so it can be undone.
func (m *Model) revertChange() {
	d := m.doc()
	if m.noRepo() || m.readOnlyGuard(d) {
		return
	}
	b := d.Buf
	c, ok := m.changeAt(d, b.Cursor.Line)
	if !ok {
		m.setStatus("No change at the cursor")
		return
	}
	text := strings.Join(c.old, "\n")
	r := buffer.Range{Start: buffer.Pos{Line: c.line}, End: buffer.Pos{Line: c.line + c.n}}
	if c.line+c.n < b.LineCount() {
		if len(c.old) > 0 {
			text += "\n"
		}
	} else {
		// Up to the end of a file without a last line break.
		r.End = b.End()
		if c.line > 0 && (len(c.old) == 0 || c.line >= b.LineCount()) {
			r.Start = buffer.Pos{Line: c.line - 1, Col: b.LineLen(c.line - 1)}
			if len(c.old) > 0 {
				text = "\n" + text
			}
		}
	}
	b.Checkpoint()
	b.BeginGroup("")
	b.Replace(r, text)
	b.Checkpoint()
	b.SetCursor(b.Clamp(buffer.Pos{Line: c.line}), false)
	d.WantCol = -1
	m.setStatus("Change reverted. " + m.keyHint("undo") + " undoes it")
}

// showChange lists what the change at the cursor replaced.
func (m *Model) showChange() {
	if m.noRepo() {
		return
	}
	d := m.doc()
	if c, ok := m.changeAt(d, d.Buf.Cursor.Line); ok {
		var items []ui.Item
		for _, l := range c.old {
			items = append(items, ui.Item{Badge: "-", Label: l})
		}
		for i := range c.n {
			items = append(items, ui.Item{Badge: "+", Label: d.Buf.LineString(c.line + i), Data: resultTarget{abs: d.Abs, line: c.line + i}})
		}
		m.showResults("Change in "+d.Name(), "at line "+itoa(c.line+1), items)
		return
	}
	m.setStatus("No change at the cursor")
}

func (m *Model) gitDiffFile() {
	if m.noRepo() {
		return
	}
	d := m.doc()
	if d.Untitled() {
		m.setStatus("The file has not been saved yet")
		return
	}
	base, ok := m.git.repo.Show("HEAD", d.Abs)
	if !ok {
		m.setStatus(d.Name() + " is not in the last commit")
		return
	}
	if base == d.Buf.Text() {
		m.setStatus("No changes since the last commit")
		return
	}
	m.showDiffOf("Changes in "+d.Name()+" since the last commit", base, d.Buf.Text(), d.Abs)
}

// ---- commit --------------------------------------------------------------------

func (m *Model) commitDialog() {
	if m.noRepo() {
		return
	}
	if m.git.committing {
		m.setStatus("Still committing…")
		return
	}
	m.saveAll()
	repo := m.git.repo
	m.cmd(func() tea.Msg {
		s, err := repo.Status()
		return gitDialogMsg{s, err}
	})
}

// onCommitDialog shows the changed files with a box to tick. The input is
// the message.
func (m *Model) onCommitDialog(msg gitDialogMsg) {
	if msg.err != nil {
		m.setError("git: " + msg.err.Error())
		return
	}
	g := m.git
	m.setGitStatus(msg.status)
	if len(msg.status.Files) == 0 {
		m.setStatus("Nothing to commit")
		return
	}
	if m.prompt != nil || m.picker != nil {
		return // something else was opened meanwhile
	}
	var files []string
	for f, k := range msg.status.Files {
		files = append(files, f)
		if _, seen := g.skip[f]; !seen && k == git.Untracked {
			g.skip[f] = true // new files are a choice
		}
	}
	sort.Strings(files)
	top := g.repo.Top
	var items []ui.Item
	for _, f := range files {
		items = append(items, ui.Item{Label: relPath(top, f), Detail: msg.status.Files[f].String(), Data: f})
	}
	title := "Commit to " + msg.status.Branch
	if msg.status.Branch == "" {
		title = "Commit (no branch checked out)"
	}
	p := &picker{title: title}
	p.input.Prompt = "Message: "
	p.input.Set(g.draft)
	tick := func() {
		n := 0
		for i := range items {
			p.list.Items[i].Badge = "[x]"
			if g.skip[files[i]] {
				p.list.Items[i].Badge = "[ ]"
			} else {
				n++
			}
		}
		p.status = plural(n, "file") + " chosen"
	}
	p.list.SetItems(items)
	tick()
	p.query = func(q string, _ int) { g.draft = q }
	p.onClick = func(it *ui.Item) {
		f, _ := it.Data.(string)
		g.skip[f] = !g.skip[f]
		tick()
	}
	p.footer = func() string { return "Tab: choose file   Alt+A: all   Alt+D: see changes   Enter: commit" }
	p.onKey = func(key string) bool {
		switch key {
		case "tab":
			if it := p.list.Selected(); it != nil {
				p.onClick(it)
				p.list.Move(1)
			}
		case "alt+a":
			all := true
			for _, f := range files {
				all = all && !g.skip[f]
			}
			for _, f := range files {
				g.skip[f] = all
			}
			tick()
		case "alt+d":
			if it := p.list.Selected(); it != nil {
				m.closePicker()
				f, _ := it.Data.(string)
				base, _ := g.repo.Show("HEAD", f)
				now, _ := os.ReadFile(f)
				m.showDiffOf("Changes in "+it.Label, base, strings.ReplaceAll(string(now), "\r\n", "\n"), f)
				m.setStatus(m.keyHint("git-commit") + " goes back to the commit; the message is kept")
			}
		case "enter", "ctrl+enter":
			var chosen []string
			for _, f := range files {
				if !g.skip[f] {
					chosen = append(chosen, f)
				}
			}
			switch {
			case strings.TrimSpace(g.draft) == "":
				p.status = "Type a message first"
			case len(chosen) == 0:
				p.status = "Choose a file first"
			default:
				m.closePicker()
				m.gitCommit(chosen, g.draft)
			}
		default:
			return false
		}
		return true
	}
	m.openPicker(p)
}

func (m *Model) gitCommit(files []string, message string) {
	g := m.git
	g.committing = true
	m.setStatus("Committing…")
	repo := g.repo
	m.cmd(func() tea.Msg {
		short, err := repo.Commit(files, message)
		return gitCommitMsg{short, len(files), err}
	})
}

func (m *Model) onCommitted(msg gitCommitMsg) {
	g := m.git
	g.committing = false
	if msg.err != nil {
		lines := strings.Split(msg.err.Error(), "\n")
		m.setError("Not committed: " + lines[0])
		if len(lines) > 1 { // the output of a hook
			var items []ui.Item
			for _, l := range lines {
				items = append(items, ui.Item{Label: l})
			}
			m.showResults("Not committed", "", items)
		}
		m.refreshGit()
		return
	}
	g.draft = ""
	clear(g.skip)
	m.setStatus("Committed " + plural(msg.n, "file") + " as " + msg.short)
	m.refreshGit()
}

// ---- history ---------------------------------------------------------------------

func (m *Model) gitLog(file bool) {
	if m.noRepo() {
		return
	}
	d := m.doc()
	abs, title := "", "Commits"
	if file {
		if d.Untitled() {
			m.setStatus("The file has not been saved yet")
			return
		}
		abs, title = d.Abs, "Commits of "+d.Name()
	}
	repo := m.git.repo
	m.cmd(func() tea.Msg {
		list, err := repo.Log(abs, logEntries)
		return gitLogMsg{title, list, file, err}
	})
}

func (m *Model) onGitLog(msg gitLogMsg) {
	if msg.err != nil {
		m.setError("git: " + firstLine(msg.err.Error()))
		return
	}
	if len(msg.list) == 0 {
		m.setStatus("No commits yet")
		return
	}
	p := &picker{title: msg.title}
	p.input.Prompt = "› "
	p.query = func(q string, _ int) {
		var items []ui.Item
		q = strings.ToLower(q)
		for _, e := range msg.list {
			if !strings.Contains(strings.ToLower(e.Subject+" "+e.Author+" "+e.Hash), q) {
				continue
			}
			items = append(items, ui.Item{Label: e.Subject, Detail: e.Author + ", " + ago(m.now().Sub(e.Time)), Right: e.Short, Data: e})
		}
		p.list.SetItems(items)
	}
	p.accept = func(it *ui.Item, _ bool) {
		if e, ok := it.Data.(git.Entry); ok {
			m.showCommit(e.Hash, e.Path)
		}
	}
	m.openPicker(p)
}

func (m *Model) showCommit(hash, path string) {
	repo := m.git.repo
	m.cmd(func() tea.Msg {
		text, err := repo.Patch(hash, path)
		return gitPatchMsg{"Commit " + hash[:min(8, len(hash))], text, err}
	})
}

func (m *Model) onPatch(msg gitPatchMsg) {
	if msg.err != nil {
		m.setError("git: " + firstLine(msg.err.Error()))
		return
	}
	m.showResults(msg.title, "", m.patchItems(msg.text))
}

// patchItems turns the output of git show into rows; Enter on one opens the
// file near that line.
func (m *Model) patchItems(text string) []ui.Item {
	var items []ui.Item
	abs, line := "", 0
	left, right := 0, 0 // lines of the hunk still to come
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for i, l := range lines {
		if i >= patchLines {
			items = append(items, ui.Item{Header: true, Label: "… " + plural(len(lines)-i, "more line")})
			break
		}
		l = strings.TrimSuffix(l, "\r")
		it := ui.Item{Badge: " ", Label: l}
		switch {
		case left > 0 || right > 0:
			if abs != "" {
				it.Data = resultTarget{abs: abs, line: max(0, line)}
			}
			it.Label = strings.TrimPrefix(l, l[:min(1, len(l))])
			switch {
			case strings.HasPrefix(l, "+"):
				it.Badge = "+"
				right--
				line++
			case strings.HasPrefix(l, "-"):
				it.Badge = "-"
				left--
			case strings.HasPrefix(l, "\\"):
				continue // no newline at end of file
			default:
				left--
				right--
				line++
			}
		case strings.HasPrefix(l, "diff --git "):
			name := l[strings.LastIndex(l, " b/")+3:]
			abs = m.git.repo.Abs(name)
			it = ui.Item{Header: true, Label: name}
		case strings.HasPrefix(l, "@@ "):
			var at int
			left, right, at = hunkHeader(l)
			line = at - 1
			it = ui.Item{Header: true, Label: "line " + itoa(at), Indent: 1}
		case abs != "" && !strings.HasPrefix(l, "new file") && !strings.HasPrefix(l, "deleted file") && !strings.HasPrefix(l, "rename ") && !strings.HasPrefix(l, "Binary"):
			continue // index, ---, +++
		}
		items = append(items, it)
	}
	return items
}

// hunkHeader reads "@@ -1,2 +3,4 @@": 2, 4 and 3.
func hunkHeader(l string) (left, right, at int) {
	f := strings.Fields(l)
	if len(f) < 3 {
		return 0, 0, 1
	}
	read := func(s string) (start, n int) {
		a, b, ok := strings.Cut(s[1:], ",")
		start, _ = strconv.Atoi(a)
		n = 1
		if ok {
			n, _ = strconv.Atoi(b)
		}
		return
	}
	_, left = read(f[1])
	at, right = read(f[2])
	return
}

// ---- blame ------------------------------------------------------------------------

func (m *Model) toggleBlame() {
	if m.noRepo() {
		return
	}
	d := m.doc()
	if d.blame != nil {
		d.blame = nil
		return
	}
	if d.Untitled() || m.git.status.Files[d.Abs] == git.Untracked {
		m.setStatus(d.Name() + " is not in Git yet")
		return
	}
	d.blame = &blameState{waiting: true, key: gitMarksKey{d, d.Abs, d.Buf.Version(), m.git.gen}}
	m.requestBlame(d)
}

func (m *Model) requestBlame(d *Document) {
	key, repo, text := d.blame.key, m.git.repo, d.Buf.DiskText()
	m.cmd(func() tea.Msg {
		lines, err := repo.Blame(key.abs, text)
		return gitBlameMsg{key, lines, err}
	})
}

func (m *Model) onBlame(msg gitBlameMsg) {
	d := msg.key.doc
	if d.blame == nil || d.blame.key != msg.key {
		return
	}
	if msg.err != nil {
		d.blame = nil
		m.setError("git blame: " + firstLine(msg.err.Error()))
		return
	}
	if d.blame.waiting {
		m.setStatus("Click an author to see the commit. " + m.keyHint("git-blame") + " hides them")
	}
	d.blame.lines, d.blame.waiting = msg.lines, false
}

// sideWidth is the width of the column left of the line numbers.
func (m *Model) sideWidth(d *Document) int {
	if d.blame == nil || d.blame.waiting || m.mainWidth() < 3*blameWidth {
		return 0
	}
	return blameWidth
}

func (m *Model) gutterWidth(d *Document) int {
	return m.sideWidth(d) + view.GutterWidth(d.Buf.LineCount())
}

// sideText is the author and age of a line; repeated ones are left out.
func (m *Model) sideText(d *Document, line int) string {
	if m.sideWidth(d) == 0 || line >= len(d.blame.lines) {
		return ""
	}
	b := d.blame.lines[line]
	if line > d.View.Top && line > 0 && d.blame.lines[line-1].Hash == b.Hash {
		return ""
	}
	if b.Hash == "" {
		return " Not committed"
	}
	return " " + view.Fit(b.Author, blameWidth-13) + " " + b.Time.Format("02 Jan 2006")
}

// sideClick opens the commit of the line.
func (m *Model) sideClick(d *Document, line int) {
	if line < len(d.blame.lines) && d.blame.lines[line].Hash != "" {
		m.showCommit(d.blame.lines[line].Hash, "")
	}
}

// ---- tree and menus ------------------------------------------------------------------

// gitStyle colours a file of the tree.
func (m *Model) gitStyle(abs string) (fg int, ok bool) {
	k, ok := m.git.status.Files[abs]
	if !ok {
		return 0, false
	}
	switch k {
	case git.Added:
		return m.theme.GitAdded.FG, true
	case git.Untracked, git.Conflict:
		return m.theme.GitNew.FG, true
	}
	return m.theme.GitModified.FG, true
}

// gitItems are the entries of context menus for the active file.
func (m *Model) gitItems(d *Document, line int) []menuItem {
	if m.git.repo == nil || d.Untitled() || m.git.status.Files[d.Abs] == git.Untracked {
		return nil
	}
	var out []menuItem
	if line >= 0 {
		if _, ok := m.changeAt(d, line); ok {
			out = append(out, m.cmdItem("show-change", ""), m.cmdItem("revert-change", ""))
		}
	}
	return append(out, m.cmdItem("git-diff", ""), m.cmdItem("git-file-log", ""), m.cmdItem("git-blame", ""))
}
