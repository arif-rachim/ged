package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/fileio"
	"github.com/arif-rachim/ged/internal/highlight"
	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/view"
)

// bannerKind says which question a document's banner asks.
type bannerKind int

const (
	bannerNone     bannerKind = iota
	bannerExternal            // file changed on disk while the buffer is dirty
	bannerBackup              // a newer crash-recovery backup exists
)

// Document is one open file.
type Document struct {
	Path       string // as shown (relative to the project root when possible)
	Abs        string // absolute path; empty for untitled buffers
	Buf        *buffer.Buffer
	Lang       *lang.Language
	Indent     lang.Indent
	View       view.Viewport
	WantCol    int // preferred visual column for up/down; -1 = none
	ReadOnly   bool
	block      *blockSel  // column selection; read it through blockSel()
	caretState caretState // more cursors; read them through carets()
	snippet    *snippetState
	bracket    bracketState
	selSteps   []selStep // for shrinking the selection again
	blame      *blameState
	folds      foldState
	runMarks   runMarks

	stickyLines stickyState // cache of sticky()

	// Disk is what we believe is on disk (set on load and save).
	Disk fileio.Fingerprint
	// Conflict: the user chose "keep mine" after an external change.
	Conflict bool
	// Deleted: the file disappeared from disk.
	Deleted bool
	Banner  bannerKind
	// backupText holds the content offered by the backup banner.
	backupText   string
	backupCursor buffer.Pos

	hl          highlight.Highlighter
	spans       [][]highlight.Span
	spanVersion int
	hlRunning   bool

	insight    insight
	uses       useCounts
	rainbow    rainbow
	colors     bool // show samples of colours
	colorCache colorCache
	renaming   *inplaceRename // while a symbol is renamed in the text

	// lspVersion is the version last sent to language servers.
	lspVersion int
}

// Name is the short tab label.
func (d *Document) Name() string {
	if d.Abs == "" {
		return "untitled"
	}
	return filepath.Base(d.Path)
}

// Untitled reports whether the buffer has no file.
func (d *Document) Untitled() bool { return d.Abs == "" }

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// openDocument loads path. A missing file opens as an empty buffer that is
// created on first save.
func openDocument(root, path string) (*Document, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(abs)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if fi, err := os.Stat(abs); err == nil && fi.IsDir() {
		return nil, errors.New(path + " is a directory")
	}
	text := string(data)
	d := &Document{Abs: abs, Path: relPath(root, abs), Buf: buffer.New(text), WantCol: -1}
	d.Disk = fileio.Of(abs, data)
	d.ReadOnly = fileio.IsReadOnly(abs)
	d.setLanguage(lang.Detect(abs, firstLine(text)))
	return d, nil
}

func newUntitled() *Document {
	d := &Document{Buf: buffer.New(""), WantCol: -1}
	d.setLanguage(lang.Text)
	return d
}

func (d *Document) setLanguage(l *lang.Language) {
	d.Lang = l
	n := d.Buf.LineCount()
	if n > 2000 {
		n = 2000
	}
	lines := make([]string, n)
	for i := range lines {
		lines[i] = d.Buf.LineString(i)
	}
	d.Indent = lang.DetectIndent(l, lines)
	d.hl = highlight.New(l.Lexer)
	d.spans = nil
	d.spanVersion = -1
}

func relPath(root, abs string) string {
	if root == "" {
		return abs
	}
	if r, err := filepath.Rel(root, abs); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return abs
}
