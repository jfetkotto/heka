package edit

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/text"
)

func mustChange(t testing.TB, n int, changes ...Change) ChangeSet {
	t.Helper()
	c, err := NewChangeSet(n, changes...)
	if err != nil {
		t.Fatal(err)
	}
	checkCanonical(t, c)
	return c
}

func checkCanonical(t testing.TB, c ChangeSet) {
	t.Helper()
	old, new := 0, 0
	for i, o := range c.ops {
		if o.len() == 0 {
			t.Fatalf("%v has an empty step", c)
		}
		if i > 0 && (c.ops[i-1].kind == o.kind || c.ops[i-1].kind == remove && o.kind == insert) {
			t.Fatalf("%v is not canonical", c)
		}
		if o.kind != insert {
			old += o.len()
		}
		if o.kind != remove {
			new += o.len()
		}
	}
	if old != c.oldLen || new != c.newLen {
		t.Fatalf("%v has lengths %d and %d", c, c.oldLen, c.newLen)
	}
}

// randomChange returns a few changes to s, and what s is after them.
func randomChange(t testing.TB, rng *rand.Rand, s string) (ChangeSet, string) {
	var changes []Change
	var out strings.Builder
	at := 0
	for range rng.IntN(5) {
		from := at + rng.IntN(len(s)-at+1)
		to := from + rng.IntN(min(len(s)-from, 6)+1)
		ins := "ABCDEFGH"[:rng.IntN(5)]
		changes = append(changes, Change{from, to, ins})
		out.WriteString(s[at:from] + ins)
		at = to
	}
	out.WriteString(s[at:])
	return mustChange(t, len(s), changes...), out.String()
}

func TestChangeProperties(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 20_000 {
		s := "abcdefghijklmnopqrstuvwxyz"[:rng.IntN(27)]
		t0 := text.New(s)
		c, want := randomChange(t, rng, s)
		t1 := c.Apply(t0)
		if t1.String() != want {
			t.Fatalf("%v of %q = %q, want %q", c, s, t1, want)
		}
		if c.Same(t0) && want != s {
			t.Fatalf("%v is said to leave %q as it is", c, s)
		}

		inv := c.Invert(t0)
		checkCanonical(t, inv)
		if got := inv.Apply(t1).String(); got != s {
			t.Fatalf("%v then its inverse %v gives %q, want %q", c, inv, got, s)
		}
		if back := inv.Invert(t1); back.String() != c.String() {
			t.Fatalf("inverse of the inverse of %v is %v", c, back)
		}

		d, want2 := randomChange(t, rng, want)
		both := c.Compose(d)
		checkCanonical(t, both)
		if got := both.Apply(t0).String(); got != want2 {
			t.Fatalf("%v composed with %v gives %q, want %q", c, d, got, want2)
		}
		e, _ := randomChange(t, rng, want2)
		if l, r := both.Compose(e), c.Compose(d.Compose(e)); l.String() != r.String() {
			t.Fatalf("compose is not associative: %v and %v", l, r)
		}

		// Changes gives what a language server's copy needs.
		copied := s
		for ch, at := range c.Changes() {
			copied = copied[:at] + ch.Text + copied[at+ch.To-ch.From:]
		}
		if copied != want {
			t.Fatalf("changes of %v one by one give %q, want %q", c, copied, want)
		}

		// Offsets stay in order and inside the text, whatever order they
		// are asked for in.
		m := mapper{ops: c.ops}
		last := 0
		for off := range len(s) + 1 {
			b, a := c.MapPos(off, Before), c.MapPos(off, After)
			if b < last || a < b || a > len(want) {
				t.Fatalf("%v maps %d to %d and %d, after %d", c, off, b, a, last)
			}
			last = b
			o := rng.IntN(len(s) + 1)
			side := Side(rng.IntN(2))
			if got, want := m.pos(o, side), c.MapPos(o, side); got != want {
				t.Fatalf("%v maps %d to %d after other offsets, but %d alone", c, o, got, want)
			}
		}
	}
}

