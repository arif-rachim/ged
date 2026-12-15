package backup

import (
	"testing"
	"time"
)

func TestStore(t *testing.T) {
	s := New(t.TempDir())
	if e, err := s.Read("/x/a.go"); e != nil || err != nil {
		t.Fatal("expected no backup")
	}
	now := time.Now().Round(0)
	if err := s.Write(Entry{Path: "/x/a.go", Text: "hi", Line: 3, Col: 2, Time: now}); err != nil {
		t.Fatal(err)
	}
	e, err := s.Read("/x/a.go")
	if err != nil || e == nil || e.Text != "hi" || e.Line != 3 || !e.Time.Equal(now) {
		t.Fatalf("%+v %v", e, err)
	}
	if len(s.List()) != 1 {
		t.Fatal("list")
	}
	s.Delete("/x/a.go")
	if e, _ := s.Read("/x/a.go"); e != nil {
		t.Fatal("not deleted")
	}
}
