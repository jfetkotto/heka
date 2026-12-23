package editor

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// pieces returns a text of so many parts picked at random.
func pieces(r *rand.Rand, n int, from ...string) string {
	var sb strings.Builder
	for range n {
		sb.WriteString(from[r.IntN(len(from))])
	}
	return sb.String()
}

// A search in a large text only looks at parts of it, and has to find the same.
func TestFindInLargeText(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	filler := strings.Repeat("nothing to see here\n", largeText/20+1)
	s := pieces(r, 300, "ab", "AB", "c", " ", "\n", "é", "b") + filler + pieces(r, 300, "ab", "Ab", "c", " ", "\n", "é", "b")
	for _, pattern := range []string{"ab", "bc", "AB", "^ab", `\bab\b`, "c$", "b\nb", `\Aa`, `b\z`, "é", "nowhere"} {
		m, err := newMatcher(pattern)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := m.all(s, -1), m.re.FindAllStringIndex(s, -1); !slices.EqualFunc(got, want, slices.Equal[[]int]) {
			t.Errorf("%q: %d matches, want %d", pattern, len(got), len(want))
		}
		for range 3 {
			at := r.IntN(600)
			if r.IntN(2) == 0 {
				at = len(s) - at
			}
			for _, back := range []bool{false, true} {
				got, round := m.find(s, edit.Point(at), back, false)
				want, wantRound := findMatch(m.re.FindAllStringIndex(s, -1), edit.Point(at), back)
				if !slices.Equal(got, want) || got != nil && round != wantRound {
					t.Errorf("%q from %d, back %v: got %v %v, want %v %v", pattern, at, back, got, round, want, wantRound)
				}
			}
		}
	}
}

// One case of the first letter is nowhere, which must not be found out for each match.
func BenchmarkSelectInLargeText(b *testing.B) {
	m, _ := newMatcher("q_1")
	s := strings.Repeat("  q_1 <= d_1;\n", 1<<20)
	for b.Loop() {
		m.all(s, -1)
	}
}

// Columns skip over runs of plain characters, and have to come out the same.
func TestColumnsOfRuns(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 60 {
		tab := []int{2, 3, 4, 8}[r.IntN(4)]
		s := pieces(r, 400, "plain text ", "x", "\t", "漢", "e\u0301", "\u0301", "\xff", "\x01", "👩‍👩‍👧")
		rope := text.New("first\n" + s + "\nlast")
		start, end := rope.LineStart(1), rope.LineEnd(1)
		col := 0
		for at := start; at < end; {
			next := rope.NextGrapheme(at)
			w := CellWidth(rope.Text(at, next), col, tab)
			if got := Column(rope, at, tab); got != col {
				t.Fatalf("column of %d is %d, want %d in %q", at-start, got, col, s)
			}
			if w > 0 {
				if got, c := AtColumn(rope, 1, col+w-1, tab); got != at || c != col {
					t.Fatalf("at column %d is %d (%d), want %d (%d) in %q", col+w-1, got-start, c, at-start, col, s)
				}
			}
			at, col = next, col+w
		}
	}
}

func TestMayConflict(t *testing.T) {
	for _, n := range []int{0, 1, 500, 1021, 1022, 1023, 1024, 4090, 100_000} {
		before := strings.Repeat("x", n) + "\n"
		for _, size := range []int{0, 3, 32, 1500} {
			mark := diff.Unmerged{Size: size}.Mark(n + 10_000)
			if !mayConflict(text.New(before+mark+" ours\n"), mark) {
				t.Errorf("not seen after %d bytes", n)
			}
			if mayConflict(text.New(before+mark[1:]+" <\n"), mark) {
				t.Errorf("seen after %d bytes where there is none", n)
			}
		}
	}
}

// Lines end the same for a pattern, however that is written, and no match has a part of it.
func TestSearchCRLF(t *testing.T) {
	const s = "foo\r\nbar  \r\n\r\nfoo x\nq\ré\r\nfoo"
	for pattern, want := range map[string][]string{
		"foo$":       {"foo", "foo"},
		".+":         {"foo", "bar  ", "foo x", "q", "é", "foo"},
		`\s+$`:       {"  \r\n"},
		"[^o]$":      {" ", "\n", "x", "é"},
		`foo$\n^bar`: {"foo\r\nbar"},
		"o\r":        {"o\r"},
		`o\r\n`:      {"o\r\n"},
		`(?-m)foo$`:  {"foo"},
		"^foo":       {"foo", "foo", "foo"},
		"$":          nil,
		"(o$|r)":     {"o", "r", "o"},
	} {
		m, err := newMatcher(pattern)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, x := range m.all(s, -1) {
			if x[0] < x[1] {
				got = append(got, s[x[0]:x[1]])
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q finds %q, want %q", pattern, got, want)
		}
	}
	e := newTest(t, "#[a|]# foo\r\nfoo\r\n")
	feed(t, e, "/foo$<ret>")
	if got := shown(e); got != "a #[foo|]#\r\nfoo\r\n" {
		t.Errorf("it selects %q", got)
	}
}

// What is selected is a whole character, as it is seen.
func TestMatchWholeCharacters(t *testing.T) {
	for _, c := range []struct{ s, pattern, want string }{
		{"xe\u0301y", "e", "e\u0301"}, {"xe\u0301y", "\u0301", "e\u0301"}, {"e\u0301", ".", "e\u0301"}, {"xe\u0301y", "xe", "xe\u0301"},
		{"a👩\u200d💻b", "👩", "👩\u200d💻"}, {"a👩\u200d💻b", "💻", "👩\u200d💻"}, {"漢字", "字", "字"}, {"한글", "글", "글"}, {"né", "n", "n"},
	} {
		for _, pad := range []string{"", strings.Repeat("-\n", largeText/2)} {
			m, err := newMatcher(c.pattern)
			if err != nil {
				t.Fatal(err)
			}
			s := pad + c.s
			all := m.all(s, -1)
			if len(all) != 1 && c.pattern != "." || s[all[len(all)-1][0]:all[len(all)-1][1]] != c.want {
				t.Errorf("%q in %q: %v", c.pattern, c.s, all)
			}
			if x, _ := m.find(s, edit.Point(0), false, false); c.pattern != "." && (x == nil || s[x[0]:x[1]] != c.want) {
				t.Errorf("%q in %q is found at %v", c.pattern, c.s, x)
			}
		}
	}
}
