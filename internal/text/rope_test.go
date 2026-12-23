package text

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
)

// checkTree fails if a node breaks the rules that keep the tree balanced and
// its sizes right.
func checkTree(t *testing.T, r Rope) {
	t.Helper()
	var walk func(n *node, root bool)
	walk = func(n *node, root bool) {
		var want size
		if n.height == 0 {
			want = measure(n.leaf)
			if len(n.leaf) == 0 || len(n.leaf) > maxLeaf || !root && len(n.leaf) < minLeaf-utf8.UTFMax {
				t.Fatalf("leaf of %d bytes", len(n.leaf))
			}
		} else {
			if len(n.kids) > maxKids || len(n.kids) < 2 || !root && len(n.kids) < minKids {
				t.Fatalf("node with %d kids", len(n.kids))
			}
			for _, k := range n.kids {
				if k.height != n.height-1 {
					t.Fatalf("kid of height %d in a node of height %d", k.height, n.height)
				}
				walk(k, false)
				want = want.plus(k.size)
			}
		}
		if n.size != want {
			t.Fatalf("size %+v, want %+v", n.size, want)
		}
	}
	if r.root != nil {
		walk(r.root, true)
	}
}

// checkText fails if any question about r has another answer than the plain
// string gives.
func checkText(t *testing.T, r Rope, want string) {
	t.Helper()
	checkTree(t, r)
	if got := r.String(); got != want {
		t.Fatalf("text is %q, want %q", got, want)
	}
	if r.Len() != len(want) || r.Lines() != strings.Count(want, "\n")+1 {
		t.Fatalf("Len %d Lines %d", r.Len(), r.Lines())
	}
	line, units := 0, 0
	for i, c := range want {
		if got := r.Line(i); got != line {
			t.Fatalf("Line(%d) = %d, want %d", i, got, line)
		}
		if got := r.UTF16(i); got != units {
			t.Fatalf("UTF16(%d) = %d, want %d", i, got, units)
		}
		if got := r.UTF16Offset(units); got != i {
			t.Fatalf("UTF16Offset(%d) = %d, want %d", units, got, i)
		}
		_, n := utf8.DecodeRuneInString(want[i:])
		if got, w := r.Rune(i); got != c || w != n {
			t.Fatalf("Rune(%d) = %q %d, want %q %d", i, got, w, c, n)
		}
		if got, w := r.RuneBefore(i + n); n > 1 && (got != c || w != n) {
			t.Fatalf("RuneBefore(%d) = %q %d, want %q %d", i+n, got, w, c, n)
		}
		if got := r.Byte(i); got != want[i] {
			t.Fatalf("Byte(%d) = %q, want %q", i, got, want[i])
		}
		units += utf16Width(c)
		if c == '\n' {
			line++
		}
	}
	off := 0
	for i, l := range strings.Split(want, "\n") {
		if got := r.LineStart(i); got != off {
			t.Fatalf("LineStart(%d) = %d, want %d", i, got, off)
		}
		end := off + len(l)
		if i < r.Lines()-1 {
			end = off + len(strings.TrimSuffix(l, "\r"))
		}
		if got := r.LineEnd(i); got != end {
			t.Fatalf("LineEnd(%d) = %d, want %d", i, got, end)
		}
		off += len(l) + 1
	}
}

func checkGraphemes(t *testing.T, r Rope, s string) {
	t.Helper()
	bounds := []int{0}
	for it := graphemes.FromString(s); it.Next(); {
		bounds = append(bounds, it.End())
	}
	for i, b := range bounds[1:] {
		if got := r.NextGrapheme(bounds[i]); got != b {
			t.Fatalf("NextGrapheme(%d) = %d, want %d", bounds[i], got, b)
		}
		if got := r.PrevGrapheme(b); got != bounds[i] {
			t.Fatalf("PrevGrapheme(%d) = %d, want %d", b, got, bounds[i])
		}
	}
}

// pieces are what the random texts are made of: each is awkward for some unit.
var pieces = []string{
	"a", " ", "\n", "\r\n", "\r", "\t", "é", "e\u0301", "漢", "😀", "👩‍👩‍👧‍👦", "🇬🇧", "\u200d",
	"assign q = d;\n", strings.Repeat("x", 300), strings.Repeat("漢字\n", 200),
}

func randomText(rng *rand.Rand, n int) string {
	var sb strings.Builder
	for range n {
		sb.WriteString(pieces[rng.IntN(len(pieces))])
	}
	return sb.String()
}

// boundary returns a random character boundary of s.
func boundary(rng *rand.Rand, s string) int {
	i := rng.IntN(len(s) + 1)
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i--
	}
	return i
}

