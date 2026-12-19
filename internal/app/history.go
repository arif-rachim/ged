package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/diff"
	"github.com/arif-rachim/ged/internal/fileio"
	"github.com/arif-rachim/ged/internal/ui"
)

// Local history: a copy of each file per save, so an older version can be
// brought back without Git. One folder per file; the name of a copy is the
// time in milliseconds.

const (
	historyMax   = 100
	historyAge   = 30 * 24 * time.Hour
	historySize  = 2 << 20
	historyMerge = time.Minute // saves closer together keep only the last
)

func pathHash(p string) string {
	h := sha256.Sum256([]byte(p))
	return hex.EncodeToString(h[:12])
}

func (m *Model) historyDir(abs string) string {
	return filepath.Join(m.stateDir(), "history", pathHash(abs))
}

type fileVersion struct {
	at   time.Time
	path string
}

// versions lists the copies of a file, newest first.
func (m *Model) versions(abs string) []fileVersion {
	dir := m.historyDir(abs)
	es, _ := os.ReadDir(dir)
	var out []fileVersion
	for _, e := range es {
		if ms, err := strconv.ParseInt(e.Name(), 10, 64); err == nil {
			out = append(out, fileVersion{time.UnixMilli(ms), filepath.Join(dir, e.Name())})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].at.After(out[j].at) })
	return out
}

// keepVersion is called before a save with what is on disk and what will be.
func (m *Model) keepVersion(abs string, data []byte) {
	if len(data) > historySize {
		return
	}
	dir := m.historyDir(abs)
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	write := func(at time.Time, data []byte) {
		_ = os.WriteFile(filepath.Join(dir, strconv.FormatInt(at.UnixMilli(), 10)), data, 0o600)
	}
	now := m.now()
	vs := m.versions(abs)
	last := ""
	if len(vs) > 0 {
		b, _ := os.ReadFile(vs[0].path)
		last = string(b)
	}
	// What was on disk may come from elsewhere (the first save, Git, another
	// program).
	if old, err := os.ReadFile(abs); err == nil && len(old) <= historySize && (len(vs) == 0 || string(old) != last) && string(old) != string(data) {
		at := now.Add(-time.Millisecond)
		if fi, err := os.Stat(abs); err == nil && fi.ModTime().Before(at) && (len(vs) == 0 || fi.ModTime().After(vs[0].at)) {
			at = fi.ModTime()
		}
		write(at, old)
		vs, last = m.versions(abs), string(old)
	}
	if string(data) == last {
		return
	}
	if len(vs) > 1 && now.Sub(vs[0].at) < historyMerge && vs[0].at.Sub(vs[1].at) < historyMerge {
		_ = os.Remove(vs[0].path)
	}
	write(now, data)
	for i, v := range m.versions(abs) {
		if i >= historyMax || now.Sub(v.at) > historyAge {
			_ = os.Remove(v.path)
		}
	}
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d.Minutes()), "minute") + " ago"
	case d < 24*time.Hour:
		return plural(int(d.Hours()), "hour") + " ago"
	}
	return plural(int(d.Hours()/24), "day") + " ago"
}

// showHistory lists older versions of the active file. Enter shows what
// changed since; Alt+Enter in that view brings the version back.
func (m *Model) showHistory() {
	d := m.doc()
	if d.Untitled() {
		m.setStatus("The file has not been saved yet")
		return
	}
	now := d.Buf.Text()
	type entry struct {
		v    fileVersion
		text string
	}
	var items []ui.Item
	for _, v := range m.versions(d.Abs) {
		data, err := os.ReadFile(v.path)
		if err != nil {
			continue
		}
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		if text == now {
			continue
		}
		items = append(items, ui.Item{Label: ago(m.now().Sub(v.at)), Detail: v.at.Format("2 Jan 15:04:05"), Right: changeCount(text, now), Data: entry{v, text}})
	}
	if len(items) == 0 {
		m.setStatus("No older versions of " + d.Name())
		return
	}
	p := &picker{title: "Local history of " + d.Name()}
	p.input.Prompt = "› "
	p.query = func(q string, _ int) {
		var out []ui.Item
		for _, it := range items {
			if q = strings.ToLower(q); strings.Contains(strings.ToLower(it.Label+" "+it.Detail), q) {
				out = append(out, it)
			}
		}
		p.list.SetItems(out)
	}
	p.accept = func(it *ui.Item, _ bool) {
		e, ok := it.Data.(entry)
		if !ok {
			return
		}
		when := e.v.at.Format("2 Jan 15:04:05")
		m.showDiff("Changes to "+d.Name()+" since "+when, e.text, now)
		m.panel.info = "Alt+Enter: bring back this version"
		m.panel.applyLabel = "Bring back this version"
		m.panel.onKey = func(key string) bool {
			if key != "alt+enter" && key != "ctrl+enter" {
				return false
			}
			m.panel.apply()
			return true
		}
		m.panel.apply = func() {
			if m.readOnlyGuard(d) {
				return
			}
			setText(d.Buf, e.text)
			m.panel = nil
			m.focus = focusEditor
			m.setStatus("Back to the version of " + when + ". " + m.keyHint("undo") + " undoes it")
		}
	}
	m.openPicker(p)
}

