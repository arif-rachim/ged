package app

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/arif-rachim/ged/internal/backup"
	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/config"
	"github.com/arif-rachim/ged/internal/diff"
	"github.com/arif-rachim/ged/internal/fileio"
	"github.com/arif-rachim/ged/internal/ui"
	"github.com/arif-rachim/ged/internal/watch"
)

type fileState struct {
	watcher    *watch.Watcher
	backups    *backup.Store
	lastBackup time.Time
	lastPoll   time.Time
	lastEdit   time.Time
	edited     bool
	backedUp   map[*Document]int // buffer version written to backup
}

// FilesChangedMsg reports a batch of changed paths (from the watcher, the
// poller, or focus regain).
type FilesChangedMsg struct{ Paths []string }

func (m *Model) initFiles() {
	dir := m.cfg.BackupDir
	if dir == "" {
		dir = filepath.Join(config.StateDir(), "backup")
	}
	m.files = &fileState{backups: backup.New(dir), backedUp: map[*Document]int{}}
}

func (m *Model) startServices() {
	w, err := watch.New(100*time.Millisecond, func(paths []string) {
		m.send(FilesChangedMsg{Paths: paths})
	})
	if err != nil {
		m.setError("file watcher: " + err.Error() + " (polling instead)")
	} else {
		m.files.watcher = w
		for _, d := range m.docs {
			if !d.Untitled() {
				_ = w.AddFile(d.Abs)
			}
		}
	}
	m.startProjectWatch()
	m.startLSP()
	m.startIndexer()
	go func() { m.send(m.openRepo()) }()
}

func (m *Model) shutdown() {
	if m.files.watcher != nil {
		m.files.watcher.Close()
	}
	m.stopLSP()
	m.stopIndexer()
	if m.run.proc != nil {
		m.run.proc.Kill()
	}
	m.saveProjectState()
}

// onDocOpened wires a newly opened document to the services.
func (m *Model) onDocOpened(d *Document) {
	d.Buf.Subscribe(func(c buffer.Change) { m.onBufferChange(d, c) })
	if m.files.watcher != nil {
		_ = m.files.watcher.AddFile(d.Abs)
	}
	m.checkBackup(d)
	m.lspDidOpen(d)
}

func (m *Model) onDocClosed(d *Document) {
	if m.files.watcher != nil && !d.Untitled() {
		m.files.watcher.RemoveFile(d.Abs)
	}
	if !d.Untitled() && !d.Buf.Dirty() {
		m.files.backups.Delete(d.Abs)
	}
	delete(m.files.backedUp, d)
	delete(m.git.marks, d)
	if m.split.other.doc == d {
		m.split = splitState{}
	}
	m.lspDidClose(d)
}

func (m *Model) onBufferChange(d *Document, c buffer.Change) {
	m.files.lastEdit = m.now()
	m.files.edited = true
	d.caretState.shift(c)
	d.snippet.shift(c)
	d.folds.shift(c)
	d.insight.shift(c)
	d.uses.shift(c)
	m.shiftPane(d, c)
	m.shiftBookmarks(d, c)
	m.lspOnChange(d, c)
}

func (m *Model) afterEdit() {}

// ---- saving -------------------------------------------------------------

func (m *Model) saveDoc(d *Document, auto bool) error {
	if d.Untitled() {
		if auto {
			return nil
		}
		m.saveAsPrompt(d)
		return nil
	}
	if d.Conflict && !auto {
		m.ask("File changed on disk since you kept your version. Overwrite it? [Y]es  [N]o", map[string]func(){
			"y": func() {
				d.Conflict = false
				if err := m.writeDoc(d); err != nil {
					m.setError(err.Error())
				}
			},
			"n": func() {},
		})
		return nil
	}
	return m.writeDoc(d)
}

func (m *Model) writeDoc(d *Document) error {
	data := []byte(d.Buf.DiskText())
	m.keepVersion(d.Abs, data)
	if err := fileio.Write(d.Abs, data); err != nil {
		return err
	}
	d.Disk = fileio.Of(d.Abs, data)
	d.Buf.MarkSaved()
	d.Deleted = false
	d.Conflict = false
	if d.Banner == bannerExternal {
		d.Banner = bannerNone
	}
	m.files.backups.Delete(d.Abs)
	delete(m.files.backedUp, d)
	m.savedFlag = m.now()
	m.lspDidSave(d)
	m.indexFile(d.Abs)
	m.refreshGit()
	return nil
}

