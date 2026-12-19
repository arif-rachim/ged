package app

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/bundle"
	"github.com/arif-rachim/ged/internal/config"
	"github.com/arif-rachim/ged/internal/lsp"
	"github.com/arif-rachim/ged/internal/symbols"
	"github.com/arif-rachim/ged/internal/ui"
)

const (
	installTimeout = 10 * time.Minute
	// askGuard is how long the install question ignores keys: it opens by
	// itself, so a key typed just then was meant for the text.
	askGuard = 500 * time.Millisecond
)

// serverNames are the languages shown for each server.
var serverNames = map[string]string{
	"typescript": "JavaScript / TypeScript", "python": "Python", "json": "JSON", "css": "CSS", "html": "HTML", "yaml": "YAML",
	"go": "Go", "bash": "Bash", "markdown": "Markdown", "tailwind": "Tailwind CSS",
}

func serverName(name string) string {
	if n := serverNames[name]; n != "" {
		return n
	}
	return name
}

type installState struct {
	running map[string]bool
	asked   map[string]bool // asked in this session
	ctx     context.Context
	cancel  context.CancelFunc
}

type installedMsg struct {
	name string
	err  error
}

func newInstallState() installState {
	ctx, cancel := context.WithCancel(context.Background())
	return installState{running: map[string]bool{}, asked: map[string]bool{}, ctx: ctx, cancel: cancel}
}

// askInstall offers to install the missing server of the active file, once
// per session. It waits while another popup is open.
func (m *Model) askInstall() {
	if !m.cfg.InstallPrompt || m.prompt != nil || m.picker != nil || m.menu.open {
		return
	}
	d := m.doc()
	if d.Untitled() || len(m.lsp.failures) == 0 {
		return
	}
	name := d.Lang.Server
	s := m.lsp.specs[name]
	in := &m.lsp.install
	if s == nil || m.lsp.failures[name] == "" || in.asked[name] || in.running[name] {
		return
	}
	in.asked[name] = true
	if _, found := s.Resolve(); found || !s.CanInstall() || installDeclined(name) {
		return
	}
	m.ask("Install "+serverName(name)+" language server ("+s.InstallTool()+")? [Y]es  [N]ot now  ne[V]er ask",
		map[string]func(){
			"y": func() { m.installServer(name) },
			"n": func() { m.setStatus("Later: Code menu > Install language servers") },
			"v": func() {
				if err := declineInstall(name); err != nil {
					m.setError(err.Error())
					return
				}
				m.setStatus("Will not ask again. Later: Code menu > Install language servers")
			},
		})
	answer, opened := m.prompt.onKey, m.now()
	m.prompt.onKey = func(key string) bool {
		if m.now().Sub(opened) < askGuard {
			return true
		}
		return answer(key)
	}
}

func declinedPath() string { return filepath.Join(config.StateDir(), "declined-servers") }

func installDeclined(name string) bool {
	data, _ := os.ReadFile(declinedPath())
	for _, l := range strings.Fields(string(data)) {
		if l == name {
			return true
		}
	}
	return false
}

func declineInstall(name string) error {
	if err := os.MkdirAll(config.StateDir(), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(declinedPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(name + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func (m *Model) installServer(name string) {
	s, in := m.lsp.specs[name], &m.lsp.install
	if s == nil || in.running[name] {
		return
	}
	in.running[name] = true
	m.setStatus("Installing the " + serverName(name) + " language server… you can keep working")
	m.cmd(func() tea.Msg {
		ctx, cancel := context.WithTimeout(in.ctx, installTimeout)
		defer cancel()
		return installedMsg{name: name, err: s.InstallServer(ctx)}
	})
}

func (m *Model) onInstalled(msg installedMsg) {
	delete(m.lsp.install.running, msg.name)
	if msg.err != nil {
		m.setError("Could not install the " + serverName(msg.name) + " language server: " + msg.err.Error())
		return
	}
	delete(m.lsp.failures, msg.name)
	delete(m.lsp.hinted, "fail:"+msg.name)
	if s := m.lsp.specs[msg.name]; s != nil {
		s.Installed()
	}
	m.setStatus("Installed the " + serverName(msg.name) + " language server")
	if m.lsp.mgr == nil {
		return
	}
	m.lsp.mgr.Forget(msg.name)
	for _, d := range m.docs {
		m.lspDidOpen(d)
	}
}

// showServers lists the language servers; Enter installs or updates one.
func (m *Model) showServers() {
	var names []string
	for n := range m.lsp.specs {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		return strings.ToLower(serverName(names[i])) < strings.ToLower(serverName(names[j]))
	})
	state := map[string]string{}
	for _, n := range names {
		state[n] = m.serverState(m.lsp.specs[n])
	}
	p := &picker{title: "Language servers"}
	p.input.Prompt = "› "
	p.query = func(q string, _ int) {
		var items []ui.Item
		for _, n := range names {
			r := symbols.Match(strings.TrimSpace(q), serverName(n))
			if strings.TrimSpace(q) != "" && r.Tier == symbols.TierNone {
				continue
			}
			items = append(items, ui.Item{Label: serverName(n), Hits: r.Positions, Right: state[n], Data: n})
		}
		p.list.SetItems(items)
	}
	p.accept = func(it *ui.Item, _ bool) {
		name, _ := it.Data.(string)
		s := m.lsp.specs[name]
		if s == nil {
			return
		}
		cmd, found := s.Resolve()
		switch {
		case found && bundle.Owns(cmd[0]):
			m.setStatus(serverName(name) + " comes with this ged; a new ged release updates it")
		case found && !s.Managed():
			m.setStatus(serverName(name) + " uses " + cmd[0] + "; update it the way it was installed")
		case !s.CanInstall() && s.Needs() != "":
			m.setError("ged needs " + s.Needs() + " to install this server")
		case !s.CanInstall():
			m.setError("Install it by hand: " + s.Install)
		default:
			m.installServer(name)
		}
	}
	m.openPicker(p)
}

func (m *Model) serverState(s *lsp.Spec) string {
	cmd, found := s.Resolve()
	switch {
	case m.lsp.install.running[s.Name]:
		return "installing…"
	case s.Managed():
		return "installed by ged, Enter updates"
	case found && bundle.Owns(cmd[0]):
		return "bundled with ged"
	case found:
		return "installed"
	case s.CanInstall():
		return "Enter installs with " + s.InstallTool()
	case s.Needs() != "":
		return "needs " + s.Needs()
	}
	return "install by hand"
}