func TestNew(t *testing.T) {
	for _, n := range []int{0, 1, minLeaf, maxLeaf, maxLeaf + 1, 2*maxLeaf + 1, 17*maxLeaf + 3, 300 * maxLeaf} {
		s := strings.Repeat("0123456\n", n/8+1)[:n]
		r := New(s)
		checkTree(t, r)
		if r.String() != s {
			t.Errorf("%d bytes differ", n)
		}
	}
}

func TestRandomEdits(t *testing.T) {
	for seed := range uint64(30) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			rng := rand.New(rand.NewPCG(seed, 1))
			s := randomText(rng, rng.IntN(60))
			r := New(s)
			type version struct {
				r Rope
				s string
			}
			var old []version
			for range 60 {
				old = append(old, version{r, s})
				a, b := boundary(rng, s), boundary(rng, s)
				if a > b {
					a, b = b, a
				}
				if rng.IntN(3) > 0 {
					b = a // mostly insert, or the text stays short
				}
				ins := randomText(rng, rng.IntN(8))
				if got := r.Slice(a, b); got.String() != s[a:b] {
					t.Fatalf("Slice(%d, %d) differs", a, b)
				} else {
					checkTree(t, got)
				}
				r, s = r.Replace(a, b, ins), s[:a]+ins+s[b:]
				checkTree(t, r)
			}
			checkText(t, r, s)
			checkGraphemes(t, r, s)
			for _, v := range old {
				if v.r.String() != v.s {
					t.Fatal("an edit changed an earlier version")
				}
			}
		})
	}
}

func FuzzReplace(f *testing.F) {
	f.Add("hello\nworld", "x\r\n", uint(3), uint(7))
	f.Add(strings.Repeat("漢字\n", 400), "😀", uint(1500), uint(3000))
	f.Fuzz(func(t *testing.T, s, ins string, a, b uint) {
		if !utf8.ValidString(s) || !utf8.ValidString(ins) {
			t.Skip()
		}
		i, j := charStart(s, int(a%uint(len(s)+1))), charStart(s, int(b%uint(len(s)+1)))
		if i > j {
			i, j = j, i
		}
		want := s[:i] + ins + s[j:]
		r := New(s).Replace(i, j, ins)
		checkText(t, r, want)
		checkGraphemes(t, r, want)
	})
}

// Files that are not UTF-8 must come back out as they went in.
func TestInvalidUTF8(t *testing.T) {
	s := strings.Repeat("caf\xe9 \x80\x80\x80\x80\x80\xff\n", 900)
	r := New(s)
	checkText(t, r, s)
	r = r.Replace(5, 6, "\xf0\x9f")
	if got, want := r.String(), s[:5]+"\xf0\x9f"+s[6:]; got != want {
		t.Error("bytes were lost")
	}
}

// One bad byte must not take the text around it into its grapheme.
func TestInvalidGraphemes(t *testing.T) {
	for _, parts := range [][]string{
		{"\xf1", "e", "t"},
		{"e\u0301", "\xf1", "e", "t"},
		{"a", "\xe2", "\x82"},
		{"漢", "\xff", "\xff", "字"},
		{"e" + strings.Repeat("\u0301", graphemeWindow/2-1), "\xf1", "a", "b", "c", "d"},
		{"\xf0", "\x9f", "\x98", "é"},
	} {
		r := New(strings.Join(parts, ""))
		off := 0
		for _, p := range parts {
			end := off + len(p)
			if got := r.NextGrapheme(off); got != end {
				t.Errorf("%q: NextGrapheme(%d) = %d, want %d", parts, off, got, end)
			}
			if got := r.PrevGrapheme(end); got != off {
				t.Errorf("%q: PrevGrapheme(%d) = %d, want %d", parts, end, got, off)
			}
			off = end
		}
	}
}

func TestCharStart(t *testing.T) {
	for _, c := range []struct {
		s       string
		i, want int
	}{
		{"漢字", 0, 0}, {"漢字", 1, 0}, {"漢字", 2, 0}, {"漢字", 3, 3}, {"漢字", 5, 3}, {"漢字", 6, 6},
		{"\x80\x80\x80\x80\x80", 4, 4}, {"a\xf0b", 2, 2},
	} {
		if got := charStart(c.s, c.i); got != c.want {
			t.Errorf("charStart(%q, %d) = %d, want %d", c.s, c.i, got, c.want)
		}
	}
}

func TestUTF16OffsetOutOfRange(t *testing.T) {
	r := New("a😀b")
	for units, want := range map[int]int{-1: 0, 0: 0, 1: 1, 2: 1, 3: 5, 4: 6, 99: 6} {
		if got := r.UTF16Offset(units); got != want {
			t.Errorf("UTF16Offset(%d) = %d, want %d", units, got, want)
		}
	}
}

// A grapheme can be longer than the window looked at first.
func TestLongGrapheme(t *testing.T) {
	long := "e" + strings.Repeat("\u0301", 2000)
	s := "a" + long + "b"
	checkGraphemes(t, New(s), s)
}

