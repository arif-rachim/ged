package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/config"
	"github.com/arif-rachim/ged/internal/fileio"
	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/ui"
)

// Rename, move and delete files and folders from the project tree. Open tabs
// follow, language servers update imports, and the last operation can be
// undone. Deleted files go to ged's own trash.

const maxRenameFiles = 500 // files of a folder that servers are told about

type fileRenamedMsg struct {
	from, to string
	edits    []lspEditMsg
	versions map[*Document]int
}

// stateDir is where ged keeps things between sessions.
func (m *Model) stateDir() string {
	if m.cfg.BackupDir != "" {
		return m.cfg.BackupDir
	}
	return config.StateDir()
}

func within(dir, path string) bool {
	return path == dir || strings.HasPrefix(path, strings.TrimSuffix(dir, string(filepath.Separator))+string(filepath.Separator))
}

// targetPath is what file commands act on: the selected row when the tree
// has focus, else the active file.
func (m *Model) targetPath() string {
	if t := m.tree; t.open && t.focused && t.sel >= 0 && t.sel < len(t.rows) {
		return t.rows[t.sel].path
	}
	return m.doc().Abs
}

func (m *Model) renameFilePrompt(path string) {
	if path == "" || path == m.root {
		m.setStatus("Select a file or folder first")
		return
	}
	in := ui.Input{Prompt: "Rename or move " + filepath.Base(path) + " to: "}
	in.Set(filepath.ToSlash(relPath(m.root, path)))
	m.openPrompt(&prompt{
		input: in,
		info:  func() string { return "Change the folder to move it" },
		onSubmit: func(s string) {
			s = strings.TrimSpace(s)
			to := filepath.FromSlash(s)
			if !filepath.IsAbs(to) {
				to = filepath.Join(m.root, to)
			}
			if s == "" || to == path {
				m.closePrompt()
				return
			}
			// The prompt stays open on errors so the name can be corrected.
			if within(path, to) {
				m.setError("A folder cannot be moved into itself")
				return
			}
			if fi, err := os.Lstat(to); err == nil {
				// Only a change of case may find itself there.
				if me, err := os.Lstat(path); err != nil || !os.SameFile(fi, me) {
					m.setError(relPath(m.root, to) + " already exists")
					return
				}
			}
			m.closePrompt()
			m.renameFile(path, to)
		},
	})
}

// renameFile first asks the language servers which imports change.
func (m *Model) renameFile(from, to string) {
	var cs []*lsp.Client
	if m.lsp.mgr != nil {
		for _, c := range m.lsp.mgr.Clients() {
			if c.UpdatesImports() && within(c.Root, from) {
				cs = append(cs, c)
			}
		}
	}
	msg := fileRenamedMsg{from: from, to: to}
	if len(cs) == 0 {
		m.onFileRenamed(msg)
		return
	}
	m.flushAll()
	msg.versions = m.bufferVersions()
	m.setStatus("Updating imports…")
	m.cmd(func() tea.Msg {
		pairs := renamedFiles(from, to)
		for _, c := range cs {
			ctx, cancel := m.requestCtx()
			we, err := c.WillRenameFiles(ctx, pairs)
			cancel()
			if err == nil {
				msg.edits = append(msg.edits, lspEditMsg{c: c, edit: &we})
			}
		}
		return msg
	})
}

// renamedFiles pairs the old and new path of a file, or of the files in a
// folder.
func renamedFiles(from, to string) [][2]string {
	var out [][2]string
	_ = filepath.WalkDir(from, func(p string, e fs.DirEntry, err error) error {
		if err != nil || len(out) >= maxRenameFiles {
			return filepath.SkipAll
		}
		if e.IsDir() && e.Name() == "node_modules" {
			return filepath.SkipDir
		}
		if e.Type().IsRegular() {
			out = append(out, [2]string{p, to + strings.TrimPrefix(p, from)})
		}
		return nil
	})
	return out
}

