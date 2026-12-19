package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/arif-rachim/ged/internal/fileio"
	"github.com/arif-rachim/ged/internal/symbols"
	"github.com/arif-rachim/ged/internal/ui"
)

// ---- opening another project --------------------------------------------
//
// One window holds one project. Opening another folder shuts this model's
// services down and sets nextRoot; the Window then builds a fresh model for
// the new folder (see window.go).

const maxRecentProjects = 20

func (m *Model) recentProjectsPath() string {
	return filepath.Join(m.stateDir(), "recent-projects.json")
}

// recentProjects lists the folders opened before, most recent first. Folders
// that no longer exist are left out.
func (m *Model) recentProjects() []string {
	data, err := os.ReadFile(m.recentProjectsPath())
	if err != nil {
		return nil
	}
	var list []string
	if json.Unmarshal(data, &list) != nil {
		return nil
	}
	out := list[:0]
	for _, p := range list {
		if isDir(p) {
			out = append(out, p)
		}
	}
	return out
}

// noteProject puts this project first in the recent projects.
func (m *Model) noteProject() {
	list := []string{m.root}
	for _, p := range m.recentProjects() {
		if p != m.root && len(list) < maxRecentProjects {
			list = append(list, p)
		}
	}
	data, err := json.Marshal(list)
	if err != nil || os.MkdirAll(m.stateDir(), 0o700) != nil {
		return
	}
	_ = fileio.Write(m.recentProjectsPath(), data)
}

// openProject leaves this project for dir, asking first about unsaved files.
func (m *Model) openProject(dir string) {
	abs, err := filepath.Abs(expandHome(strings.TrimSpace(dir)))
	if err != nil || !isDir(abs) {
		m.setError("Not a folder: " + dir)
		return
	}
	if abs == m.root {
		m.setStatus(tildePath(abs) + " is already open")
		return
	}
	leave := func() { m.nextRoot = abs }
	dirty := m.dirtyDocs()
	if len(dirty) == 0 {
		leave()
		return
	}
	if m.cfg.HotExit {
		// The changes come back when this project is opened again.
		m.writeBackups(true)
		leave()
		return
	}
	m.ask(plural(len(dirty), "unsaved file")+". [S]ave all and open  [D]iscard and open  [C]ancel", map[string]func(){
		"s": func() {
			for _, d := range dirty {
				if d.Untitled() {
					continue
				}
				if err := m.writeDoc(d); err != nil {
					m.setError(err.Error())
					return
				}
			}
			leave()
		},
		"d": func() {
			for _, d := range dirty {
				if !d.Untitled() {
					m.files.backups.Delete(d.Abs)
				}
			}
			leave()
		},
		"c": func() {},
	})
}

// openFolderPicker asks for a folder to open as the project: type a path
// (Tab goes into the selected folder, Backspace after a "/" goes up) and
// press Enter.
func (m *Model) openFolderPicker() {
	p := &picker{title: "Open Folder"}
	p.input.Prompt = "› "
	p.input.Set(withSlash(tildePath(filepath.Dir(m.root))))
	p.query = func(q string, _ int) { p.list.SetItems(folderItems(q)) }
	p.onKey = func(key string) bool {
		switch key {
		case "tab":
			if it := p.list.Selected(); it != nil {
				p.input.Set(withSlash(tildePath(it.Data.(string))))
				p.query(p.input.String(), 0)
			}
			return true
		case "backspace":
			s := p.input.String()
			if p.input.Cur != len(p.input.Value) || !strings.HasSuffix(s, "/") || s == "/" {
				return false
			}
			p.input.Set(withSlash(tildePath(filepath.Dir(expandHome(strings.TrimSuffix(s, "/"))))))
			p.query(p.input.String(), 0)
			return true
		}
		return false
	}
	p.accept = func(it *ui.Item, _ bool) { m.openProject(it.Data.(string)) }
	p.footer = func() string { return "Enter open · Tab go into folder · Backspace up a folder" }
	m.openPicker(p)
}