// With very many changes the text is put together in another way, with the same result.
func TestApplyMany(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for range 200 {
		s := strings.Repeat("a line of é\n", 1+rng.IntN(500))
		var changes []Change
		var want strings.Builder
		at := 0
		for from := range len(s) {
			if from < at || rng.IntN(1+rng.IntN(100)) > 0 {
				continue
			}
			c := Change{from, min(from+rng.IntN(3), len(s)), strings.Repeat("x", rng.IntN(3))}
			want.WriteString(s[at:c.From] + c.Text)
			changes, at = append(changes, c), c.To
		}
		want.WriteString(s[at:])
		c, t0 := mustChange(t, len(s), changes...), text.New(s)
		if got := c.Apply(t0).String(); got != want.String() {
			t.Fatalf("%d changes to %d bytes give %q, want %q", len(changes), len(s), got, want.String())
		}
	}
}

func TestSame(t *testing.T) {
	for _, c := range []struct {
		changes []Change
		want    bool
	}{
		{nil, true},
		{[]Change{{1, 3, "bc"}}, true},
		{[]Change{{0, 1, "a"}, {2, 4, "cd"}}, true},
		{[]Change{{1, 3, "bC"}}, false},
		{[]Change{{0, 1, "a"}, {2, 4, "c"}}, false},
		{[]Change{{1, 1, "b"}}, false},
		{[]Change{{1, 2, ""}}, false},
	} {
		if got := mustChange(t, 4, c.changes...).Same(text.New("abcd")); got != c.want {
			t.Errorf("%v of abcd: %v, want %v", c.changes, got, c.want)
		}
	}
}

func TestNewChangeSet(t *testing.T) {
	for _, c := range []struct {
		changes []Change
		want    string
	}{
		{nil, "=10"},
		{[]Change{{2, 4, ""}}, "=2 -2 =6"},
		{[]Change{{5, 6, "x"}, {0, 0, "y"}}, `+"y" =5 +"x" -1 =4`},
		{[]Change{{3, 3, "a"}, {3, 3, "b"}}, `=3 +"ab" =7`},
		{[]Change{{3, 5, "a"}, {3, 3, "b"}}, `=3 +"ba" -2 =5`},
		{[]Change{{3, 5, "a"}, {5, 6, "b"}}, `=3 +"ab" -3 =4`},
		{[]Change{{0, 10, ""}}, "-10"},
	} {
		if got := mustChange(t, 10, c.changes...).String(); got != c.want {
			t.Errorf("%v: %s, want %s", c.changes, got, c.want)
		}
	}
	for _, bad := range [][]Change{{{-1, 2, ""}}, {{3, 2, ""}}, {{9, 11, ""}}, {{1, 5, ""}, {4, 6, ""}}} {
		if c, err := NewChangeSet(10, bad...); err == nil {
			t.Errorf("%v: no error, but %v", bad, c)
		}
	}
}

func TestMapPos(t *testing.T) {
	// abc[de->XYZ]fg|++|hij
	c := mustChange(t, 10, Change{3, 5, "XYZ"}, Change{7, 7, "++"})
	for _, p := range []struct{ off, before, after int }{
		{0, 0, 0}, {2, 2, 2},
		{3, 3, 3}, // the start of what is replaced stays its start
		{4, 3, 6}, // inside it, either side
		{5, 6, 6}, // the end stays the end
		{6, 7, 7},
		{7, 8, 10}, // an insertion right here
		{8, 11, 11}, {10, 13, 13},
	} {
		if b, a := c.MapPos(p.off, Before), c.MapPos(p.off, After); b != p.before || a != p.after {
			t.Errorf("%d maps to %d and %d, want %d and %d", p.off, b, a, p.before, p.after)
		}
	}
}

func TestWrongLengthPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	mustChange(t, 3).Apply(text.New("four"))
}