func (m *Model) onFileRenamed(msg fileRenamedMsg) {
	// Imports first: the edits name the files where they still are.
	imports := 0
	for _, e := range msg.edits {
		n, _, ok := m.applyWorkspaceEdit("Updating imports", *e.edit, e.c.Encoding, msg.versions)
		if !ok {
			return // nothing moved yet
		}
		imports += n
		msg.versions = m.bufferVersions()
	}
	if err := m.movePath(msg.from, msg.to); err != nil {
		m.setError(err.Error())
		return
	}
	from, to := msg.from, msg.to
	m.fileUndo = func() error { return m.movePath(to, from) }
	s := "Renamed to " + relPath(m.root, to)
	if filepath.Dir(from) != filepath.Dir(to) {
		s = "Moved to " + relPath(m.root, to)
	}
	if imports > 0 {
		s += ", " + plural(imports, "import") + " updated. Changed files that are open still need saving"
	}
	m.setStatus(s)
}

// movePath moves a file or folder on disk and everything in ged with it.
func (m *Model) movePath(from, to string) error {
	if _, err := os.Lstat(to); err == nil && !strings.EqualFold(from, to) {
		return errors.New(relPath(m.root, to) + " already exists")
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	pairs := renamedFiles(from, to)
	if err := os.Rename(from, to); err != nil {
		return err
	}
	moved := func(p string) string { return to + strings.TrimPrefix(p, from) }
	for _, d := range m.docs {
		if !d.Untitled() && within(from, d.Abs) {
			m.rebindDoc(d, moved(d.Abs))
		}
	}
	for i, p := range m.sym.recentFiles {
		if within(from, p) {
			m.sym.recentFiles[i] = moved(p)
		}
	}
	for i := range m.bookmarks {
		if b := &m.bookmarks[i]; within(from, b.Path) {
			b.Path = moved(b.Path)
		}
	}
	for p := range m.tree.expanded {
		if within(from, p) {
			delete(m.tree.expanded, p)
			m.tree.expanded[moved(p)] = true
		}
	}
	var changed []string
	for _, x := range pairs {
		changed = append(changed, x[0], x[1])
	}
	m.externalChanges(changed)
	m.refreshTree()
	m.selectInTree(to)
	return nil
}

// rebindDoc makes d the document of another path.
func (m *Model) rebindDoc(d *Document, abs string) {
	if m.files.watcher != nil {
		m.files.watcher.RemoveFile(d.Abs)
	}
	m.files.backups.Delete(d.Abs)
	delete(m.files.backedUp, d)
	m.lspDidClose(d)
	d.Abs, d.Path = abs, relPath(m.root, abs)
	if l := lang.Detect(abs, d.Buf.LineString(0)); l != d.Lang {
		d.setLanguage(l)
	}
	if m.files.watcher != nil {
		_ = m.files.watcher.AddFile(abs)
	}
	m.lspDidOpen(d)
}

// selectInTree puts the tree's selection on path if it is visible.
func (m *Model) selectInTree(path string) {
	for i, r := range m.tree.rows {
		if r.path == path {
			m.tree.sel = i
		}
	}
}

func (m *Model) deleteFileAsk(path string) {
	if path == "" || path == m.root {
		m.setStatus("Select a file or folder first")
		return
	}
	fi, err := os.Lstat(path)
	if err != nil {
		m.setError(err.Error())
		return
	}
	what := filepath.Base(path)
	if fi.IsDir() {
		n := len(renamedFiles(path, path))
		what += " with " + plural(n, "file")
		if n >= maxRenameFiles {
			what = filepath.Base(path) + " with " + itoa(n) + " files or more"
		}
	}
	for _, d := range m.docs {
		if !d.Untitled() && within(path, d.Abs) && d.Buf.Dirty() {
			what += " and unsaved changes"
			break
		}
	}
	m.ask("Delete "+what+"? [Y]es  [N]o", map[string]func(){
		"y": func() { m.deletePath(path) },
		"n": func() {},
	})
}

func (m *Model) deletePath(path string) {
	trash := filepath.Join(m.stateDir(), "trash", m.now().Format("20060102-150405.000")+"-"+filepath.Base(path))
	// Unsaved text of open tabs would be lost for good: write it first, so
	// undo brings it back.
	for _, d := range m.docs {
		if !d.Untitled() && !d.ReadOnly && within(path, d.Abs) && d.Buf.Dirty() {
			_ = fileio.Write(d.Abs, []byte(d.Buf.DiskText()))
		}
	}
	files := renamedFiles(path, path)
	if err := os.MkdirAll(filepath.Dir(trash), 0o700); err != nil {
		m.setError(err.Error())
		return
	}
	if err := moveAnywhere(path, trash); err != nil {
		m.setError("Not deleted: " + err.Error())
		return
	}
	var gone []string
	for i := len(m.docs) - 1; i >= 0; i-- {
		if d := m.docs[i]; !d.Untitled() && within(path, d.Abs) {
			active := m.doc()
			m.files.backups.Delete(d.Abs)
			d.Buf.MarkSaved()
			m.closeDoc(i)
			if active != d {
				m.active = m.findDocPtr(active)
			}
		}
	}
	for _, f := range files {
		gone = append(gone, f[0])
	}
	m.externalChanges(gone)
	m.refreshTree()
	m.fileUndo = func() error {
		if _, err := os.Lstat(path); err == nil {
			return errors.New(relPath(m.root, path) + " already exists")
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := moveAnywhere(trash, path); err != nil {
			return err
		}
		m.externalChanges(gone)
		m.refreshTree()
		m.selectInTree(path)
		return nil
	}
	m.setStatus("Deleted " + relPath(m.root, path) + ". Undo: Edit > Undo rename or delete of a file")
	pruneOld(filepath.Dir(trash), m.now().Add(-30*24*time.Hour))
}

// pruneOld removes entries of dir last changed before t.
func pruneOld(dir string, t time.Time) {
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		// The name starts with the time of deletion.
		if at, err := time.ParseInLocation("20060102-150405", e.Name()[:min(15, len(e.Name()))], time.Local); err == nil && at.Before(t) {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

// moveAnywhere renames, or copies and deletes between file systems.
func moveAnywhere(from, to string) error {
	err := os.Rename(from, to)
	if err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return err
	}
	fi, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		err = os.CopyFS(to, os.DirFS(from))
	} else {
		var data []byte
		if data, err = os.ReadFile(from); err == nil {
			err = os.WriteFile(to, data, fi.Mode().Perm())
		}
	}
	if err != nil {
		_ = os.RemoveAll(to) // the original is still complete
		return err
	}
	return os.RemoveAll(from)
}

func (m *Model) undoFileOperation() {
	f := m.fileUndo
	if f == nil {
		m.setStatus("No rename or delete to undo")
		return
	}
	m.fileUndo = nil
	if err := f(); err != nil {
		m.setError(err.Error())
		return
	}
	m.setStatus("Undone")
}

func (m *Model) newFolderIn(dir string) {
	m.openPrompt(&prompt{
		input: ui.Input{Prompt: "New folder in " + filepath.ToSlash(relPath(filepath.Dir(m.root), dir)) + "/: "},
		onSubmit: func(s string) {
			s = strings.TrimSpace(s)
			if s == "" {
				m.closePrompt()
				return
			}
			path := filepath.Join(dir, filepath.FromSlash(s))
			if _, err := os.Lstat(path); err == nil {
				m.setError(relPath(m.root, path) + " already exists")
				return
			}
			if err := os.MkdirAll(path, 0o755); err != nil {
				m.setError(err.Error())
				return
			}
			m.closePrompt()
			for p := filepath.Dir(path); within(m.root, p) && p != filepath.Dir(p); p = filepath.Dir(p) {
				m.tree.expanded[p] = true
			}
			m.refreshTree()
			m.selectInTree(path)
			m.setStatus("Created " + relPath(m.root, path))
		},
	})
}