func (m *Model) saveAsPrompt(d *Document) {
	m.openPrompt(&prompt{
		input: ui.Input{Prompt: "Save as: "},
		onSubmit: func(s string) {
			m.closePrompt()
			s = strings.TrimSpace(s)
			if s == "" {
				return
			}
			if !filepath.IsAbs(s) {
				s = filepath.Join(m.root, s)
			}
			d.Abs = s
			d.Path = relPath(m.root, s)
			if err := m.writeDoc(d); err != nil {
				m.setError(err.Error())
				d.Abs, d.Path = "", ""
				return
			}
			d.Buf.Subscribe(func(c buffer.Change) { m.onBufferChange(d, c) })
			if m.files.watcher != nil {
				_ = m.files.watcher.AddFile(d.Abs)
			}
			m.lspDidOpen(d)
		},
	})
}

func (m *Model) saveAll() {
	n := 0
	for _, d := range m.docs {
		if d.Buf.Dirty() && !d.Untitled() {
			if err := m.saveDoc(d, false); err != nil {
				m.setError(err.Error())
				return
			}
			n++
		}
	}
	m.setStatus("Saved " + plural(n, "file"))
}

// canAutosave applies the exclusions: untitled, read-only, conflict,
// pending banner, excluded globs.
func (m *Model) canAutosave(d *Document) bool {
	if m.cfg.Autosave.Off || d.Untitled() || d.ReadOnly || d.Conflict || d.Banner != bannerNone || !d.Buf.Dirty() {
		return false
	}
	for _, g := range m.cfg.Autosave.Exclude {
		if ok, _ := filepath.Match(g, filepath.Base(d.Abs)); ok {
			return false
		}
		if ok, _ := filepath.Match(g, d.Path); ok {
			return false
		}
	}
	return true
}

func (m *Model) autosave(d *Document) {
	if !m.canAutosave(d) {
		return
	}
	if err := m.writeDoc(d); err != nil {
		m.setError("Autosave failed: " + err.Error())
	}
}

func (m *Model) autosaveAll() {
	for _, d := range m.docs {
		m.autosave(d)
	}
}

func (m *Model) onSwitchAway(prev *Document) {
	if m.cfg.Autosave.OnSwitch {
		m.autosave(prev)
	}
}

func (m *Model) onBlur() {
	if m.cfg.Autosave.OnFocusLost {
		m.autosaveAll()
	}
}

func (m *Model) onFocus() {
	// Always re-check open files when the terminal regains focus.
	m.pollFiles(true)
	m.refreshTree()
}

func (m *Model) onTick(now time.Time) {
	fs := m.files
	if m.status != "" && now.Sub(m.statusAt) > 8*time.Second {
		m.status, m.statusErr = "", false
	}
	if m.cfg.Autosave.AfterDelay && fs.edited && now.Sub(fs.lastEdit) >= time.Duration(m.cfg.Autosave.DelayMS)*time.Millisecond {
		fs.edited = false
		m.autosaveAll()
	}
	if now.Sub(fs.lastBackup) >= 5*time.Second {
		fs.lastBackup = now
		m.writeBackups(false)
	}
	poll := time.Duration(m.cfg.PollMS) * time.Millisecond
	if poll <= 0 {
		poll = 2 * time.Second
	}
	if now.Sub(fs.lastPoll) >= poll {
		fs.lastPoll = now
		m.pollFiles(false)
	}
	m.tickLSP(now)
	m.tickGit(now)
}

// pollFiles compares the mtime/size of open files with what we know; a
// fallback for file systems without reliable events.
func (m *Model) pollFiles(force bool) {
	var changed []string
	for _, d := range m.docs {
		if d.Untitled() {
			continue
		}
		st := fileio.Stat(d.Abs)
		if force || !st.SameStat(d.Disk) || time.Since(st.ModTime) < 2*time.Second {
			changed = append(changed, d.Abs)
		}
	}
	if len(changed) > 0 {
		m.filesChanged(changed)
	}
}

// filesChanged handles a batch of changed paths.
func (m *Model) filesChanged(paths []string) {
	reloaded, conflicts, deleted := 0, 0, 0
	var others []string
	for _, p := range paths {
		i := m.findDoc(p)
		if i < 0 {
			others = append(others, p)
			continue
		}
		d := m.docs[i]
		switch m.checkDisk(d) {
		case diskReloaded:
			reloaded++
		case diskConflict:
			conflicts++
		case diskDeleted:
			deleted++
		}
	}
	if len(others) > 0 {
		m.externalChanges(others)
	}
	var parts []string
	if reloaded == 1 && conflicts == 0 && deleted == 0 {
		m.setStatus("Reloaded: changed on disk")
		return
	}
	if reloaded > 0 {
		parts = append(parts, "Reloaded "+plural(reloaded, "file"))
	}
	if conflicts > 0 {
		parts = append(parts, plural(conflicts, "conflict"))
	}
	if deleted > 0 {
		parts = append(parts, plural(deleted, "file")+" deleted on disk")
	}
	if len(parts) > 0 {
		m.setStatus(strings.Join(parts, ", "))
	}
}

