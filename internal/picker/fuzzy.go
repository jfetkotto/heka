// Package picker finds things to choose from, and those among them that fit
// what is typed.
package picker

import (
	"cmp"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/jfetkotto/heka/internal/worker"
)

// Pattern is what is typed to choose by. The words in it all have to fit, in
// any order. The characters of a word can be apart, unless it starts with '.
// ^ and $ stand for the start and the end, and ! for what must not be there. A
// word with a capital in it only fits text with the same capitals.
type Pattern struct {
	words []word
}

type word struct {
	text       string // in lower case, unless exactCase is set
	exactCase  bool
	together   bool // the characters have to follow each other
	start, end bool
	not        bool
}

// Parse reads a pattern. Anything can be one.
func Parse(s string) Pattern {
	var p Pattern
	for _, f := range strings.Fields(s) {
		var w word
		f, w.not = strings.CutPrefix(f, "!")
		f, w.together = strings.CutPrefix(f, "'")
		f, w.start = strings.CutPrefix(f, "^")
		if len(f) > 1 {
			f, w.end = strings.CutSuffix(f, "$")
		}
		if f == "" {
			continue // there is more to come
		}
		// Without these it would be nearly everything that must not be there.
		w.together = w.together || w.not || w.start || w.end
		w.exactCase = strings.ContainsFunc(f, func(c rune) bool { return c >= 'A' && c <= 'Z' })
		w.text = f
		p.words = append(p.words, w)
	}
	return p
}

// Empty reports whether everything fits.
func (p Pattern) Empty() bool { return len(p.words) == 0 }

// What a fit is worth. One character that fits is worth more than any place
// it can be in, and a gap costs less than that, so that fitting tightly and
// at the starts of words is what decides.
const (
	fits        = 16
	afterSlash  = 10
	afterMark   = 8 // such as _ or a space
	atCapital   = 7
	adjacent    = 6
	inName      = 30 // all of a word fits in the last part of a path
	gapStart    = 3
	gapFurther  = 1
	impossible  = -1 << 20
	maxItemSize = 4096 // the rest of a longer one is not looked at
)

// matcher has the memory that matching needs, to use again for the next item.
type matcher struct {
	ended, gapped []int // by character of the word
	// For finding the places: where the character that gapped is about is, and
	// for each byte and character where the character before it is.
	origin []int
	from   [][]int
}

// place is what it is worth to fit at an offset.
func place(s string, i int) int {
	if i == 0 {
		return afterSlash
	}
	switch before := s[i-1]; {
	case before == '/':
		return afterSlash
	case before == '_' || before == '-' || before == '.' || before == ' ' || before == ':':
		return afterMark
	case s[i] >= 'A' && s[i] <= 'Z' && before >= 'a' && before <= 'z':
		return atCapital
	}
	return 0
}

// same compares bytes, with c as the word has it. Characters beyond ASCII are
// several bytes, which come in the same order in the item if it has them, so
// they need nothing special but to be typed in the right case.
func (w *word) same(c, item byte) bool {
	if !w.exactCase && item >= 'A' && item <= 'Z' {
		item += 'a' - 'A'
	}
	return c == item
}

