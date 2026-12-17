package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/symbols"
	"github.com/arif-rachim/ged/internal/ui"
)

// newFileType is one entry of the "New file" list. ext is added to names
// that do not already say what they are; "" never adds one.
type newFileType struct{ name, ext string }

var newFileTypes = []newFileType{
	{"JavaScript", ".js"},
	{"JSX", ".jsx"},
	{"TypeScript", ".ts"},
	{"TSX", ".tsx"},
	{"Python", ".py"},
	{"Go", ".go"},
	{"HTML", ".html"},
	{"CSS", ".css"},
	{"SCSS", ".scss"},
	{"JSON", ".json"},
	{"JSONC", ".jsonc"},
	{"YAML", ".yaml"},
	{"XML", ".xml"},
	{"Markdown", ".md"},
	{"Bash", ".sh"},
	{"Env", ".env"},
	{"Text", ".txt"},
	{"Other (type the full name)", ""},
}

// fileName adds the type's extension unless the name already has one ged
// knows: "app" and "app.test" become ".ts" files, "app.js" stays.
func (t newFileType) fileName(name string) string {
	if lang.Detect(name, "") != lang.Text || strings.EqualFold(filepath.Ext(name), t.ext) {
		return name
	}
	return name + t.ext
}

// newFileDir is the folder new files go to: the one selected in the project
// tree when the tree has focus, else the folder of the active file.
func (m *Model) newFileDir() string {
	if t := m.tree; t.open && t.focused && t.sel >= 0 && t.sel < len(t.rows) {
		if r := t.rows[t.sel]; r.dir {
			return r.path
		}
		return filepath.Dir(t.rows[t.sel].path)
	}
	if d := m.doc(); !d.Untitled() && !filepath.IsAbs(d.Path) {
		return filepath.Dir(d.Abs)
	}
	return m.root
}

func (m *Model) newFile() { m.newFileIn(m.newFileDir()) }

// newFileIn asks for a file type, then a name, and creates the file in dir.
func (m *Model) newFileIn(dir string) {
	p := &picker{title: "New file"}
	p.input.Prompt = "› "
	p.query = func(q string, _ int) {
		q = strings.TrimSpace(q)
		var items []ui.Item
		for _, t := range newFileTypes {
			r := symbols.Match(q, t.name)
			if q != "" && r.Tier == symbols.TierNone && (t.ext == "" || !strings.HasPrefix(t.ext, "."+strings.ToLower(strings.TrimPrefix(q, ".")))) {
				continue
			}
			items = append(items, ui.Item{Label: t.name, Hits: r.Positions, Right: t.ext, Data: t})
		}
		p.list.SetItems(items)
	}
	p.accept = func(it *ui.Item, _ bool) {
		if t, ok := it.Data.(newFileType); ok {
			m.newFilePrompt(dir, t)
		}
	}
	m.openPicker(p)
}

func (m *Model) newFilePrompt(dir string, t newFileType) {
	where := relPath(m.root, dir)
	if where == "." {
		where = filepath.Base(m.root)
	}
	label := "New file"
	if t.ext != "" {
		label = "New " + t.name + " file"
	}
	in := ui.Input{Prompt: label + " in " + filepath.ToSlash(where) + "/: "}
	if t.ext == ".env" {
		in.Set(".env") // the usual name is the extension itself
	}
	m.openPrompt(&prompt{
		input: in,
		onSubmit: func(s string) {
			s = strings.TrimSpace(s)
			if s == "" {
				m.closePrompt()
				return
			}
			if base := filepath.Base(s); os.IsPathSeparator(s[len(s)-1]) || base == "." || base == ".." {
				m.setError("Type a file name after the folder")
				return
			}
			path := t.fileName(s)
			if !filepath.IsAbs(path) {
				path = filepath.Join(dir, path)
			}
			// The prompt stays open on errors so the name can be corrected.
			if err := createFile(path); errors.Is(err, fs.ErrExist) {
				m.setError(relPath(m.root, path) + " already exists")
				return
			} else if err != nil {
				m.setError(err.Error())
				return
			}
			m.closePrompt()
			m.showNewFile(path)
		},
	})
}

// createFile makes an empty file and its missing folders. It never touches
// a file that exists.
func createFile(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}

// showNewFile opens a file that was just created and selects it in the tree.
func (m *Model) showNewFile(path string) {
	m.indexFile(path)
	m.refreshTree()
	m.tree.focused = false
	if m.panel != nil {
		m.panel.focused = false
	}
	m.focus = focusEditor
	if d := m.openAt(path, 0, 0, true); d == nil {
		return
	}
	if m.tree.open {
		m.revealInTree(false)
	}
	m.setStatus("Created " + relPath(m.root, path))
}