// folderItems lists the folders matching a typed path: the subfolders of
// "dir/" (the folder itself first), or the folders of dir matching "dir/na".
func folderItems(q string) []ui.Item {
	path := expandHome(strings.TrimSpace(q))
	if path == "" {
		path = string(filepath.Separator)
	}
	if !filepath.IsAbs(path) {
		path, _ = filepath.Abs(path)
	}
	dir, prefix := path, ""
	if !strings.HasSuffix(path, "/") {
		dir, prefix = filepath.Dir(path), filepath.Base(path)
	}
	dir = filepath.Clean(dir)
	var items []ui.Item
	if prefix == "" && isDir(dir) {
		items = append(items, folderItem(dir, filepath.Base(dir)+"/", nil, "this folder"))
	}
	entries, _ := os.ReadDir(dir)
	type cand struct {
		it ui.Item
		r  symbols.MatchResult
	}
	var cands []cand
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".") {
			continue
		}
		full := filepath.Join(dir, name)
		if !e.IsDir() && (e.Type()&os.ModeSymlink == 0 || !isDir(full)) {
			continue
		}
		r := symbols.Match(prefix, name)
		if prefix != "" && r.Tier == symbols.TierNone {
			continue
		}
		cands = append(cands, cand{folderItem(full, name+"/", r.Positions, ""), r})
		if len(cands) == 500 {
			break
		}
	}
	if prefix != "" {
		sort.SliceStable(cands, func(i, j int) bool {
			if cands[i].r.Tier != cands[j].r.Tier {
				return cands[i].r.Tier > cands[j].r.Tier
			}
			return cands[i].r.Score > cands[j].r.Score
		})
	}
	for _, c := range cands {
		items = append(items, c.it)
	}
	return items
}

func folderItem(path, label string, hits []int, detail string) ui.Item {
	return ui.Item{Label: label, Hits: hits, Detail: detail, Right: projectKind(path), Data: path}
}

// projectKind names what a folder looks like it holds ("go · git").
func projectKind(dir string) string {
	var kinds []string
	for _, k := range []struct{ file, kind string }{
		{"package.json", "node"}, {"go.mod", "go"}, {"pyproject.toml", "python"},
		{"requirements.txt", "python"}, {"Cargo.toml", "rust"}, {".git", "git"},
	} {
		if len(kinds) > 0 && kinds[len(kinds)-1] == k.kind {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, k.file)); err == nil {
			kinds = append(kinds, k.kind)
		}
	}
	return strings.Join(kinds, " · ")
}

// recentProjectsPicker lists the projects opened before.
func (m *Model) recentProjectsPicker() {
	var list []string
	for _, p := range m.recentProjects() {
		if p != m.root {
			list = append(list, p)
		}
	}
	if len(list) == 0 {
		m.setStatus("No other recent projects: File › Open Folder… opens one")
		return
	}
	p := &picker{title: "Recent Projects"}
	p.input.Prompt = "› "
	p.query = func(q string, _ int) {
		q = strings.TrimSpace(q)
		var items []ui.Item
		for _, dir := range list {
			name := filepath.Base(dir)
			r := symbols.Match(q, name)
			if q != "" && r.Tier == symbols.TierNone && !strings.Contains(strings.ToLower(dir), strings.ToLower(q)) {
				continue
			}
			items = append(items, ui.Item{Label: name, Hits: r.Positions, Detail: tildePath(dir), Right: projectKind(dir), Data: dir})
		}
		p.list.SetItems(items)
	}
	p.accept = func(it *ui.Item, _ bool) { m.openProject(it.Data.(string)) }
	m.openPicker(p)
}

// ---- open tabs per project ----------------------------------------------

// savedTab is an open tab remembered for the next visit to the project.
type savedTab struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
}

func (m *Model) openTabs() (tabs []savedTab, active string) {
	for _, d := range m.docs {
		if !d.Untitled() {
			tabs = append(tabs, savedTab{d.Abs, d.Buf.Cursor.Line, d.Buf.Cursor.Col})
		}
	}
	if d := m.doc(); !d.Untitled() {
		active = d.Abs
	}
	return tabs, active
}

// reopenTabs opens the tabs the project had last time.
func (m *Model) reopenTabs() {
	recent := append([]string(nil), m.sym.recentFiles...)
	for _, t := range m.savedTabs {
		if fi, err := os.Stat(t.Path); err == nil && !fi.IsDir() {
			m.openAt(t.Path, t.Line+1, t.Col+1, false)
		}
	}
	m.sym.recentFiles = recent // reopening is not using the files
	if i := m.findDoc(m.savedActive); i >= 0 {
		m.switchTo(i)
	}
}

// ---- paths --------------------------------------------------------------

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func withSlash(p string) string {
	if strings.HasSuffix(p, "/") {
		return p
	}
	return p + "/"
}

// tildePath writes paths under the home folder as "~/...".
func tildePath(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" || home == "/" {
		return p
	}
	if p == home {
		return "~"
	}
	if within(home, p) {
		return "~/" + filepath.ToSlash(strings.TrimPrefix(p, withSlash(home)))
	}
	return p
}

// expandHome turns a leading "~" into the home folder.
func expandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return home + p[1:]
}
