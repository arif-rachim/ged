package diff

import "testing"

func TestLines(t *testing.T) {
	got := Unified(Lines("a\nb\nc\nd\n", "a\nx\nc\nd\ne\n"))
	want := " a\n-b\n+x\n c\n d\n+e\n"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if Unified(Lines("", "x")) != "+x\n" {
		t.Fatal("insert into empty")
	}
	if Unified(Lines("x\ny", "")) != "-x\n-y\n" {
		t.Fatal("delete all")
	}
	if Unified(Lines("same\n", "same\n")) != " same\n" {
		t.Fatal("equal")
	}
}

func TestHunks(t *testing.T) {
	a := "1\n2\n3\n4\n5\n6\n7\n8\n9\n"
	b := "1\n2\n3\n4\nX\n6\n7\n8\n9\n"
	h := Hunks(Lines(a, b), 1)
	if Unified(h) != " 4\n-5\n+X\n 6\n" {
		t.Fatalf("%q", Unified(h))
	}
}
