package editor

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/text"
)

// lookout finds the nth of something from a place on, such as a character, for one cursor after
// another. It keeps what it has come by, as the next cursor often has the same text before it: with
// a cursor on each line all of the text would be looked at once for each.
type lookout[T any] struct {
	// find returns those that start in a part of all places, in order.
	find  func(from, to int) []T
	start func(T) int
	end   int // of all places
	step  int // how much to look at first, which is more each time after that

	from, to int // the part that is known
	found    []T // what starts in it
}

// after returns the nth that starts at a place or after it.
func (l *lookout[T]) after(at, n int) (x T, ok bool) {
	if at < l.from || at > l.to {
		l.from, l.to, l.found = at, at, nil
	}
	for step := l.step; ; step *= 4 {
		if i := l.index(at) + n - 1; i < len(l.found) {
			return l.found[i], true
		}
		if l.to >= l.end {
			return x, false
		}
		to := min(l.to+step, l.end)
		l.found = append(l.found, l.find(l.to, to)...)
		l.to = to
	}
}

// before returns the nth that starts before a place, counting back from there.
func (l *lookout[T]) before(at, n int) (x T, ok bool) {
	// What is known further up is of use if it comes to that. If not, none of the cursors that
	// follow needs it.
	var above *lookout[T]
	if at < l.from || at > l.to {
		if at > l.to {
			known := *l
			above = &known
		}
		l.from, l.to, l.found = at, at, nil
	}
	for step := l.step; ; step *= 4 {
		if i := l.index(at) - n; i >= 0 {
			return l.found[i], true
		}
		if l.from <= 0 {
			return x, false
		}
		from := max(l.from-step, 0)
		if above != nil && from <= above.to {
			l.found = append(append(above.found, l.find(above.to, l.from)...), l.found...)
			l.from, above = above.from, nil
			continue
		}
		l.found = append(l.find(from, l.from), l.found...)
		l.from = from
	}
}

// index returns how many of those that are known start before a place.
func (l *lookout[T]) index(at int) int {
	i, _ := slices.BinarySearchFunc(l.found, at, func(x T, at int) int { return l.start(x) - at })
	return i
}

func itself(at int) int { return at }

// charsIn is for the places of a character. A line end of two is one, which starts at the first.
func charsIn(t text.Rope, c rune) *lookout[int] {
	return &lookout[int]{start: itself, end: t.Len(), step: 4 << 10, find: func(from, to int) (out []int) {
		at := boundary(t, from)
		s := t.Text(at, min(to+utf8.UTFMax, t.Len())) // the last can go on after it
		for {
			i := strings.IndexRune(s, c)
			if i < 0 {
				return out
			}
			start := at + i
			if c == '\n' && start > 0 && t.Byte(start-1) == '\r' {
				start--
			}
			if start >= to {
				return out
			}
			if start >= from && !(c == '\r' && start+1 < t.Len() && t.Byte(start+1) == '\n') {
				out = append(out, start)
			}
			_, size := utf8.DecodeRuneInString(s[i:])
			at, s = at+i+size, s[i+size:]
		}
	}}
}

// paragraphsIn is for the first lines of paragraphs, by their numbers.
func paragraphsIn(t text.Rope) *lookout[int] {
	return &lookout[int]{start: itself, end: t.Lines(), step: 64, find: func(from, to int) (out []int) {
		for line := from; line < to; line++ {
			if startsParagraph(t, line) {
				out = append(out, line)
			}
		}
		return out
	}}
}

// objectsIn is for the objects of a kind. To go through all of a large text for the next one would
// take a while.
func objectsIn(tree *syntax.Tree, kind string, size int) *lookout[syntax.Object] {
	return &lookout[syntax.Object]{start: func(o syntax.Object) int { return o.From }, end: size, step: 16 << 10, find: func(from, to int) []syntax.Object {
		return slices.DeleteFunc(tree.Objects(kind, from, to), func(o syntax.Object) bool { return o.From < from || o.From >= to })
	}}
}

// lineRuns has the runs of lines that are alike and next to each other, as those of a paragraph, for
// each to be gone through only once.
type lineRuns struct {
	alike func(line, other int) bool // for lines that are neighbours
	end   int                        // of all lines
	known [][2]int                   // the first and last line of each run, in order
}

// around returns the first and the last line of the run that a line is in.
func (l *lineRuns) around(line int) (first, last int) {
	i, ok := slices.BinarySearchFunc(l.known, line, func(run [2]int, line int) int {
		switch {
		case run[1] < line:
			return -1
		case run[0] > line:
			return 1
		}
		return 0
	})
	if !ok {
		first, last = line, line
		for first > 0 && l.alike(first-1, first) {
			first--
		}
		for last+1 < l.end && l.alike(last+1, last) {
			last++
		}
		l.known = slices.Insert(l.known, i, [2]int{first, last})
	}
	return l.known[i][0], l.known[i][1]
}
