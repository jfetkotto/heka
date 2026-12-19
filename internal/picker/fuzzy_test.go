package picker

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestFilter(t *testing.T) {
	for _, c := range []struct {
		pattern     string
		items, want string
	}{
		{"", "b a", "b a"},
		{"main", "cmd/main_test.go main.go lib/domain.go", "main.go cmd/main_test.go lib/domain.go"},
		{"mg", "xmxg main.go", "main.go xmxg"},
		{"fp", "foo_pkg.sv fopen.sv", "foo_pkg.sv fopen.sv"},
		{"fP", "foo_pkg.sv fooPkg.sv", "fooPkg.sv"},
		{"edit", "internal/edit/range.go internal/editor/edit.go", "internal/editor/edit.go internal/edit/range.go"},
		{"edit/ra", "internal/edit/range.go internal/editor/edit.go", "internal/edit/range.go"},
		{"go edit", "edit/a.go edit/b.c go/edit", "go/edit edit/a.go"},
		{"'ain", "a_i_n.go main.go", "main.go"},
		{"^src", "lib/src src/a", "src/a"},
		{".go$", "a.go.txt a.go", "a.go"},
		{"a !test", "a_test.go a.go", "a.go"},
		{"! ' ^", "a b", "a b"},
		{"$", "a b$", "b$"},
		{"é", "cafe café", "café"},
		{"zz", "a b", ""},
		{"abcabc", "abc", ""},
	} {
		items := strings.Fields(c.items)
		var got []string
		for _, i := range Filter(items, Parse(c.pattern)) {
			got = append(got, items[i])
		}
		if !slices.Equal(got, strings.Fields(c.want)) {
			t.Errorf("%q in %q gives %q, want %q", c.pattern, c.items, got, c.want)
		}
	}
}

// mark returns the item with brackets around where the pattern fits.
func mark(s string, places []int) string {
	var sb strings.Builder
	for i := range len(s) {
		if slices.Contains(places, i) {
			sb.WriteString("[" + s[i:i+1] + "]")
		} else {
			sb.WriteByte(s[i])
		}
	}
	return strings.ReplaceAll(sb.String(), "][", "")
}

func TestPlaces(t *testing.T) {
	for _, c := range [][3]string{
		{"main", "cmd/main.go", "cmd/[main].go"},
		{"fp", "foo_pkg.sv", "[f]oo_[p]kg.sv"},
		{"cmg", "cmd/main.go", "[c]md/[m]ain.[g]o"},
		{"go main", "cmd/main.go", "cmd/[main].[go]"},
		{"aab", "a_a_xaab", "a_a_x[aab]"},
		{"'d/m", "cmd/main.go", "cm[d/m]ain.go"},
		{"x", "abc", "abc"},
	} {
		if got := mark(c[1], Parse(c[0]).Places(c[1])); got != c[2] {
			t.Errorf("%q fits %q as %s, want %s", c[0], c[1], got, c[2])
		}
	}
}

// The places have to be those that the score is for.
func FuzzPlaces(f *testing.F) {
	f.Add("abc", "a/b_cabC")
	f.Add("'a !b ^c d$", "cad")
	f.Add("é x", "xé/éx")
	f.Fuzz(func(t *testing.T, pattern, s string) {
		if len(pattern) > 12 || len(s) > 60 {
			t.Skip()
		}
		p := Parse(pattern)
		var m matcher
		_, ok := m.item(p, s, nil)
		places := p.Places(s)
		if !ok {
			if places != nil {
				t.Fatalf("places %v without a fit", places)
			}
			return
		}
		for _, w := range p.words {
			if w.not {
				continue
			}
			var one []int
			score, ok := m.score(&w, s, &one)
			if !ok || len(one) != len(w.text) {
				t.Fatalf("%q fits %q on %v", w.text, s, one)
			}
			slices.Sort(one)
			if w.together {
				continue
			}
			// Work the score out from the places.
			want := 0
			for k, i := range one {
				if !w.same(w.text[k], s[i]) {
					t.Fatalf("%q fits %q on %v", w.text, s, one)
				}
				v := place(s, i)
				switch {
				case k > 0 && one[k-1] == i-1:
					v = max(v, adjacent)
				case k > 0:
					v -= gapStart + (i-one[k-1]-2)*gapFurther
				}
				want += fits + v
			}
			if want != score {
				t.Fatalf("%q fits %q on %v, which is worth %d, not %d", w.text, s, one, want, score)
			}
		}
	})
}

func BenchmarkFilter(b *testing.B) {
	var items []string
	for i := range 100_000 {
		items = append(items, fmt.Sprintf("hw/ip/block_%d/rtl/block_core_%d_pkg.sv", i%300, i))
	}
	for _, p := range []string{"b", "block", "rtlcore9pkg"} {
		b.Run(p, func(b *testing.B) {
			for b.Loop() {
				Filter(items, Parse(p))
			}
		})
	}
}