func TestSelect(t *testing.T) {
	for _, c := range []struct {
		name    string
		primary int
		in      []Range
		want    []Range
		wantPri int
	}{
		{"none", 0, nil, []Range{{0, 0}}, 0},
		{"sorted", 0, []Range{{8, 9}, {1, 2}}, []Range{{1, 2}, {8, 9}}, 1},
		{"touching stay apart", 1, []Range{{1, 3}, {3, 5}}, []Range{{1, 3}, {3, 5}}, 1},
		{"overlap merges", 1, []Range{{1, 4}, {3, 6}, {8, 9}}, []Range{{1, 6}, {8, 9}}, 0},
		{"both backward", 0, []Range{{4, 1}, {6, 3}}, []Range{{6, 1}}, 0},
		{"mixed is forward", 0, []Range{{4, 1}, {3, 6}}, []Range{{1, 6}}, 0},
		{"same cursor twice", 1, []Range{{2, 2}, {2, 2}}, []Range{{2, 2}}, 0},
		{"cursor at a start", 0, []Range{{2, 2}, {2, 5}}, []Range{{2, 5}}, 0},
		{"cursor at an end", 1, []Range{{2, 5}, {5, 5}}, []Range{{2, 5}, {5, 5}}, 1},
		{"one holds the rest", 2, []Range{{0, 9}, {1, 2}, {5, 6}}, []Range{{0, 9}}, 0},
	} {
		s := Select(c.primary, c.in...)
		if !slices.Equal(s.Ranges(), c.want) || s.PrimaryIndex() != c.wantPri {
			t.Errorf("%s: %v primary %d, want %v primary %d", c.name, s.Ranges(), s.PrimaryIndex(), c.want, c.wantPri)
		}
	}
}

func TestSelectionEdits(t *testing.T) {
	s := Select(1, Range{0, 1}, Range{4, 5}, Range{8, 9})
	for _, c := range []struct {
		name string
		got  Selection
		want Selection
	}{
		{"add", s.Add(Point(6)), Select(2, Range{0, 1}, Range{4, 5}, Point(6), Range{8, 9})},
		{"add to zero", Selection{}.Add(Point(6)), Select(1, Point(0), Point(6))},
		{"remove primary", s.Remove(1), Select(0, Range{0, 1}, Range{8, 9})},
		{"remove first", s.Remove(0), Select(0, Range{4, 5}, Range{8, 9})},
		{"remove last", s.Remove(2), Select(1, Range{0, 1}, Range{4, 5})},
		{"remove only", s.OnlyPrimary().Remove(0), Select(0, Range{4, 5})},
		{"rotate", s.Rotate(2), Select(0, s.Ranges()...)},
		{"rotate back", s.Rotate(-5), Select(2, s.Ranges()...)},
		{"transform", s.Transform(func(r Range) Range { return Range{r.Anchor - 1, r.Head + 2} }), Select(1, Range{-1, 3}, Range{3, 7}, Range{7, 11})},
		{"transform into one", s.Transform(func(r Range) Range { return Range{r.Anchor / 8, r.Head} }), Select(0, Range{0, 9})},
	} {
		if !c.got.Equal(c.want) {
			t.Errorf("%s: %v, want %v", c.name, c.got, c.want)
		}
	}
	if !s.Equal(Select(1, Range{0, 1}, Range{4, 5}, Range{8, 9})) {
		t.Error("the selection was changed")
	}
}