type diskResult int

const (
	diskSame diskResult = iota
	diskReloaded
	diskConflict
	diskDeleted
)

func (m *Model) checkDisk(d *Document) diskResult {
	st := fileio.Stat(d.Abs)
	if !st.Exists {
		if d.Disk.Exists && !d.Deleted {
			d.Deleted = true
			d.Disk = fileio.Fingerprint{}
			return diskDeleted
		}
		return diskSame
	}
	// Same size and mtime normally means unchanged, but a file written
	// twice within the file system's timestamp granularity looks the same
	// ("racy" stat), so recent mtimes are always hashed.
	if st.SameStat(d.Disk) && time.Since(st.ModTime) > 2*time.Second {
		return diskSame
	}
	data, err := os.ReadFile(d.Abs)
	if err != nil {
		return diskSame
	}
	fp := fileio.Of(d.Abs, data)
	if fp.Hash == d.Disk.Hash {
		d.Disk = fp // touch only, or our own write
		d.Deleted = false
		return diskSame
	}
	d.Deleted = false
	if !d.Buf.Dirty() {
		d.Buf.Reload(string(data))
		d.Disk = fp
		return diskReloaded
	}
	if d.Conflict {
		// Already decided to keep ours; remember the new disk state.
		d.Disk = fp
		return diskConflict
	}
	d.Banner = bannerExternal
	return diskConflict
}

func (m *Model) reloadActive() {
	d := m.doc()
	if d.Untitled() {
		return
	}
	data, err := os.ReadFile(d.Abs)
	if err != nil {
		m.setError(err.Error())
		return
	}
	d.Buf.Reload(string(data))
	d.Disk = fileio.Of(d.Abs, data)
	d.Conflict, d.Deleted = false, false
	d.Banner = bannerNone
	m.files.backups.Delete(d.Abs)
	m.setStatus("Reloaded from disk")
}

// ---- banner -----------------------------------------------------------------

func (m *Model) bannerText() string {
	switch m.doc().Banner {
	case bannerExternal:
		return "File changed on disk.  [R] Reload from disk (discard mine)   [K] Keep mine   [D] Show diff"
	case bannerBackup:
		return "Unsaved changes from a previous session found.  [R] Restore unsaved changes   [D] Show diff   [X] Discard backup"
	}
	return ""
}

// bannerKey handles R/K/D/X on the active document's banner. Only Alt or
// plain letters with the banner focused are taken; typing continues to work
// through Alt+letter... to keep it simple plain letters answer the banner.
func (m *Model) bannerKey(key string) bool {
	d := m.doc()
	key = strings.TrimPrefix(key, "alt+")
	switch d.Banner {
	case bannerExternal:
		switch key {
		case "r", "shift+r":
			m.reloadActive()
			return true
		case "k", "shift+k":
			d.Banner = bannerNone
			d.Conflict = true
			d.Disk = fileio.Take(d.Abs)
			m.setStatus("Kept your version (conflict). Saving will ask before overwriting.")
			return true
		case "d", "shift+d":
			disk, _ := os.ReadFile(d.Abs)
			m.showDiff("Diff: disk → yours", string(disk), d.Buf.Text())
			return true
		}
	case bannerBackup:
		switch key {
		case "r", "shift+r":
			m.restoreBackup(d)
			return true
		case "x", "shift+x":
			d.Banner = bannerNone
			m.files.backups.Delete(d.Abs)
			d.backupText = ""
			m.setStatus("Backup discarded")
			return true
		case "d", "shift+d":
			m.showDiff("Diff: disk → backup", d.Buf.Text(), d.backupText)
			return true
		}
	}
	return false
}

func (m *Model) showDiff(title, a, b string) { m.showDiffOf(title, a, b, "") }

// showDiffOf shows what changed from a to b. Enter opens abs, whose content
// is b, at the line.
func (m *Model) showDiffOf(title, a, b, abs string) {
	lines := diff.Hunks(diff.Lines(a, b), 3)
	items := make([]ui.Item, 0, len(lines))
	at := 0
	for _, l := range lines {
		it := ui.Item{Label: string(l.Op) + " " + l.Text}
		switch l.Op {
		case 0:
			it = ui.Item{Label: "…", Header: true}
		case diff.Insert:
			it.Badge = "+"
			it.Label = l.Text
			it.Detail = ""
		case diff.Delete:
			it.Badge = "-"
			it.Label = l.Text
		default:
			it.Badge = " "
			it.Label = l.Text
		}
		if l.B > 0 {
			at = l.B - 1
		}
		if abs != "" && l.Op != 0 {
			it.Data = resultTarget{abs: abs, line: at}
		}
		items = append(items, it)
	}
	if len(items) == 0 {
		items = append(items, ui.Item{Label: "(no differences)"})
	}
	m.showResults(title, "", items)
}

