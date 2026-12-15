// Package command holds the named, bindable editor commands.
package command

import (
	"fmt"
	"sort"
)

// Command is one user action. Run receives no arguments; commands that need
// input open a prompt themselves.
type Command struct {
	Name  string // stable id used in keybindings, e.g. "find-in-files"
	Title string // shown in the command palette
	Run   func() error
}

// Registry maps names to commands.
type Registry struct {
	cmds map[string]*Command
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{cmds: map[string]*Command{}} }

// Register adds a command, replacing any with the same name.
func (r *Registry) Register(name, title string, run func() error) {
	r.cmds[name] = &Command{Name: name, Title: title, Run: run}
}

// Get returns a command by name.
func (r *Registry) Get(name string) (*Command, bool) {
	c, ok := r.cmds[name]
	return c, ok
}

// Run executes a command by name.
func (r *Registry) Run(name string) error {
	c, ok := r.cmds[name]
	if !ok {
		return fmt.Errorf("unknown command %q", name)
	}
	return c.Run()
}

// All returns every command sorted by title.
func (r *Registry) All() []*Command {
	out := make([]*Command, 0, len(r.cmds))
	for _, c := range r.cmds {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out
}