// score returns how well a word fits in s. With places set it also returns
// the offsets of the bytes it fits on.
func (m *matcher) score(w *word, s string, places *[]int) (int, bool) {
	if len(s) > maxItemSize {
		s = s[:maxItemSize]
	}
	if w.together {
		return w.scoreTogether(s, places)
	}
	// Most items do not have all the characters, which is quick to see.
	k := 0
	first := -1
	for i := 0; i < len(s) && k < len(w.text); i++ {
		if w.same(w.text[k], s[i]) {
			if k == 0 {
				first = i
			}
			k++
		}
	}
	if k < len(w.text) {
		return 0, false
	}

	// For each character of the word, ended is the best there is with it on
	// the current byte of s, and gapped with it somewhere before that.
	n := len(w.text)
	m.ended = slices.Grow(m.ended[:0], n)[:n]
	m.gapped = slices.Grow(m.gapped[:0], n)[:n]
	for k := range n {
		m.ended[k], m.gapped[k] = impossible, impossible
	}
	if places != nil {
		m.from = make([][]int, len(s))
		m.origin = make([]int, n)
	}
	best, bestAt := impossible, -1
	for i := first; i < len(s); i++ {
		if places != nil {
			m.from[i] = make([]int, n)
		}
		worth := place(s, i)
		// From the last character, as each needs what the one before it had at
		// the byte before this.
		for k := n - 1; k >= 0; k-- {
			now := impossible
			if w.same(w.text[k], s[i]) {
				if k == 0 {
					now = fits + worth
				} else {
					next, apart := m.ended[k-1]+max(worth, adjacent), m.gapped[k-1]+worth
					now = fits + max(next, apart)
					if places != nil {
						m.from[i][k] = i - 1
						if apart > next {
							m.from[i][k] = m.origin[k-1]
						}
					}
				}
			}
			further, start := m.gapped[k]-gapFurther, m.ended[k]-gapStart
			if places != nil && start >= further {
				m.origin[k] = i - 1
			}
			m.gapped[k] = max(further, start)
			m.ended[k] = now
		}
		if m.ended[n-1] > best {
			best, bestAt = m.ended[n-1], i
		}
	}
	if places != nil {
		for k, i := n-1, bestAt; k >= 0; k-- {
			*places = append(*places, i)
			i = m.from[i][k]
		}
	}
	return best, true
}

func (w *word) scoreTogether(s string, places *[]int) (int, bool) {
	best, at := impossible, -1
	for i := 0; i+len(w.text) <= len(s); i++ {
		if w.start && i > 0 {
			break
		}
		if w.end && i+len(w.text) != len(s) {
			continue
		}
		k := 0
		for k < len(w.text) && w.same(w.text[k], s[i+k]) {
			k++
		}
		if v := place(s, i); k == len(w.text) && v > best {
			best, at = v, i
		}
	}
	if at < 0 {
		return 0, false
	}
	if places != nil {
		for k := range len(w.text) {
			*places = append(*places, at+k)
		}
	}
	return best + len(w.text)*fits + (len(w.text)-1)*adjacent, true
}

// item returns how well a pattern fits an item.
func (m *matcher) item(p Pattern, s string, places *[]int) (int, bool) {
	total := 0
	for i := range p.words {
		w := &p.words[i]
		if w.not {
			if _, found := m.score(w, s, nil); found {
				return 0, false
			}
			continue
		}
		// The name of a file says more than the directories it is in.
		name := strings.LastIndexByte(s, '/') + 1
		if name > 0 && !w.start && !strings.Contains(w.text, "/") {
			had := 0
			if places != nil {
				had = len(*places)
			}
			if v, ok := m.score(w, s[name:], places); ok {
				total += v + inName
				if places != nil {
					for k := had; k < len(*places); k++ {
						(*places)[k] += name
					}
				}
				continue
			}
		}
		v, ok := m.score(w, s, places)
		if !ok {
			return 0, false
		}
		if name == 0 {
			v += inName
		}
		total += v
	}
	return total, true
}

// Places returns the offsets of the bytes in an item that a pattern fits on, in
// order.
func (p Pattern) Places(s string) []int {
	var m matcher
	var places []int
	if _, ok := m.item(p, s, &places); !ok {
		return nil
	}
	slices.Sort(places)
	return slices.Compact(places)
}

// Filter returns the indexes of the items that a pattern fits, the best first.
func Filter(items []string, p Pattern) []int {
	if p.Empty() {
		out := make([]int, len(items))
		for i := range out {
			out[i] = i
		}
		return out
	}
	type found struct{ index, score int }
	const chunk = 2000
	parts := make([][]found, (len(items)+chunk-1)/chunk)
	var wg sync.WaitGroup
	limit := make(chan struct{}, runtime.GOMAXPROCS(0))
	for n := range parts {
		limit <- struct{}{}
		wg.Go(func() {
			defer worker.Catch()
			defer func() { <-limit }()
			var m matcher
			for i := n * chunk; i < min((n+1)*chunk, len(items)); i++ {
				if v, ok := m.item(p, items[i], nil); ok {
					parts[n] = append(parts[n], found{i, v})
				}
			}
		})
	}
	wg.Wait()
	all := slices.Concat(parts...)
	slices.SortFunc(all, func(a, b found) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(len(items[a.index]), len(items[b.index])), cmp.Compare(a.index, b.index))
	})
	out := make([]int, len(all))
	for i, f := range all {
		out[i] = f.index
	}
	return out
}
