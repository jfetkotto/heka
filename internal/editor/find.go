package editor

import (
	"regexp"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
)

const (
	// largeText is from where on a search only looks at as much as it needs. Below that it
	// goes through all of the text, which is exact also where matches could overlap.
	largeText = 1 << 20
	// typedReach is how far a search goes while its pattern is still being typed. That is
	// done again for each key, and return looks everywhere.
	typedReach = 8 << 20
)

// matcher finds a pattern.
type matcher struct {
	re *regexp.Regexp
	// plain is the pattern in lower case, if it is only ASCII characters that stand for
	// themselves in either case. The regexp package is slow with those.
	plain string
}

func newMatcher(pattern string) (*matcher, error) {
	re, err := compile(pattern)
	if err != nil {
		return nil, err
	}
	m := &matcher{re: re}
	if pattern != "" && regexp.QuoteMeta(pattern) == pattern && !hasUpper(pattern) && strings.IndexFunc(pattern, func(r rune) bool { return r >= 0x80 }) < 0 {
		m.plain = pattern
	}
	return m, nil
}

// all returns the first n matches in a text, or all if n is less than none.
func (m *matcher) all(s string, n int) [][]int {
	if m.plain == "" || len(s) < largeText {
		return m.re.FindAllStringIndex(s, n)
	}
	return foldMatches(s, m.plain, n)
}

// foldMatches returns the first n places of ASCII characters in lower case in a text, in
// either case, or all if n is less than none.
func foldMatches(s, plain string, n int) (out [][]int) {
	lower, upper := plain[0], plain[0]
	if 'a' <= lower && lower <= 'z' {
		upper -= 'a' - 'A'
	}
	next := func(from int, c byte) int {
		if i := strings.IndexByte(s[from:], c); i >= 0 {
			return from + i
		}
		return len(s)
	}
	// Where each case of the first character is next. These are kept from one match to the
	// next, as one case may be far off or nowhere, and is not to be looked for each time.
	a, b := next(0, lower), len(s)
	if upper != lower {
		b = next(0, upper)
	}
	done := 0 // the end of the last match
	for n < 0 || len(out) < n {
		i := min(a, b)
		end := i + len(plain)
		if end > len(s) {
			break
		}
		if i >= done && strings.EqualFold(s[i:end], plain) {
			out, done = append(out, []int{i, end}), end
		}
		if i == a {
			a = next(i+1, lower)
		} else {
			b = next(i+1, upper)
		}
	}
	return out
}

// find returns the match that comes next after r, or the last before it, going round at
// the ends. Matches of nothing are passed over. With typing set it does not go far.
func (m *matcher) find(s string, r edit.Range, back, typing bool) (found []int, wrapped bool) {
	if len(s) < largeText || m.whole() {
		return findMatch(m.re, s, r, back)
	}
	from, to := 0, len(s)
	if typing {
		from, to = lineStartIn(s, max(r.From()-typedReach, 0)), lineEndIn(s, min(r.To()+typedReach, len(s)))
	}
	if back {
		if found = m.before(s, from, r.From()); found == nil && !typing {
			return m.before(s, 0, len(s)), true
		}
		return found, false
	}
	if found = m.after(s[:to], r.To()); found == nil && !typing {
		return m.after(s, 0), true
	}
	return found, false
}

// whole reports whether a pattern can ask for the start or the end of the text, which a
// part of it has elsewhere.
func (m *matcher) whole() bool {
	p := m.re.String()
	return strings.Contains(p, `\A`) || strings.Contains(p, `\z`) || strings.Contains(p, "(?-")
}

// after returns the first match from a place on. It begins at the start of the line, as ^
// and \b depend on what is before.
func (m *matcher) after(s string, at int) []int {
	start := lineStartIn(s, at)
	for n := 16; ; n *= 8 {
		list := m.all(s[start:], n)
		for _, x := range list {
			if a, b := start+x[0], start+x[1]; a < b && a >= at {
				return []int{a, b}
			}
		}
		if len(list) < n {
			return nil
		}
	}
}

// before returns the last match that ends by a place, and starts from another one on.
func (m *matcher) before(s string, from, at int) []int {
	end := lineEndIn(s, at)
	for size := largeText; ; size *= 4 {
		start := from
		if end-size > from {
			start = max(lineStartIn(s, end-size), from)
		}
		list := m.all(s[start:end], -1)
		for i := len(list) - 1; i >= 0; i-- {
			if a, b := start+list[i][0], start+list[i][1]; a < b && b <= at {
				return []int{a, b}
			}
		}
		if start == from {
			return nil
		}
	}
}

func lineStartIn(s string, at int) int { return strings.LastIndexByte(s[:at], '\n') + 1 }

// lineEndIn returns the end of the line that a place is in, with its line ending.
func lineEndIn(s string, at int) int {
	if i := strings.IndexByte(s[at:], '\n'); i >= 0 {
		return at + i + 1
	}
	return len(s)
}
