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

// Columns skip over runs of plain characters, and those of a document go on from marks. They have to
// come out the same.
func TestColumnsOfRuns(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 60 {
		tab := []int{2, 3, 4, 8}[r.IntN(4)]
		s := pieces(r, 250, "plain text ", "x", "\t", "漢", "e\u0301", "\u0301", "\xff", "\x01", "👩‍👩‍👧")
		rope := text.New("first\n" + s + "\nlast")
		start, end := rope.LineStart(1), rope.LineEnd(1)
		d := &Document{text: rope, tab: tab}
		type place struct{ at, col, wide int }
		var places []place
		col := 0
		for at := start; at < end; {
			next := rope.NextGrapheme(at)
			w := CellWidth(rope.Text(at, next), col, tab)
			if got := Column(rope, at, tab); got != col {
				t.Fatalf("column of %d is %d, want %d in %q", at-start, got, col, s)
			}
			places = append(places, place{at, col, w})
			at, col = next, col+w
		}
		r.Shuffle(len(places), func(i, j int) { places[i], places[j] = places[j], places[i] })
		for _, p := range places {
			if got := d.Column(p.at); got != p.col {
				t.Fatalf("column of %d in a document is %d, want %d in %q", p.at-start, got, p.col, s)
			}
			if p.wide == 0 {
				continue
			}
			want := p.col + p.wide - 1
			if got, c := d.AtColumn(1, want); got != p.at || c != p.col || atColumn(rope, 1, want, tab) != p.at {
				t.Fatalf("at column %d is %d (%d), want %d (%d) in %q", want, got-start, c, p.at-start, p.col, s)
			}
		}
		if got, c := d.AtColumn(1, col+5); got != end || c != col || d.Column(end) != col {
			t.Fatalf("the end is at %d (%d), want %d (%d) in %q", got-start, c, end-start, col, s)
		}
	}
}

// Those marks that are kept when the text changes have to be right for what it is then.
func TestColumnsAfterChanges(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	parts := []string{"plain text ", "x", "\t", "漢", "e\u0301", "\u0301", "\xff", "\x01", "👩‍👩‍👧", "\u200d", "👧", "\n"}
	for range 40 {
		d := newDocument()
		d.text, d.tab = text.New("first\n"+pieces(r, 400, parts[:9]...)+"\nlast"), []int{2, 3, 4, 8}[r.IntN(4)]
		for range 30 {
			for range 5 {
				at := boundary(d.text, r.IntN(d.text.Len()+1))
				if got, want := d.Column(at), Column(d.text, at, d.tab); got != want {
					t.Fatalf("column of %d is %d, want %d in %q", at, got, want, d.text)
				}
			}
			var changes []edit.Change
			for at := 0; len(changes) < 1+r.IntN(3); {
				from := boundary(d.text, min(at+r.IntN(2000), d.text.Len()))
				to := boundary(d.text, min(from+r.IntN(30), d.text.Len()))
				changes = append(changes, edit.Change{From: from, To: to, Text: pieces(r, r.IntN(20), parts...)})
				at = to
			}
			c, err := edit.NewChangeSet(d.text.Len(), changes...)
			if err != nil {
				t.Fatal(err)
			}
			d.change(c)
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
		"[^o]$":      {" ", "\r\n", "x", "é"},
		`foo$\n^bar`: {"foo\r\nbar"},
		"o\r":        {"o\r"},
		`o\r\n`:      {"o\r\n"},
		`(?-m)foo$`:  {"foo"},
		"^foo":       {"foo", "foo", "foo"},
		"$":          nil,
		"(o$|r)":     {"o", "r", "o"},
		`[^\n]+`:     {"foo", "bar  ", "foo x", "q\ré", "foo"},
		`o[^\n]`:     {"oo", "oo", "oo"},
		`\n`:         {"\r\n", "\r\n", "\r\n", "\n", "\r\n"},
		`\nf`:        {"\r\nf", "\r\nf"},
		`[^\w ]`:     {"\r\n", "\r\n", "\r\n", "\n", "\r", "é", "\r\n"},
		`(?s)r.+q`:   {"r  \r\n\r\nfoo x\nq"},
		`(?s)o x..`:  {"o x\nq"},
		`[\r\n]+`:    {"\r\n", "\r\n\r\n", "\n", "\r", "\r\n"},
		`\r`:         {"\r", "\r", "\r", "\r", "\r"},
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
		// With the first ones alone, also where some that the pattern finds are none.
		for n := 1; n < 4; n++ {
			var first []string
			for _, x := range m.all(s, n) {
				first = append(first, s[x[0]:x[1]])
			}
			if len(got) > 0 && pattern != "$" && !slices.Equal(first, got[:min(n, len(got))]) {
				t.Errorf("the first %d of %q are %q, want %q", n, pattern, first, got[:min(n, len(got))])
			}
		}
	}
	e := newTest(t, "#[a|]# foo\r\nfoo\r\n")
	feed(t, e, "/foo$<ret>")
	if got := shown(e); got != "a #[foo|]#\r\nfoo\r\n" {
		t.Errorf("it selects %q", got)
	}
}

// Whatever finds a place in a text with other line ends, no command makes more of them.
func TestLineEndsStayWhole(t *testing.T) {
	const lines = "#[ab\r\ncd\r\n|]#"
	for _, c := range []struct{ in, keys, want string }{
		{lines, "s[^\\n]+<ret>~", "#[AB|]#\r\n#(CD|)#\r\n"},
		{lines, "s[^\\n]+<ret>r-", "#[--|]#\r\n#(--|)#\r\n"},
		{lines, "S\\n<ret>~", "#[AB|]#\r\n#(CD|)#\r\n"},
		{lines, "S\\n<ret>aX<esc>,", "#[abX|]#\r\ncdX\r\n"},
		{lines, "s\\n<ret>d,", "ab#[c|]#d"},
		{lines, "s[^c\\n]+<ret>`,", "#[ab|]#\r\ncd\r\n"},
		{lines, "s\\r<ret>d,", "ab#[\n|]#cd\n"}, // who asks for it by name can have it
		{lines, "s\\r<ret>~,", "ab#[\r|]#\ncd\r\n"},
		{lines, "s\\r<ret>r-,", "ab#[\r|]#\ncd\r\n"},
		{"#[a|]#b\r\ncd\r\n", "t<ret>", "#[ab|]#\r\ncd\r\n"},
		{"#[a|]#b\r\ncd\r\n", "t<ret>;t<ret>", "a#[b\r\ncd|]#\r\n"},
		{"#[a|]#b\r\ncd\r\n", "t<ret>d", "#[\r\n|]#cd\r\n"},
		{"#[a|]#b\r\ncd\r\n", "f<ret>", "#[ab\r\n|]#cd\r\n"},
		{"#[a|]#b\r\ncd\r\n", "2f<ret>~", "#[AB\r\nCD\r\n|]#"},
		{"ab\r\nc#[d|]#\r\n", "F<ret>", "ab#[|\r\ncd]#\r\n"},
		{"ab\r\nc#[d|]#\r\n", "F<ret>d", "ab#[\r\n|]#"},
		{"ab\r\nc#[d|]#\r\n", "T<ret>", "ab\r\n#[|cd]#\r\n"},
	} {
		e := newTest(t, c.in)
		feed(t, e, c.keys)
		if got := shown(e); got != c.want {
			t.Errorf("%s on %q gives %q, want %q", c.keys, c.in, got, c.want)
		}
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