func TestSelectionMap(t *testing.T) {
	for _, c := range []struct {
		name   string
		in     Range
		change Change
		want   Range
	}{
		{"insert at a cursor", Point(3), Change{3, 3, "xx"}, Point(5)},
		{"insert at the start", Range{3, 6}, Change{3, 3, "xx"}, Range{5, 8}},
		{"insert at the end", Range{3, 6}, Change{6, 6, "xx"}, Range{3, 6}},
		{"insert inside, backward", Range{6, 3}, Change{4, 4, "xx"}, Range{8, 3}},
		{"replace it", Range{3, 6}, Change{3, 6, "x"}, Range{3, 4}},
		{"delete around it", Range{3, 6}, Change{1, 8, ""}, Point(1)},
		{"replace around it", Range{3, 6}, Change{1, 8, "xyz"}, Point(4)},
	} {
		if got := Select(0, c.in).Map(mustChange(t, 10, c.change)).Primary(); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCursor(t *testing.T) {
	r := text.New("a漢e\u0301z") // graphemes at 0, 1, 4 and 7
	for _, c := range []struct {
		name   string
		in     Range
		cursor int
	}{
		{"forward", Range{0, 7}, 4}, {"backward", Range{7, 1}, 1}, {"empty", Point(4), 4},
	} {
		if got := c.in.Cursor(r); got != c.cursor {
			t.Errorf("%s: cursor %d, want %d", c.name, got, c.cursor)
		}
	}
	for _, c := range []struct {
		name string
		in   Range
		off  int
		want Range
	}{
		{"grow", Range{1, 4}, 7, Range{1, 8}},
		{"shrink", Range{0, 8}, 1, Range{0, 4}},
		{"pass the anchor backwards", Range{4, 7}, 0, Range{7, 0}},
		{"pass the anchor forwards", Range{4, 0}, 7, Range{1, 8}},
		{"back onto the anchor", Range{7, 1}, 4, Range{7, 4}},
		{"from empty", Point(4), 7, Range{4, 8}},
	} {
		got := c.in.MoveCursor(r, c.off, true)
		if got != c.want || got.Cursor(r) != c.off {
			t.Errorf("%s: %v with the cursor at %d, want %v and %d", c.name, got, got.Cursor(r), c.want, c.off)
		}
		if got := c.in.MoveCursor(r, c.off, false); got != Point(c.off) {
			t.Errorf("%s: %v without extend", c.name, got)
		}
	}
	if got := Point(1).Block(r); got != (Range{1, 4}) {
		t.Errorf("Block: %v", got)
	}
	if got := Point(8).Block(r); got != Point(8) {
		t.Errorf("Block at the end: %v", got)
	}
}

// doc is the least a document has to do to use a History.
type doc struct {
	t   *testing.T
	txt text.Rope
	sel Selection
	h   History
	now time.Time // a minute later at each change
}

func (d *doc) change(changes ...Change) {
	c := mustChange(d.t, d.txt.Len(), changes...)
	after := d.sel.Map(c)
	d.now = d.now.Add(time.Minute)
	d.h.Record(d.now, d.txt, c, d.sel, after)
	d.txt, d.sel = c.Apply(d.txt), after
}

func (d *doc) step(f func() (Transaction, bool)) bool {
	tr, ok := f()
	if ok {
		d.txt, d.sel = tr.Changes.Apply(d.txt), tr.Selection
	}
	return ok
}

func TestHistory(t *testing.T) {
	d := &doc{t: t, txt: text.New("one two"), sel: Select(0, Point(3))}
	want := func(when, s string, sel Selection, modified bool) {
		t.Helper()
		if d.txt.String() != s || !d.sel.Equal(sel) || d.h.Modified() != modified {
			t.Fatalf("%s: %q %v modified %v, want %q %v %v", when, d.txt, d.sel, d.h.Modified(), s, sel, modified)
		}
	}
	if d.step(d.h.Undo) || d.step(d.h.Redo) {
		t.Fatal("an empty history did something")
	}
	for _, c := range []string{"x", "y", "z"} { // typed in one go
		at := d.sel.Primary().Head
		d.change(Change{at, at, c})
	}
	d.h.Checkpoint()
	d.change(Change{0, 3, ""})
	want("typed and deleted", "xyz two", Select(0, Point(3)), true)
	d.h.MarkSaved()
	want("saved", "xyz two", Select(0, Point(3)), false)
	d.change(Change{0, 0, "!"}) // must not join the revision that was saved
	want("changed after saving", "!xyz two", Select(0, Point(4)), true)
	d.step(d.h.Undo)
	want("undone to the save", "xyz two", Select(0, Point(3)), false)
	d.step(d.h.Undo)
	want("undone past the save", "onexyz two", Select(0, Point(6)), true)
	d.step(d.h.Undo)
	want("undone to the start", "one two", Select(0, Point(3)), true)
	d.step(d.h.Redo)
	want("redone", "onexyz two", Select(0, Point(6)), true)
	d.change(Change{0, 0, "?"})
	if d.step(d.h.Redo) {
		t.Fatal("redo at the end of a branch")
	}
	want("a new branch", "?onexyz two", Select(0, Point(7)), true)
	d.step(func() (Transaction, bool) { return d.h.Earlier(2) })
	want("over to the old branch", "xyz two", Select(0, Point(3)), false)
	d.step(d.h.Undo)
	d.step(d.h.Redo)
	want("redo stays on the old branch", "xyz two", Select(0, Point(3)), false)
}

// A tree of one-letter changes, made a minute apart:
//
//	0 - 1 a - 2 ab - 3 abc
//	      |     \ - 4 abd
//	      \ - 5 ae
func TestHistoryTree(t *testing.T) {
	d := &doc{t: t, sel: Select(0, Point(0)), now: time.Unix(0, 0)}
	typ := func(s string) {
		d.change(Change{d.txt.Len(), d.txt.Len(), s})
		d.h.Checkpoint()
	}
	typ("a")
	typ("b")
	typ("c")
	d.step(d.h.Undo)
	typ("d")
	d.step(d.h.Undo)
	d.step(d.h.Undo)
	typ("e")

	steps := func(f func(int) (Transaction, bool), n int) func() (Transaction, bool) {
		return func() (Transaction, bool) { return f(n) }
	}
	by := func(f func(time.Duration) (Transaction, bool), m float64) func() (Transaction, bool) {
		return func() (Transaction, bool) { return f(time.Duration(m * float64(time.Minute))) }
	}
	for i, c := range []struct {
		f    func() (Transaction, bool)
		want string
		ok   bool
	}{
		{steps(d.h.Later, 1), "ae", false},
		{steps(d.h.Earlier, 1), "abd", true},
		{steps(d.h.Earlier, 1), "abc", true},
		{steps(d.h.Earlier, 1), "ab", true},
		{d.h.Redo, "abc", true}, // where it was last, not the newest
		{steps(d.h.Later, 2), "ae", true},
		{d.h.Undo, "a", true},
		{d.h.Redo, "ae", true},
		{steps(d.h.Earlier, 99), "", true},
		{steps(d.h.Earlier, 1), "", false},
		{by(d.h.EarlierBy, 1), "", false},
		{by(d.h.LaterBy, 1), "ab", true}, // a minute after the first change
		{by(d.h.LaterBy, 2.5), "abd", true},
		{by(d.h.EarlierBy, 0.5), "abc", true},
		{by(d.h.EarlierBy, 2), "a", true},
		{by(d.h.LaterBy, 0.5), "a", false},
		{by(d.h.LaterBy, 60), "ae", true},
		{by(d.h.EarlierBy, 60), "", true},
	} {
		if ok := d.step(c.f); ok != c.ok || d.txt.String() != c.want {
			t.Fatalf("step %d: %q %v, want %q %v", i, d.txt, ok, c.want, c.ok)
		}
	}
	var none History
	if _, ok := none.LaterBy(time.Hour); ok {
		t.Error("an empty history went somewhere")
	}
}

// Every state ever made must be reachable, exactly as it was, from any other.
func TestHistoryRandom(t *testing.T) {
	for seed := range uint64(200) {
		rng := rand.New(rand.NewPCG(seed, 3))
		d := &doc{t: t, txt: text.New("the quick brown fox")}
		type state struct {
			txt string
			sel Selection
		}
		// A state is noted each time it is seen, since an open revision
		// goes on changing.
		states := map[int]state{0: {d.txt.String(), d.sel}}
		for range 60 {
			switch rng.IntN(8) {
			case 0, 1:
				d.step(d.h.Undo)
			case 2:
				d.step(d.h.Redo)
			case 3:
				d.h.Checkpoint()
			case 4:
				d.step(func() (Transaction, bool) { return d.h.Earlier(rng.IntN(5)) })
			case 5:
				d.step(func() (Transaction, bool) { return d.h.Later(rng.IntN(5)) })
			default:
				c, _ := randomChange(t, rng, d.txt.String())
				var changes []Change
				for ch := range c.Changes() {
					changes = append(changes, ch)
				}
				if !c.Empty() { // or it only moves the cursor
					d.change(changes...)
					states[d.h.at] = state{d.txt.String(), d.sel}
				}
			}
			if got, want := d.txt.String(), states[d.h.at].txt; got != want {
				t.Fatalf("seed %d: revision %d is %q, want %q", seed, d.h.at, got, want)
			}
		}
		for range 60 {
			from, to := d.h.at, rng.IntN(len(d.h.revs)+1)
			d.step(func() (Transaction, bool) { return d.h.jump(to) })
			want := states[to]
			if got := d.txt.String(); d.h.at != to || got != want.txt {
				t.Fatalf("seed %d: %d to %d gives %q, want %q", seed, from, to, got, want.txt)
			}
			// Coming down to a revision gives the selection it was left with.
			if to > from && !d.sel.Equal(want.sel) {
				t.Fatalf("seed %d: %d to %d selects %v, want %v", seed, from, to, d.sel, want.sel)
			}
			if to == 0 {
				continue
			}
			d.step(d.h.Undo)
			d.step(d.h.Redo)
			if d.h.at != to {
				t.Fatalf("seed %d: undo and redo at %d lead to %d", seed, to, d.h.at)
			}
		}
	}
}

func BenchmarkTypeAtManyCursors(b *testing.B) {
	for _, n := range []int{1, 100, 10_000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			t := text.New(strings.Repeat("  assign sig = foo ^ bar; // a line of source\n", 40_000))
			ranges, changes := make([]Range, n), make([]Change, n)
			for i := range n {
				ranges[i] = Point(i * 46)
				changes[i] = Change{i * 46, i * 46, "x"}
			}
			sel := Select(0, ranges...)
			for b.Loop() {
				c, _ := NewChangeSet(t.Len(), changes...)
				c.Apply(t)
				sel.Map(c)
			}
		})
	}
}