// changeCount is "+3 -1" for going from a to b.
func changeCount(a, b string) string {
	if strings.Count(a, "\n")+strings.Count(b, "\n") > 6000 {
		return ""
	}
	plus, minus := 0, 0
	for _, l := range diff.Lines(a, b) {
		switch l.Op {
		case diff.Insert:
			plus++
		case diff.Delete:
			minus++
		}
	}
	return "+" + itoa(plus) + " -" + itoa(minus)
}

// ---- state per project: bookmarks, recent files and open tabs ---------------------------

type bookmark struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

type savedState struct {
	Root      string     `json:"root"`
	Recent    []string   `json:"recent"`
	Bookmarks []bookmark `json:"bookmarks"`
	Tabs      []savedTab `json:"tabs,omitempty"`
	Active    string     `json:"active,omitempty"`
}

func (m *Model) projectStatePath() string {
	return filepath.Join(m.stateDir(), "projects", pathHash(m.root)+".json")
}

func (m *Model) loadProjectState() {
	data, err := os.ReadFile(m.projectStatePath())
	if err != nil {
		return
	}
	var s savedState
	if json.Unmarshal(data, &s) != nil {
		return
	}
	m.sym.recentFiles, m.bookmarks = s.Recent, s.Bookmarks
	m.savedTabs, m.savedActive = s.Tabs, s.Active
}

func (m *Model) saveProjectState() {
	tabs, active := m.openTabs()
	if len(m.sym.recentFiles) == 0 && len(m.bookmarks) == 0 && len(tabs) == 0 && !m.hadState {
		return
	}
	m.hadState = true
	data, err := json.Marshal(savedState{m.root, m.sym.recentFiles, m.bookmarks, tabs, active})
	if err != nil || os.MkdirAll(filepath.Dir(m.projectStatePath()), 0o700) != nil {
		return
	}
	_ = fileio.Write(m.projectStatePath(), data)
}

// shiftBookmarks follows an edit in d.
func (m *Model) shiftBookmarks(d *Document, c buffer.Change) {
	dl := c.NewEnd.Line - c.OldEnd.Line
	if dl == 0 {
		return
	}
	for i := range m.bookmarks {
		b := &m.bookmarks[i]
		if b.Path != d.Abs {
			continue
		}
		switch {
		case b.Line > c.OldEnd.Line || (b.Line == c.OldEnd.Line && (c.OldEnd.Col == 0 || b.Line > c.Start.Line) || (b.Line == c.Start.Line && c.Start.Col == 0 && dl > 0)):
			b.Line += dl
		case b.Line > c.Start.Line:
			b.Line = c.Start.Line
		}
	}
}

func (m *Model) toggleBookmark() {
	d := m.doc()
	if d.Untitled() {
		m.setStatus("Save the file first")
		return
	}
	line := d.Buf.Cursor.Line
	for i, b := range m.bookmarks {
		if b.Path == d.Abs && b.Line == line {
			m.bookmarks = append(m.bookmarks[:i:i], m.bookmarks[i+1:]...)
			m.setStatus("Bookmark removed")
			m.saveProjectState()
			return
		}
	}
	m.bookmarks = append(m.bookmarks, bookmark{d.Abs, line, strings.TrimSpace(d.Buf.LineString(line))})
	m.setStatus("Bookmark set. " + m.keyHint("show-bookmarks") + " lists them all")
	m.saveProjectState()
}

func (m *Model) showBookmarks() {
	if len(m.bookmarks) == 0 {
		m.setStatus("No bookmarks. " + m.keyHint("toggle-bookmark") + " sets one")
		return
	}
	cache := map[string][]string{}
	var ts []resultTarget
	for _, b := range m.bookmarks {
		ts = append(ts, resultTarget{abs: b.Path, line: b.Line})
	}
	m.pickTargets("Bookmarks", ts, cache)
}
