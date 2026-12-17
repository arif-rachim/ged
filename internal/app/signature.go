package app

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/view"
)

// Parameter info: the signature of the call being typed, above the line,
// with the current parameter highlighted.

type signature struct {
	doc        *Document
	label      string
	start, end int // current parameter, byte offsets in label
}

type lspSignatureMsg struct {
	seq      int
	doc      *Document
	help     *lsp.SignatureHelp
	err      error
	explicit bool
}

func (m *Model) closeSignature() {
	m.lsp.sig = nil
	m.lsp.sigSeq++
}

func (m *Model) showSignature() {
	d := m.doc()
	c := m.needPrimary(d, "parameter info")
	if c == nil {
		return
	}
	if !c.Has("signatureHelpProvider") {
		m.setStatus("The " + d.Lang.Name + " language server has no parameter info")
		return
	}
	m.requestSignature(c, true)
}

func (m *Model) requestSignature(c *lsp.Client, explicit bool) {
	d := m.doc()
	m.flushDoc(d)
	m.lsp.sigSeq++
	seq, u, pos := m.lsp.sigSeq, uri(d), m.cursorPosition(d, c)
	m.cmd(func() tea.Msg {
		ctx, cancel := m.requestCtx()
		defer cancel()
		h, err := c.SignatureHelp(ctx, u, pos)
		return lspSignatureMsg{seq: seq, doc: d, help: h, err: err, explicit: explicit}
	})
}

// signatureAfterKey opens the popup on "(" and "," and keeps it up to date
// while the cursor is inside the call.
func (m *Model) signatureAfterKey(typed string) {
	d := m.doc()
	c := m.primary(d)
	if c == nil || !c.Has("signatureHelpProvider") || d.blockSel() != nil {
		m.lsp.sig = nil
		return
	}
	if m.lsp.sig != nil || (typed != "" && slices.Contains(c.SignatureTriggers(), typed)) {
		m.requestSignature(c, false)
	}
}

func (m *Model) onSignature(msg lspSignatureMsg) {
	if msg.seq != m.lsp.sigSeq || msg.doc != m.doc() {
		return
	}
	m.lsp.sig = nil
	if label, s, e := msg.help.Active(); label != "" {
		m.lsp.sig = &signature{doc: msg.doc, label: label, start: s, end: e}
	} else if msg.explicit {
		if msg.err != nil {
			m.setError("parameter info: " + msg.err.Error())
		} else {
			m.setStatus("The cursor is not in a call")
		}
	}
}

// renderSignature draws the popup above the cursor line, or below it at the
// top of the screen.
func (m *Model) renderSignature(lines []string, cx, cy int) {
	s := m.lsp.sig
	if s == nil || cx < 0 || s.doc != m.doc() || len(m.lsp.hover) > 0 {
		return
	}
	th := m.theme
	flat := func(t string) string { return strings.NewReplacer("\n", " ", "\t", " ").Replace(t) }
	before, cur, after := flat(s.label[:s.start]), flat(s.label[s.start:s.end]), flat(s.label[s.end:])
	room := max(10, min(m.width-4, 100))
	// Cut the front when the current parameter would not fit.
	if over := view.StringWidth(before+cur) - (room - 4); over > 0 {
		r := []rune(before)
		before = "…" + string(r[min(len(r), over+1):])
	}
	w := min(room, view.StringWidth(before+cur+after))
	cell := func(t string, st view.Style, left int) (string, int) {
		n := min(left, view.StringWidth(t))
		return st.SGR() + view.Fit(t, n) + view.Reset, left - n
	}
	a, left := cell(before, th.Panel, w)
	b, left := cell(cur, th.PanelHit, left)
	c, left := cell(after, th.Panel, left)
	pad := th.Panel.SGR() + " " + view.Reset
	row := pad + a + b + c + th.Panel.SGR() + strings.Repeat(" ", left) + view.Reset + pad
	box := m.frame([]string{row}, w+2)
	box = append(box[:2], box[len(box)-1]) // one line needs no extra padding
	y := cy - len(box)
	if y < m.topRows() {
		if m.lsp.comp != nil {
			return // the suggestions are there
		}
		y = cy + 1
	}
	m.drawPopup(lines, box, max(0, min(cx-2, m.width-w-4)), y, w+4)
}