// The user can type any number.
func TestHistoryByFar(t *testing.T) {
	d := &doc{t: t, txt: text.New("a")}
	d.change(Change{0, 0, "b"})
	d.h.Checkpoint()
	d.change(Change{0, 0, "c"})
	earlier := func(n int) func() (Transaction, bool) { return func() (Transaction, bool) { return d.h.Earlier(n) } }
	later := func(n int) func() (Transaction, bool) { return func() (Transaction, bool) { return d.h.Later(n) } }
	if !d.step(earlier(math.MaxInt)) || d.txt.String() != "a" {
		t.Errorf("the first state has %q", d.txt.String())
	}
	if !d.step(later(1)) || !d.step(later(math.MaxInt)) || d.txt.String() != "cba" {
		t.Errorf("the last state has %q", d.txt.String())
	}
}

// Many insertions at one place are one, with all their texts in order.
func TestManyInsertionsAtOnePlace(t *testing.T) {
	var changes []Change
	var want strings.Builder
	want.WriteByte('a')
	for i := range 2000 {
		s := string(rune('a' + i%26))
		changes = append(changes, Change{From: 1, To: 1, Text: s})
		want.WriteString(s)
	}
	changes = append(changes, Change{From: 1, To: 2}, Change{From: 3, To: 3, Text: "x"}, Change{From: 3, To: 3, Text: "y"})
	want.WriteString("cxyd")
	old := text.New("abcd")
	c, err := NewChangeSet(old.Len(), changes...)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Apply(old).String(); got != want.String() || c.NewLen() != want.Len() {
		t.Errorf("it gives %q of %d", got, c.NewLen())
	}
	if back := c.Invert(old).Apply(c.Apply(old)).String(); back != "abcd" {
		t.Errorf("it goes back to %q", back)
	}
	n := 0
	for range c.Changes() {
		n++
	}
	if n != 2 {
		t.Errorf("there are %d changes", n)
	}
}

func BenchmarkMergedInserts(b *testing.B) {
	changes := make([]Change, 20_000)
	for i := range changes {
		changes[i] = Change{From: 1, To: 1, Text: "0123456789"}
	}
	for b.Loop() {
		if _, err := NewChangeSet(2, changes...); err != nil {
			b.Fatal(err)
		}
	}
}
