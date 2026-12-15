package command

import "testing"

func TestRegistry(t *testing.T) {
	r := NewRegistry()
	ran := false
	r.Register("save", "Save", func() error { ran = true; return nil })
	r.Register("quit", "Quit", func() error { return nil })
	if err := r.Run("save"); err != nil || !ran {
		t.Fatal("save did not run")
	}
	if err := r.Run("nope"); err == nil {
		t.Fatal("expected error")
	}
	all := r.All()
	if len(all) != 2 || all[0].Name != "quit" {
		t.Fatalf("All = %v", all)
	}
}
