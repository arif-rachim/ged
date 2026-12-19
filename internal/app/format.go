package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/diff"
	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/langs"
	"github.com/arif-rachim/ged/internal/langs/javascript"
	"github.com/arif-rachim/ged/internal/langs/kit"
	"github.com/arif-rachim/ged/internal/lsp"
)

// Reformat: the project's own formatter (Prettier, ruff, ...) when there is
// one, else the language server.

const formatTimeout = 15 * time.Second

type formattedMsg struct {
	doc     *Document
	version int
	text    string
	how     string // which tools ran
	err     error
	save    bool // save the file afterwards
}

// tool is a program that reads a file on stdin. Which ones a language uses
// is in internal/langs.
type tool = kit.Tool

// formatTool picks the formatter program for d; nil when there is none.
func (m *Model) formatTool(d *Document) *tool {
	server := false
	if d.Lang == lang.Go {
		server = m.primary(d) != nil
	}
	return langs.Formatter(kit.FormatContext{Project: m.projectView(), File: d.Abs, Lang: d.Lang, Server: server})
}

func (m *Model) eslintTool(d *Document) *tool {
	return javascript.ESLint(m.projectView(), d.Abs, d.Lang)
}

func runTool(ctx context.Context, t *tool, text string) (string, error) {
	cmd := exec.CommandContext(ctx, t.Args[0], t.Args[1:]...)
	cmd.Dir = t.Dir
	cmd.Stdin = strings.NewReader(text)
	cmd.WaitDelay = time.Second
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", errors.New(t.Name + " took too long")
	}
	if t.Name == "ESLint" {
		// It exits with 1 when problems remain; the answer is still good.
		var res []struct {
			Output *string `json:"output"`
		}
		if json.Unmarshal(out.Bytes(), &res) != nil || len(res) == 0 {
			if err == nil {
				return text, nil
			}
			return "", errors.New(t.Name + ": " + firstLine(strings.TrimSpace(errOut.String())))
		}
		if res[0].Output == nil {
			return text, nil
		}
		return *res[0].Output, nil
	}
	if err != nil {
		what := firstLine(strings.TrimSpace(errOut.String()))
		if what == "" {
			what = err.Error()
		}
		return "", errors.New(t.Name + ": " + what)
	}
	if out.Len() == 0 && strings.TrimSpace(text) != "" {
		return "", errors.New(t.Name + " returned nothing")
	}
	return strings.ReplaceAll(out.String(), "\r\n", "\n"), nil
}

// reformat formats the selection or the whole file.
func (m *Model) reformat() {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	if d.Buf.HasSelection() {
		c := m.primary(d)
		if c == nil || !c.Has("documentRangeFormattingProvider") {
			m.setStatus("Only the whole file can be reformatted here: clear the selection first")
			return
		}
		sel := d.Buf.Selection()
		m.flushDoc(d)
		pos := func(p buffer.Pos) lsp.Position {
			return lsp.Position{Line: p.Line, Character: lsp.ToLSPChar(d.Buf.Line(p.Line), p.Col, c.Encoding)}
		}
		m.runFormat(d, nil, c, &lsp.Range{Start: pos(sel.Start), End: pos(sel.End)}, false)
		return
	}
	t, c := m.formatTool(d), m.formatServer(d)
	if t == nil && c == nil {
		m.setStatus("No formatter for " + d.Lang.Name + langs.FormatHint(d.Lang))
		return
	}
	var ts []*tool
	if t != nil {
		ts, c = []*tool{t}, nil
	}
	m.setStatus("Reformatting…")
	m.runFormat(d, ts, c, nil, false)
}

// formatServer is the language server if it can format whole files.
func (m *Model) formatServer(d *Document) *lsp.Client {
	if c := m.primary(d); c != nil && c.Has("documentFormattingProvider") {
		return c
	}
	return nil
}

func (m *Model) fixWithEslint() {
	d := m.doc()
	if m.readOnlyGuard(d) {
		return
	}
	t := m.eslintTool(d)
	if t == nil {
		m.setStatus("ESLint is not installed in this project")
		return
	}
	m.setStatus("Running ESLint…")
	m.runFormat(d, []*tool{t}, nil, nil, false)
}

// saveActive is the save command. With format_on_save or eslint_on_save the
// file is cleaned up first; whatever goes wrong there, it is still saved.
func (m *Model) saveActive() error {
	d := m.doc()
	var ts []*tool
	var c *lsp.Client
	if !d.Untitled() && !d.ReadOnly && !d.Conflict {
		if m.cfg.EslintOnSave {
			if t := m.eslintTool(d); t != nil {
				ts = append(ts, t)
			}
		}
		if m.cfg.FormatOnSave {
			if t := m.formatTool(d); t != nil {
				ts = append(ts, t)
			} else {
				c = m.formatServer(d)
			}
		}
	}
	if len(ts) == 0 && c == nil {
		return m.saveDoc(d, false)
	}
	m.runFormat(d, ts, c, nil, true)
	return nil
}

