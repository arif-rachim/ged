package lsp

import (
	"context"
	"io"
	"sync"
	"time"
)

type serverKey struct{ name, root string }

// Manager runs one server process per (server, root), starting each the
// first time a file it serves is opened.
type Manager struct {
	Specs map[string]*Spec
	// Notify receives server notifications (from reader goroutines).
	Notify func(Notification)
	// ApplyEdit makes a change a server asks for.
	ApplyEdit func(c *Client, label string, we WorkspaceEdit) bool
	// Ready is called (from a goroutine) when a server finished initialize.
	Ready func(*Client)
	// Failed is called when a server is missing, fails to start or exits.
	Failed func(name, root, msg string)
	Stderr io.Writer

	mu       sync.Mutex
	clients  map[serverKey]*Client
	starting map[serverKey]bool
	dead     map[serverKey]bool
	closed   bool
}

// NewManager returns a manager for specs.
func NewManager(specs map[string]*Spec) *Manager {
	return &Manager{Specs: specs, clients: map[serverKey]*Client{}, starting: map[serverKey]bool{}, dead: map[serverKey]bool{}, Stderr: io.Discard}
}

// Get returns the running client for (name, root), or nil.
func (m *Manager) Get(name, root string) *Client {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.clients[serverKey{name, root}]
}

// Ensure returns the running client for (name, root); when none runs it
// starts one in the background and returns nil.
func (m *Manager) Ensure(name, root string) *Client {
	k := serverKey{name, root}
	m.mu.Lock()
	if c := m.clients[k]; c != nil {
		m.mu.Unlock()
		return c
	}
	if m.starting[k] || m.dead[k] || m.closed {
		m.mu.Unlock()
		return nil
	}
	spec := m.Specs[name]
	if spec == nil {
		m.mu.Unlock()
		return nil
	}
	cmd, ok := spec.Resolve()
	if !ok {
		m.dead[k] = true
		m.mu.Unlock()
		if m.Failed != nil {
			// Ensure runs on the UI goroutine (even before the program
			// starts), and Failed usually sends a message to it: call it
			// in the background so that send cannot deadlock.
			go m.Failed(name, root, "not installed: "+spec.Install)
		}
		return nil
	}
	m.starting[k] = true
	m.mu.Unlock()
	go m.start(k, spec, cmd)
	return nil
}

func (m *Manager) start(k serverKey, spec *Spec, cmd []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c, err := Start(ctx, StartOptions{
		Name: spec.Name, Command: cmd, Root: k.root, InitOptions: spec.InitOptionsAt(k.root, cmd), OnlyActions: spec.OnlyActions,
		Settings: spec.SettingsAt(k.root), Notify: m.Notify, ApplyEdit: m.ApplyEdit, Stderr: m.Stderr,
	})
	m.mu.Lock()
	delete(m.starting, k)
	if err != nil || m.closed {
		m.dead[k] = true
		m.mu.Unlock()
		if c != nil {
			c.Kill()
		}
		if err != nil && m.Failed != nil {
			m.Failed(k.name, k.root, err.Error())
		}
		return
	}
	m.clients[k] = c
	m.mu.Unlock()
	if m.Ready != nil {
		m.Ready(c)
	}
	go func() {
		<-c.Done()
		m.mu.Lock()
		stillOurs := m.clients[k] == c
		if stillOurs {
			delete(m.clients, k)
			m.dead[k] = true
		}
		closed := m.closed
		m.mu.Unlock()
		if stillOurs && !closed && m.Failed != nil {
			m.Failed(k.name, k.root, "server exited")
		}
	}()
}

// Clients returns all running clients.
func (m *Manager) Clients() []*Client {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Client, 0, len(m.clients))
	for _, c := range m.clients {
		out = append(out, c)
	}
	return out
}

// Starting reports how many servers are still initializing.
func (m *Manager) Starting() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.starting)
}

// Forget lets a server that was missing or failed be started again.
func (m *Manager) Forget(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k := range m.dead {
		if k.name == name {
			delete(m.dead, k)
		}
	}
}

// Restart shuts every server down and forgets failures so they start again.
func (m *Manager) Restart() {
	m.mu.Lock()
	clients := m.clients
	m.clients = map[serverKey]*Client{}
	m.dead = map[serverKey]bool{}
	m.mu.Unlock()
	shutdownAll(clients)
}

// Shutdown stops every server cleanly (shutdown + exit).
func (m *Manager) Shutdown() {
	m.mu.Lock()
	m.closed = true
	clients := m.clients
	m.clients = map[serverKey]*Client{}
	m.mu.Unlock()
	shutdownAll(clients)
}

func shutdownAll(clients map[serverKey]*Client) {
	var wg sync.WaitGroup
	for _, c := range clients {
		wg.Add(1)
		go func(c *Client) { defer wg.Done(); c.Shutdown() }(c)
	}
	wg.Wait()
}
