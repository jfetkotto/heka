package editor

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
)

func TestLookout(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for range 2000 {
		size := 1 + r.IntN(80)
		var all []int
		for at := range size {
			if r.IntN(5) == 0 {
				all = append(all, at)
			}
		}
		looked := 0
		in := func(from, to int) []int {
			looked += to - from
			a, _ := slices.BinarySearch(all, from)
			b, _ := slices.BinarySearch(all, to)
			return slices.Clone(all[a:b])
		}
		l := &lookout[int]{find: in, start: itself, end: size, step: 1 + r.IntN(6)}
		back, n := r.IntN(2) == 0, 1+r.IntN(3)
		for at := r.IntN(size); at <= size; at += r.IntN(12) {
			i, _ := slices.BinarySearch(all, at)
			next := l.after
			if i += n - 1; back {
				next, i = l.before, i-2*n+1
			}
			want, there := 0, 0 <= i && i < len(all)
			if there {
				want = all[i]
			}
			if got, ok := next(at, n); got != want || ok != there {
				t.Fatalf("number %d from %d on, back %v, is %d %v and not %d %v in %v", n, at, back, got, ok, want, there, all)
			}
		}
		if looked > size {
			t.Fatalf("%d places were looked at, and there are only %d", looked, size)
		}
	}
}

// What was found for one cursor is kept for the next, and each has to get to where it does alone.
func TestManyCursorsLikeOne(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	plain := []string{"word ", "z", "é", "漢 ", "\r\n", "\r", "\n", "\n\n", "\t", "> ", "- ", strings.Repeat("filler ", 100)}
	golang := []string{"func f(a int, b ...string) error {\n\treturn g(a, b)\n}\n\n", "// one\n// two\n\n", "type T struct {\n\tA, B int // x\n}\n\n", "var x = []int{1, 2, 3}\n\n"}
	for _, c := range []struct {
		lang, keys string
		n          int
		from       []string
	}{
		{"", "fz Fz tz Tz 3f漢 2Fé 2t<ret> T<ret> f<ret> ]p [p 2]p 3[p mip map 2map j k 3j 2k", 400, plain},
		{"go", "]f [f 2]f ]a [a ]c [c mif maf mia 2maf mic mie <A-o> <A-i> <A-n> <A-p> mm", 300, golang},
	} {
		s := pieces(r, c.n, c.from...)
		if c.lang == "go" {
			s = "package p\n\n" + s
		}
		e := newTestIn(t, c.lang, "#[|]#"+s)
		text := e.view.doc.text
		for _, keys := range strings.Fields(c.keys) {
			var ranges, want []edit.Range
			for range 12 {
				ranges = append(ranges, edit.Point(text.PrevGrapheme(text.NextGrapheme(r.IntN(text.Len())))).Block(text))
			}
			e.options.SoftWrap = r.IntN(2) == 0
			e.Resize(60, 20)
			ranges = edit.Select(0, ranges...).Ranges()
			for _, x := range ranges {
				e.setSelection(e.view, edit.Select(0, x))
				feed(t, e, keys)
				want = append(want, e.view.sel.Primary())
			}
			e.setSelection(e.view, edit.Select(0, ranges...))
			feed(t, e, keys)
			if want = edit.Select(0, want...).Ranges(); !slices.Equal(e.view.sel.Ranges(), want) {
				t.Errorf("%s from %v is\n%v, and one by one\n%v", keys, ranges, e.view.sel.Ranges(), want)
			}
		}
	}
}

func TestManyCursorsInTime(t *testing.T) {
	const n = 1000 // what goes by the square of that takes much longer than the limit
	log := strings.Repeat("2026-12-23 14:03:11 INFO  worker 17 took job 4711\n", 2*n)
	line := strings.Repeat("{\"sömé\": \"tëxt\", \"n\": 12}; ", n) + "\n"
	for _, c := range []struct{ lang, text, cursors, keys string }{
		{"", log, "%<A-s>;", "fz Fz ]p [p mip gq 750n"},
		{"", line + line, "%s;<ret>", "j k <C-a> :soft-wrap<ret> j k"},
		{"go", "package p\n\n" + strings.Repeat("func f(a, b int) { return }\n", n), "%sreturn<ret>", "]f [f <A-o> <A-n> mm"},
		{"json", "[\n" + strings.Repeat("{\"id\": 1, \"name\": \"x\"},\n", n) + "{}]\n", "%sname<ret>", "mie <A-o>"},
	} {
		e := newTestIn(t, c.lang, "#[|]#"+c.text)
		e.fail(e.registers.write(searchRegister, []string{"worker"}))
		for _, keys := range strings.Fields(c.keys) {
			feed(t, e, c.cursors)
			if e.view.sel.Len() < n {
				t.Fatalf("%s: there are only %d cursors", keys, e.view.sel.Len())
			}
			began := time.Now()
			feed(t, e, keys)
			if took := time.Since(began); took > 5*time.Second {
				t.Errorf("%s with %d cursors took %v", keys, e.view.sel.Len(), took)
			}
			feed(t, e, "<esc>u")
		}
	}
}