func (m *Model) runFormat(d *Document, ts []*tool, c *lsp.Client, r *lsp.Range, save bool) {
	m.flushDoc(d)
	msg := formattedMsg{doc: d, version: d.Buf.Version(), save: save}
	text, u, indent := d.Buf.Text(), uri(d), d.Indent
	m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), formatTimeout)
		defer cancel()
		var how []string
		if c != nil { // first: its edits are for the text as it is now
			edits, err := c.Format(ctx, u, r, indent.TabWidth, !indent.UseTabs)
			if err == nil {
				text, err = lsp.ApplyEdits(text, edits, c.Encoding)
			}
			if err != nil {
				msg.err = err
				return msg
			}
			how = append(how, filepath.Base(c.Command[0]))
		}
		for _, t := range ts {
			out, err := runTool(ctx, t, text)
			if err != nil {
				msg.err = err
				return msg
			}
			text, how = out, append(how, t.Name)
		}
		msg.text, msg.how = text, strings.Join(how, " and ")
		return msg
	})
}

func (m *Model) onFormatted(msg formattedMsg) {
	d := msg.doc
	open := false
	for _, x := range m.docs {
		open = open || x == d
	}
	if !open {
		return
	}
	changed := false
	stale := d.Buf.Version() != msg.version
	if msg.err == nil && !stale {
		changed = setText(d.Buf, msg.text)
		d.WantCol = -1
	}
	if msg.save {
		if err := m.saveDoc(d, false); err != nil {
			m.setError(err.Error())
			return
		}
	}
	switch {
	case msg.err != nil && msg.save:
		m.setError("Saved without formatting. " + msg.err.Error())
	case msg.err != nil:
		m.setError(msg.err.Error())
	case msg.save:
	case stale:
		m.setStatus("The file changed while formatting. Try again.")
	case changed:
		m.setStatus("Reformatted with " + msg.how)
	default:
		m.setStatus("Already formatted (" + msg.how + ")")
	}
}

// setText changes b to text as one undo step, touching only the lines that
// differ so the cursor and the view stay where they are.
func setText(b *buffer.Buffer, text string) bool {
	old := b.Text()
	if old == text {
		return false
	}
	al, bl := strings.Split(old, "\n"), strings.Split(text, "\n")
	p := 0
	for p < len(al) && p < len(bl) && al[p] == bl[p] {
		p++
	}
	s := 0
	for s < len(al)-p && s < len(bl)-p && al[len(al)-1-s] == bl[len(bl)-1-s] {
		s++
	}
	am, bm := al[p:len(al)-s], bl[p:len(bl)-s]
	type hunk struct{ a0, a1, b0, b1 int } // line ranges in old and new
	var hunks []hunk
	if len(am)+len(bm) > 4000 { // the diff would take too much memory
		hunks = []hunk{{p, p + len(am), p, p + len(bm)}}
	} else {
		joined := func(l []string) string {
			if len(l) == 0 {
				return ""
			}
			return strings.Join(l, "\n") + "\n"
		}
		i, j, open := p, p, false
		for _, l := range diff.Lines(joined(am), joined(bm)) {
			if l.Op == diff.Equal {
				i, j, open = i+1, j+1, false
				continue
			}
			if !open {
				hunks, open = append(hunks, hunk{i, i, j, j}), true
			}
			h := &hunks[len(hunks)-1]
			if l.Op == diff.Delete {
				i++
				h.a1 = i
			} else {
				j++
				h.b1 = j
			}
		}
	}
	cur := b.Cursor
	var inside *hunk
	var edits []lsp.RuneEdit
	for k := len(hunks) - 1; k >= 0; k-- {
		h := hunks[k]
		if cur.Line >= h.a0 && cur.Line < h.a1 {
			inside = &hunks[k]
		}
		e := lsp.RuneEdit{StartLine: h.a0, EndLine: h.a1}
		nt := strings.Join(bl[h.b0:h.b1], "\n")
		switch {
		case h.a1 < len(al): // whole lines with their line breaks
			if h.b1 > h.b0 {
				nt += "\n"
			}
		case h.a0 > 0: // up to the end of the file
			e.StartLine, e.StartCol = h.a0-1, len([]rune(al[h.a0-1]))
			e.EndLine, e.EndCol = len(al)-1, len([]rune(al[len(al)-1]))
			if h.b1 > h.b0 {
				nt = "\n" + nt
			}
		default:
			e.EndLine, e.EndCol = len(al)-1, len([]rune(al[len(al)-1]))
		}
		e.NewText = nt
		edits = append(edits, e)
	}
	b.Anchor = b.Cursor
	applyRuneEdits(b, edits)
	if inside != nil {
		// Formatters mostly move white space: keep the cursor after the same
		// number of other characters.
		n := 0
		for l := inside.a0; l <= cur.Line; l++ {
			for c, r := range []rune(al[l]) {
				if (l < cur.Line || c < cur.Col) && !unicode.IsSpace(r) {
					n++
				}
			}
		}
		to := buffer.Pos{Line: inside.b0}
	find:
		for l := inside.b0; l < inside.b1; l++ {
			rs := []rune(bl[l])
			if n == 0 {
				for to = (buffer.Pos{Line: l}); to.Col < len(rs) && to.Col < cur.Col && unicode.IsSpace(rs[to.Col]); to.Col++ {
				}
				break
			}
			for c, r := range rs {
				if !unicode.IsSpace(r) {
					if n--; n == 0 {
						to = buffer.Pos{Line: l, Col: c + 1}
						break find
					}
				}
			}
			to = buffer.Pos{Line: l, Col: len(rs)}
		}
		b.SetCursor(b.Clamp(to), false)
	}
	return true
}