// ---- backups ----------------------------------------------------------------

func (m *Model) writeBackups(hotExit bool) {
	for _, d := range m.docs {
		if d.Untitled() {
			continue
		}
		if !d.Buf.Dirty() {
			if _, ok := m.files.backedUp[d]; ok {
				m.files.backups.Delete(d.Abs)
				delete(m.files.backedUp, d)
			}
			continue
		}
		if v, ok := m.files.backedUp[d]; ok && v == d.Buf.Version() && !hotExit {
			continue
		}
		e := backup.Entry{Path: d.Abs, Text: d.Buf.Text(), Line: d.Buf.Cursor.Line, Col: d.Buf.Cursor.Col, Time: m.now(), HotExit: hotExit}
		if err := m.files.backups.Write(e); err == nil {
			m.files.backedUp[d] = d.Buf.Version()
		}
	}
}

// checkBackup offers (or, after a hot exit, applies) a newer backup.
func (m *Model) checkBackup(d *Document) {
	e, err := m.files.backups.Read(d.Abs)
	if err != nil || e == nil {
		return
	}
	text := d.Buf.Text()
	if e.Text == text {
		m.files.backups.Delete(d.Abs)
		return
	}
	st := fileio.Stat(d.Abs)
	if st.Exists && !e.Time.After(st.ModTime) {
		// The file was saved after the backup: the backup is stale.
		m.files.backups.Delete(d.Abs)
		return
	}
	d.backupText = e.Text
	d.backupCursor = buffer.Pos{Line: e.Line, Col: e.Col}
	if e.HotExit {
		m.restoreBackup(d)
		return
	}
	d.Banner = bannerBackup
}

func (m *Model) restoreBackup(d *Document) {
	b := d.Buf
	b.Checkpoint()
	b.BeginGroup("")
	b.Replace(buffer.Range{Start: buffer.Pos{}, End: b.End()}, d.backupText)
	b.Checkpoint()
	b.MarkDirty()
	b.SetCursor(d.backupCursor, false)
	d.Banner = bannerNone
	d.backupText = ""
	m.setStatus("Restored unsaved changes")
}

func (m *Model) restoreHotExit(noArgs bool) {
	if !noArgs || !m.cfg.HotExit {
		return
	}
	for _, e := range m.files.backups.List() {
		// Files of other projects come back with their project.
		if e.HotExit && within(m.root, e.Path) {
			m.openAt(e.Path, 0, 0, false)
		}
	}
}

// ---- quitting and closing ---------------------------------------------------

func (m *Model) dirtyDocs() []*Document {
	var out []*Document
	for _, d := range m.docs {
		if d.Buf.Dirty() {
			out = append(out, d)
		}
	}
	return out
}

func (m *Model) requestQuit() {
	dirty := m.dirtyDocs()
	if len(dirty) == 0 {
		m.quit = true
		return
	}
	if m.cfg.HotExit {
		m.writeBackups(true)
		m.quit = true
		return
	}
	m.ask(plural(len(dirty), "unsaved file")+". [S]ave all and quit  [D]iscard and quit  [C]ancel", map[string]func(){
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
			m.quit = true
		},
		"d": func() {
			for _, d := range dirty {
				if !d.Untitled() {
					m.files.backups.Delete(d.Abs)
				}
			}
			m.quit = true
		},
		"c": func() {},
	})
}

func (m *Model) closeActive() {
	d := m.doc()
	i := m.active
	if !d.Buf.Dirty() {
		m.closeDoc(i)
		return
	}
	m.ask("Save "+d.Name()+" before closing? [Y]es  [N]o  [C]ancel", map[string]func(){
		"y": func() {
			if err := m.saveDoc(d, false); err != nil {
				m.setError(err.Error())
				return
			}
			if !d.Buf.Dirty() {
				m.closeDoc(m.findDocPtr(d))
			}
		},
		"n": func() {
			if !d.Untitled() {
				m.files.backups.Delete(d.Abs)
			}
			d.Buf.MarkSaved()
			m.closeDoc(m.findDocPtr(d))
		},
		"c": func() {},
	})
}

func (m *Model) findDocPtr(d *Document) int {
	for i, x := range m.docs {
		if x == d {
			return i
		}
	}
	return m.active
}
