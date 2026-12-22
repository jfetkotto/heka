package edit

import (
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/text"
)

// longHistory returns one of n changes, each to that many places.
func longHistory(t testing.TB, n, places int) *History {
	t.Helper()
	old := text.New(strings.Repeat("some line\n", places))
	var all []Change
	for i := range places {
		all = append(all, Change{From: i * 10, To: i*10 + 1, Text: "x"})
	}
	c, err := NewChangeSet(old.Len(), all...)
	if err != nil {
		t.Fatal(err)
	}
	h, sel := &History{}, Select(0, Point(old.Len())) // the end takes the longest to map
	for range n {
		h.Record(time.Unix(0, 0), old, c, sel, sel)
		h.Checkpoint()
	}
	return h
}

func TestChangedGivesUp(t *testing.T) {
	for _, c := range []struct {
		n, places int
		all       bool
	}{{100, 1, true}, {1000, 1, true}, {1000, 1000, false}} {
		n := 0
		all := longHistory(t, c.n, c.places).Changed(func(int, bool) bool { n++; return true })
		if all != c.all || (n == c.n) != c.all || n < 100 {
			t.Errorf("of %d changes to %d places it finds %d, all: %v", c.n, c.places, n, all)
		}
	}
	if !longHistory(t, 1000, 1000).Changed(func(int, bool) bool { return false }) {
		t.Error("it gave up, though it was told to stop")
	}
}

func BenchmarkChanged(b *testing.B) {
	for _, c := range []struct {
		name      string
		n, places int
	}{{"small", 10000, 1}, {"large", 1000, 1000}} {
		b.Run(c.name, func(b *testing.B) {
			h := longHistory(b, c.n, c.places)
			for b.Loop() {
				h.Changed(func(int, bool) bool { return true })
			}
		})
	}
}
