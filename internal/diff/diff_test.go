package diff

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHunks(t *testing.T) {
	for _, c := range []struct{ a, b, want string }{
		{"", "", "[]"},
		{"", "a\n", "[{0 0 0 1}]"},
		{"a\n", "", "[{0 1 0 0}]"},
		{"a\nb\nc\n", "a\nx\nc\n", "[{1 2 1 2}]"},
		{"a\nb\nc\n", "a\nc\n", "[{1 2 1 1}]"},
		{"a\nc\n", "a\nb\nc\nd\n", "[{1 1 1 2} {2 2 3 4}]"},
		{"a", "a\n", "[{0 1 0 1}]"},
		{"{\n}\n{\n}\n", "{\n}\n{\nx\n}\n", "[{3 3 3 4}]"},
	} {
		if got := fmt.Sprint(Hunks(Lines(c.a), Lines(c.b))); got != c.want {
			t.Errorf("%q to %q is %s, want %s", c.a, c.b, got, c.want)
		}
	}
}

// Any choice of the hunks can be applied, and all of them make the other text.
func TestHunksApply(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		some := func() []string {
			out := make([]string, r.IntN(30))
			for i := range out {
				out[i] = string(rune('a'+r.IntN(1+r.IntN(20)))) + "\n"
			}
			return out
		}
		a, b := some(), some()
		hunks := Hunks(a, b)
		if got := Apply(a, b, hunks); got != strings.Join(b, "") {
			t.Fatalf("%q to %q gives %q by %v", a, b, got, hunks)
		}
		for i, h := range hunks {
			if i > 0 && (h.A <= hunks[i-1].AEnd || h.B <= hunks[i-1].BEnd) {
				t.Fatalf("%v follow each other", hunks)
			}
		}
		// With some of them applied, the rest are what is left to do.
		var some1 []Hunk
		for _, h := range hunks {
			if r.IntN(2) == 0 {
				some1 = append(some1, h)
			}
		}
		half := Lines(Apply(a, b, some1))
		if got := Apply(half, b, Hunks(half, b)); got != strings.Join(b, "") {
			t.Fatalf("with some of %v it ends as %q", hunks, got)
		}
	}
}

// Every line but one is there twice here, and each that is taken out leaves one more that is there
// once. All the rest would be gone through again for each of them.
func TestHunksOfChain(t *testing.T) {
	for _, n := range []int{500, 20_000} {
		var a, b []string
		for i := range n {
			a = append(a, fmt.Sprintf("%d\n", i+1), fmt.Sprintf("%d\n", i))
			b = append(b, fmt.Sprintf("new %d\n", i), fmt.Sprintf("%d\n", i))
		}
		began := time.Now()
		hunks := Hunks(a, b)
		if took := time.Since(began); took > 5*time.Second {
			t.Errorf("%d lines take %v", 2*n, took)
		}
		if n == 500 && len(hunks) != n {
			t.Errorf("there are %d hunks for %d lines that are others", len(hunks), n)
		}
		if Apply(a, b, hunks) != strings.Join(b, "") {
			t.Errorf("the hunks for %d lines do not make the other text", 2*n)
		}
	}
}

func BenchmarkHunks(b *testing.B) {
	var old []string
	for i := range 50_000 {
		old = append(old, fmt.Sprintf("line %d\n", i%40_000))
	}
	for name, change := range map[string]func([]string) []string{
		"few": func(s []string) []string { s[100] = "x\n"; return slices.Insert(s, 40_000, "y\n") },
		"all": func(s []string) []string {
			for i := range s {
				s[i] = "\t" + s[i]
			}
			return s
		},
		"same lines": func(s []string) []string {
			for i := range s {
				s[i] = []string{"a\n", "b\n", "c\n"}[i*i%7%3]
			}
			return s
		},
	} {
		now := change(slices.Clone(old))
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				Hunks(old, now)
			}
		})
	}
}