func TestOutOfRangePanics(t *testing.T) {
	r := New("abc")
	for name, f := range map[string]func(){
		"slice":   func() { r.Slice(1, 4) },
		"replace": func() { r.Replace(2, 1, "") },
		"line":    func() { r.LineStart(2) },
		"before":  func() { r.Line(-1) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			f()
		}()
	}
}

func TestChunksStopEarly(t *testing.T) {
	r := New(strings.Repeat("x", 10*maxLeaf))
	n := 0
	for range r.Chunks(10, r.Len()) {
		if n++; n == 3 {
			break
		}
	}
	if n != 3 {
		t.Errorf("%d chunks", n)
	}
}

func TestWidth(t *testing.T) {
	for s, want := range map[string]int{"abc": 3, "漢字": 4, "e\u0301": 1, "👩‍👩‍👧‍👦": 2, "": 0} {
		if got := Width(s); got != want {
			t.Errorf("Width(%q) = %d, want %d", s, got, want)
		}
	}
}

var big = strings.Repeat("  assign sig = foo ^ bar; // a line of source\n", 40_000) // 1.8 MB

func BenchmarkNew(b *testing.B) {
	b.SetBytes(int64(len(big)))
	for b.Loop() {
		New(big)
	}
}

func BenchmarkTypeCharacter(b *testing.B) {
	r := New(big)
	at := r.Len() / 2
	b.ReportAllocs()
	for b.Loop() {
		r.Replace(at, at, "x")
	}
}

func BenchmarkString(b *testing.B) {
	r := New(big)
	b.SetBytes(int64(len(big)))
	for b.Loop() {
		_ = r.String()
	}
}

func BenchmarkLineStart(b *testing.B) {
	r := New(big)
	lines := slices.Collect(func(yield func(int) bool) {
		for i := 0; i < r.Lines() && yield(i); i += 997 {
		}
	})
	i := 0
	for b.Loop() {
		r.LineStart(lines[i%len(lines)])
		i++
	}
}

// The way back is searched no further than the start of the line, even when
// no two ASCII characters are side by side.
func BenchmarkPrevGraphemeCJK(b *testing.B) {
	r := New(strings.Repeat("漢字漢字漢字\n", 50_000))
	for b.Loop() {
		r.PrevGrapheme(r.Len() - 1)
	}
}

// Characters that are said to be apart have to be so for what finds graphemes.
func TestApart(t *testing.T) {
	others := []rune{'a', '\r', '\n', ' ', 'é', 'я', 'ب', '漢', 'か', '한', '가', 'Ａ'}
	for c := rune(0); c < 0x20000; c++ {
		for _, o := range append(others, c) {
			for _, p := range [][2]rune{{c, o}, {o, c}} {
				if !Apart(p[0], p[1]) {
					continue
				}
				s := string(p[0]) + string(p[1])
				if n := New(s).NextGrapheme(0); n != len(string(p[0])) {
					t.Fatalf("%q is one, up to %d", s, n)
				}
			}
		}
	}
}

// Going back finds the same places as going forwards.
func TestPrevGraphemeAsNext(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	from := []string{"a", "\r", "\n", "\r\n", "漢", "か", "\u3099", "한", "\u1112", "\u1161", "\u0301", "👩", "\u200d", "💻", "🇩", "क", "\u094d", "\u0e33", "\u0600", "ب", "\xff", "\xe6", "é"}
	for range 500 {
		var sb strings.Builder
		for range r.IntN(3000) {
			sb.WriteString(from[r.IntN(len(from))])
		}
		x := New(sb.String())
		ends := []int{0}
		for at := 0; at < x.Len(); {
			at = x.NextGrapheme(at)
			ends = append(ends, at)
		}
		back := x.Back()
		for range 100 {
			i := r.IntN(len(ends))
			if got, want := x.PrevGrapheme(ends[i]), ends[max(i-1, 0)]; got != want {
				t.Fatalf("before %d is %d, want %d, in %q", ends[i], got, want, x.Text(max(0, want-20), ends[i]))
			}
			for ; i >= 0 && r.IntN(20) > 0; i-- { // from anywhere, and then on
				if got, want := back.Prev(ends[i]), ends[max(i-1, 0)]; got != want {
					t.Fatalf("Prev says that before %d is %d, want %d, in %q", ends[i], got, want, x.Text(max(0, want-20), ends[i]))
				}
			}
		}
	}
}

// Each of the emoji can only be found from the first on, which is not to be done for each.
func TestBackOverEmoji(t *testing.T) {
	x := New(strings.Repeat("👩‍👩‍👧❤️", 20000))
	back, n, began := x.Back(), 0, time.Now()
	for at := x.Len(); at > 0; n++ {
		at = back.Prev(at)
	}
	if took := time.Since(began); n != 40000 || took > 5*time.Second {
		t.Errorf("there are %d, and it takes %v", n, took)
	}
}
