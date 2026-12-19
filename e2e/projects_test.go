//go:build !windows

package e2e

import (
	"path/filepath"
	"testing"
)

func TestOpenFolderAndRecentProjects(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.txt": "alpha\n"}, Args: []string{"a.txt"}})
	s.WaitFor("alpha")
	other := t.TempDir()
	if r, err := filepath.EvalSymlinks(other); err == nil {
		other = r
	}
	writeFile(t, filepath.Join(other, "b.txt"), "bravo\n")
	writeFile(t, filepath.Join(other, "go.mod"), "module b\n")

	s.Run("Open Folder")
	s.WaitFor("Enter open · Tab go into folder")
	s.Press("ctrl+u")
	s.Type(other + "/")
	s.WaitMatch(`this folder\s+go`)
	s.Press("enter")
	s.WaitFor("Opened " + other)
	s.WaitFor("b.txt")
	s.WaitGone("alpha")

	s.Run("Recent Projects")
	s.WaitFor(filepath.Base(s.Root))
	s.Press("enter")
	s.WaitFor("Opened " + s.Root)
	s.WaitFor("alpha") // its tab comes back
}

func TestFolderArgumentIsTheProject(t *testing.T) {
	s := Start(t, Options{NoRoot: true, Files: map[string]string{"app/main.go": "package main\n"}, Args: []string{"app"}})
	s.WaitMatch(`Project\s+app`)
	s.WaitFor("main.go")
}
