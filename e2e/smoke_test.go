//go:build !windows

package e2e

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/arif-rachim/ged/internal/app"
	"github.com/arif-rachim/ged/internal/config"
)

// Every command must be safe at any time: run them all, in a few kinds of
// files, and see that ged is still there and still edits.
func TestEveryCommandRuns(t *testing.T) {
	m := app.New(app.Options{Root: t.TempDir(), Config: config.Default()})
	var titles []string
	for name, title := range m.CommandTitles() {
		// These leave the editor or reach the network.
		if name != "quit" && name != "install-servers" {
			titles = append(titles, title)
		}
	}
	slices.Sort(titles)
	if len(titles) < 100 {
		t.Fatalf("only %d commands", len(titles))
	}
	for name, text := range map[string]string{
		"a.ts":    "function f(a) {\n  return [a, f(a)]\n}\n",
		"a.txt":   "",
		"a.xml":   "<a>\n<b></c>\n</a>",
		"bin.dat": "\x00\x01binary\xff",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{name: text}
			for k, v := range project {
				files[k] = v
			}
			s := Start(t, Options{Files: files, Args: []string{"main.go", name}, Env: []string{"EDITOR=true"}})
			s.WaitFor("Project:")
			for _, title := range titles {
				s.Press("esc", "esc")
				s.Press("alt+a")
				s.waitScreen("the palette before "+title, func(scr string) bool { return strings.Contains(scr, "[Actions]") })
				s.Paste(title)
				s.WaitFirstResult(title, title)
				s.Press("enter")
				time.Sleep(30 * time.Millisecond)
				if s.Exited() {
					t.Fatalf("ged stopped at %q: %v\n%s", title, s.waitErr, s.Screen())
				}
			}
			s.Press("esc", "esc")
			s.Press("ctrl+g")
			s.WaitFor("Go to line[:column]")
		})
	}
}
