package diff

import (
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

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

// Applying a diff must give b back, whatever was trimmed or given up on.
func TestLinesRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	text := func(n, kinds int) string {
		var sb strings.Builder
		for range n {
			sb.WriteString(strconv.Itoa(rng.Intn(kinds)) + "\n")
		}
		return sb.String()
	}
	check := func(a, b string) {
		t.Helper()
		al, bl := splitLines(a), splitLines(b)
		i, j := 0, 0
		for _, l := range Lines(a, b) {
			if l.Op != Insert {
				if i++; l.A != i || al[i-1] != l.Text {
					t.Fatalf("%+v at a:%d", l, i)
				}
			}
			if l.Op != Delete {
				if j++; l.B != j || bl[j-1] != l.Text {
					t.Fatalf("%+v at b:%d", l, j)
				}
			}
		}
		if i != len(al) || j != len(bl) {
			t.Fatalf("incomplete: %d/%d %d/%d", i, len(al), j, len(bl))
		}
	}
	for range 2000 {
		check(text(rng.Intn(12), 4), text(rng.Intn(12), 4))
	}
	check(text(5000, 1<<30), text(5000, 1<<30))
}
