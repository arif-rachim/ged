package e2e

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRenameDeleteInTree(t *testing.T) {
	s := Start(t, Options{Files: map[string]string{"a.txt": "a\n", "b.txt": "b\n"}, Args: []string{"a.txt"}})
	s.WaitCursor(1, 1)
	s.Press("alt+1")
	s.WaitFor("Enter open")
	s.Press("f2")
	s.WaitFor("Rename or move a.txt")
	s.Press("end")
	s.Type("2\n")
	s.WaitFor("Renamed to a.txt2")
	s.WaitFile("a.txt2", "a\n")
	s.Press("delete")
	s.WaitFor("Delete a.txt2?")
	s.Type("y")
	s.WaitFor("Deleted a.txt2")
	if _, err := os.Stat(filepath.Join(s.Root, "a.txt2")); err == nil {
		t.Fatal("still there")
	}
	s.Press("ctrl+z")
	s.WaitFor("Undone")
	s.WaitFile("a.txt2", "a\n")
}
