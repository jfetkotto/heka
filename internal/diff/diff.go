// Package diff finds what differs between two texts, line by line.
package diff

import (
	"slices"
	"sort"
	"strings"
)

// Hunk is some lines of one text that others take the place of: those from A to
// AEnd, the latter not included, become those from B to BEnd of the other text. One of
// the two can be no lines at all.
type Hunk struct{ A, AEnd, B, BEnd int }

// Lines returns the lines of a text with their ends. The last can be without one, and
// is not there if it is empty.
func Lines(s string) []string {
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// Apply returns a with the hunks in it replaced by what b has there.
func Apply(a, b []string, hunks []Hunk) string {
	var sb strings.Builder
	at := 0
	for _, h := range hunks {
		for _, s := range a[at:h.A] {
			sb.WriteString(s)
		}
		for _, s := range b[h.B:h.BEnd] {
			sb.WriteString(s)
		}
		at = h.AEnd
	}
	for _, s := range a[at:] {
		sb.WriteString(s)
	}
	return sb.String()
}

// maxEdits is how many lines can differ in one place for that to be looked at in
// detail. Beyond it time and memory would grow with the square of that, and what comes
// out would say no more than that all of it is different.
const maxEdits = 2000

// usualDepth is how many times a part is parted again in any text that people write. There are
// some where each time takes off one line only, and beyond that depth no more than maxDeeper
// lines are looked at for it, all together.
const (
	usualDepth = 20
	maxDeeper  = 2_000_000
)

// Hunks returns what makes b of a, in order. There is always a line that is the same
// between two of them.
func Hunks(a, b []string) []Hunk {
	ids := map[string]int{}
	number := func(lines []string) []int {
		out := make([]int, len(lines))
		for i, s := range lines {
			id, ok := ids[s]
			if !ok {
				id = len(ids)
				ids[s] = id
			}
			out[i] = id
		}
		return out
	}
	c := comparison{a: number(a), b: number(b)}
	c.compare(0, len(a), 0, len(b), 0)
	return c.out
}

type comparison struct {
	a, b   []int
	out    []Hunk
	deeper int // how many lines were looked at beyond the usual depth
}

func (c *comparison) add(h Hunk) {
	if h.A == h.AEnd && h.B == h.BEnd {
		return
	}
	if n := len(c.out); n > 0 && c.out[n-1].AEnd == h.A && c.out[n-1].BEnd == h.B {
		c.out[n-1].AEnd, c.out[n-1].BEnd = h.AEnd, h.BEnd
		return
	}
	c.out = append(c.out, h)
}

// compare adds the hunks of a part. Lines that are there once on both sides are the
// best to go by, as a brace or an empty line is like any other: only what is between
// those is compared line by line.
func (c *comparison) compare(a, aEnd, b, bEnd, depth int) {
	for a < aEnd && b < bEnd && c.a[a] == c.b[b] {
		a, b = a+1, b+1
	}
	for a < aEnd && b < bEnd && c.a[aEnd-1] == c.b[bEnd-1] {
		aEnd, bEnd = aEnd-1, bEnd-1
	}
	if a == aEnd || b == bEnd {
		c.add(Hunk{a, aEnd, b, bEnd})
		return
	}
	if depth > usualDepth {
		c.deeper += aEnd - a + bEnd - b
	}
	var anchors [][2]int
	if c.deeper <= maxDeeper || depth <= usualDepth {
		anchors = c.anchors(a, aEnd, b, bEnd)
	}
	if len(anchors) == 0 {
		c.shortest(a, aEnd, b, bEnd)
		return
	}
	for _, p := range anchors {
		if p[0] < a {
			continue // the end of the part before went past it
		}
		c.compare(a, p[0], b, p[1], depth+1)
		a, b = p[0]+1, p[1]+1
	}
	c.compare(a, aEnd, b, bEnd, depth+1)
}

// anchors returns the most lines that are there once on both sides, in the same order.
func (c *comparison) anchors(a, aEnd, b, bEnd int) [][2]int {
	type seen struct{ a, b, inA, inB int }
	where := map[int]*seen{}
	for i := a; i < aEnd; i++ {
		s := where[c.a[i]]
		if s == nil {
			s = &seen{}
			where[c.a[i]] = s
		}
		s.a, s.inA = i, s.inA+1
	}
	for i := b; i < bEnd; i++ {
		if s := where[c.b[i]]; s != nil {
			s.b, s.inB = i, s.inB+1
		}
	}
	var all [][2]int
	for i := a; i < aEnd; i++ {
		if s := where[c.a[i]]; s.inA == 1 && s.inB == 1 {
			all = append(all, [2]int{s.a, s.b})
		}
	}
	// The longest run of them that goes up in b too.
	var ends []int // indexes into all, by the length of the run that ends there
	before := make([]int, len(all))
	for i, p := range all {
		n := sort.Search(len(ends), func(k int) bool { return all[ends[k]][1] >= p[1] })
		before[i] = -1
		if n > 0 {
			before[i] = ends[n-1]
		}
		if n == len(ends) {
			ends = append(ends, i)
		} else {
			ends[n] = i
		}
	}
	if len(ends) == 0 {
		return nil
	}
	var out [][2]int
	for i := ends[len(ends)-1]; i >= 0; i = before[i] {
		out = append(out, all[i])
	}
	slices.Reverse(out)
	return out
}

// shortest adds the hunks with the fewest lines, as E. Myers finds them.
func (c *comparison) shortest(a0, aEnd, b0, bEnd int) {
	n, m := aEnd-a0, bEnd-b0
	most := min(n+m, maxEdits)
	v := make([]int, 2*most+3)
	var trace [][]int
	found := -1
	for d := 0; d <= most && found < 0; d++ {
		// Only what this step can read of it.
		trace = append(trace, slices.Clone(v[most+1-d-1:most+1+d+2]))
		for k := -d; k <= d; k += 2 {
			x := v[most+1+k-1] + 1
			if k == -d || k != d && v[most+1+k-1] < v[most+1+k+1] {
				x = v[most+1+k+1]
			}
			y := x - k
			for x < n && y < m && x >= 0 && y >= 0 && c.a[a0+x] == c.b[b0+y] {
				x, y = x+1, y+1
			}
			v[most+1+k] = x
			if x >= n && y >= m {
				found = d
				break
			}
		}
	}
	if found < 0 {
		c.add(Hunk{a0, aEnd, b0, bEnd})
		return
	}
	var steps []Hunk
	x, y := n, m
	for d := found; d > 0; d-- {
		at := func(k int) int { return trace[d][k+d+1] }
		k := x - y
		prev := k - 1
		if k == -d || k != d && at(k-1) < at(k+1) {
			prev = k + 1
		}
		px := at(prev)
		py := px - prev
		if prev == k+1 {
			steps = append(steps, Hunk{a0 + px, a0 + px, b0 + py, b0 + py + 1})
		} else {
			steps = append(steps, Hunk{a0 + px, a0 + px + 1, b0 + py, b0 + py})
		}
		x, y = px, py
	}
	for _, h := range slices.Backward(steps) {
		c.add(h)
	}
}
