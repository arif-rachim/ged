package app

import (
	"reflect"

	tea "charm.land/bubbletea/v2"
)

// Window is the program's model: it holds the Model of the open project and
// replaces it with a fresh one when another folder is opened.
//
// Every message a Model produces (results of its commands and messages its
// goroutines send) is stamped with the generation of that Model, so what
// the previous project still had in flight is dropped instead of reaching
// the next one.
type Window struct {
	m    *Model
	gen  int
	send func(tea.Msg)
}

// stampedMsg is a message from the Model of generation gen.
type stampedMsg struct {
	gen int
	msg tea.Msg
}

var appPkg = reflect.TypeOf(stampedMsg{}).PkgPath()

// NewWindow creates the window with a Model for opts.
func NewWindow(opts Options) *Window { return &Window{m: New(opts)} }

// Model is the Model of the open project.
func (w *Window) Model() *Model { return w.m }

// SetSender gives the window tea.Program.Send and starts the services.
func (w *Window) SetSender(send func(tea.Msg)) {
	w.send = send
	w.m.SetSender(w.sender(w.gen))
	if w.m.services {
		w.m.noteProject()
	}
}

func (w *Window) sender(gen int) func(tea.Msg) {
	return func(msg tea.Msg) { w.send(stampedMsg{gen, msg}) }
}

// Init implements tea.Model.
func (w *Window) Init() tea.Cmd { return w.stamp(w.gen, w.m.Init()) }

// View implements tea.Model.
func (w *Window) View() tea.View { return w.m.View() }

// Update implements tea.Model.
func (w *Window) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if s, ok := msg.(stampedMsg); ok {
		switch inner := s.msg.(type) {
		case nil:
			return w, nil
		case tea.BatchMsg:
			cmds := make([]tea.Cmd, len(inner))
			for i, c := range inner {
				cmds[i] = w.stamp(s.gen, c)
			}
			return w, tea.Batch(cmds...)
		}
		if !fromApp(s.msg) {
			// Bubble Tea's own messages (quit, window title...) go back
			// to the program unstamped.
			return w, func() tea.Msg { return s.msg }
		}
		if s.gen != w.gen {
			return w, nil // from the project that was left
		}
		msg = s.msg
	}
	_, cmd := w.m.Update(msg)
	cmd = w.stamp(w.gen, cmd)
	if w.m.nextRoot != "" && !w.m.quit {
		cmd = tea.Batch(cmd, w.next())
	}
	return w, cmd
}

// next replaces the Model (already shut down) with one for nextRoot.
func (w *Window) next() tea.Cmd {
	old := w.m
	n := New(Options{Root: old.nextRoot, Config: old.cfg, NoServices: !old.services, Clipboard: old.clip.sys, Now: old.now})
	n.syncCmds = old.syncCmds
	n.width, n.height = old.width, old.height
	n.kitty, n.kittyKnown = old.kitty, old.kittyKnown
	n.clipboard, n.blockClip, n.ownClip = old.clipboard, old.blockClip, old.ownClip
	n.clip.last, n.clip.silent = old.clip.last, old.clip.silent
	w.gen++
	w.m = n
	if w.send != nil {
		n.SetSender(w.sender(w.gen))
	}
	if n.services {
		n.noteProject()
	}
	if n.status == "" {
		n.setStatus("Opened " + tildePath(n.root))
	}
	return w.stamp(w.gen, n.Init())
}

// stamp makes c's message carry generation gen.
func (w *Window) stamp(gen int, c tea.Cmd) tea.Cmd {
	if c == nil {
		return nil
	}
	return func() tea.Msg { return stampedMsg{gen, c()} }
}

func fromApp(msg tea.Msg) bool {
	t := reflect.TypeOf(msg)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.PkgPath() == appPkg
}
