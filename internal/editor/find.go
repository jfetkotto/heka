package editor

import (
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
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
	// crlf is the pattern for a text with "\r\n" in it, if that is to be another one.
	crlf *regexp.Regexp
	// cr is set if the pattern has a \r of its own. Then the user knows what is there, and can
	// have it without the \n.
	cr bool
	// bytes is set if it is not for a text, and what it finds stays as it is.
	bytes bool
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
	m.crlf, m.cr = withCRLF(re)
	if pattern != "" && regexp.QuoteMeta(pattern) == pattern && !hasUpper(pattern) && strings.IndexFunc(pattern, func(r rune) bool { return r >= 0x80 }) < 0 {
		m.plain = pattern
	}
	return m, nil
}

// withCRLF returns a pattern in which $ also matches before "\r\n", as a line ends there, and
// a . is no part of that. It returns nil if there is neither, or if the pattern has a \r of
// its own, which it reports.
func withCRLF(re *regexp.Regexp) (crlf *regexp.Regexp, own bool) {
	tree, err := syntax.Parse(re.String(), syntax.Perl)
	if err != nil {
		return nil, false
	}
	changed := false
	var walk func(x *syntax.Regexp) *syntax.Regexp
	walk = func(x *syntax.Regexp) *syntax.Regexp {
		switch x.Op {
		case syntax.OpLiteral:
			own = own || slices.Contains(x.Rune, '\r')
		case syntax.OpEndLine:
			changed = true
			end := &syntax.Regexp{Op: syntax.OpLiteral, Rune: []rune{'\r'}}
			return &syntax.Regexp{Op: syntax.OpConcat, Sub: []*syntax.Regexp{{Op: syntax.OpQuest, Sub: []*syntax.Regexp{end}}, x}}
		case syntax.OpAnyCharNotNL:
			changed = true
			return &syntax.Regexp{Op: syntax.OpCharClass, Flags: x.Flags, Rune: []rune{0, '\n' - 1, '\n' + 1, '\r' - 1, '\r' + 1, unicode.MaxRune}}
		}
		for i, sub := range x.Sub {
			x.Sub[i] = walk(sub)
		}
		return x
	}
	tree = walk(tree)
	if own || !changed {
		return nil, own
	}
	if crlf, err = regexp.Compile(tree.String()); err != nil {
		return nil, false // then it is as it was
	}
	return crlf, false
}

// all returns the first n matches in a text, or all if n is less than none.
func (m *matcher) all(s string, n int) [][]int {
	list := m.each(s, n)
	enough := len(list) == n
	if list = m.whole(s, list); enough && len(list) < n {
		list = m.whole(s, m.each(s, -1)) // some were none
		list = list[:min(n, len(list))]
	}
	return list
}

// each is all, with matches that can begin or end inside of a character as it is seen.
func (m *matcher) each(s string, n int) [][]int {
	if m.plain != "" && len(s) >= largeText {
		return foldMatches(s, m.plain, n)
	}
	if m.crlf == nil || m.bytes || !strings.Contains(s, "\r\n") {
		return m.re.FindAllStringIndex(s, n)
	}
	return m.crlf.FindAllStringIndex(s, n)
}

// whole has matches begin and end between characters as they are seen: an accent can be one
// of its own to the regexp package, and so can both parts of "\r\n".
func (m *matcher) whole(s string, list [][]int) [][]int {
	inEnd := func(at int) bool { return !m.cr && 0 < at && at < len(s) && s[at] == '\n' && s[at-1] == '\r' }
	plain := func(at int) bool { return at == len(s) || s[at] < utf8.RuneSelf && !inEnd(at) } // nothing goes on there
	if m.bytes || !slices.ContainsFunc(list, func(x []int) bool { return !plain(x[0]) || !plain(x[1]) }) {
		return list
	}
	done := 0
	return slices.DeleteFunc(list, func(x []int) bool {
		if x[0] == x[1] {
			return false
		}
		// It is the \n that a line ends with, for a pattern as for everything else.
		if inEnd(x[0]) {
			x[0]--
		}
		if inEnd(x[1]) {
			if x[1]--; x[0] == x[1] {
				return true
			}
		}
		x[0], _ = characterAt(s, x[0])
		_, x[1] = characterAt(s, x[1])
		if x[0] < done {
			return true // the other part of the last one
		}
		done = x[1]
		return false
	})
}

// characterAt returns where a character as it is seen starts and ends that has a place inside
// of it, or the place itself if there is none.
func characterAt(s string, at int) (from, to int) {
	if at == 0 || at == len(s) || s[at] < utf8.RuneSelf {
		return at, at
	}
	c, _ := utf8.DecodeRuneInString(s[at:])
	if before, _ := utf8.DecodeLastRuneInString(s[:at]); text.Apart(before, c) {
		return at, at
	}
	const far = 1 << 10
	start, end := max(at-far, 0), min(at+far, len(s))
	for start > 0 && !utf8.RuneStart(s[start]) {
		start--
	}
	for end < len(s) && !utf8.RuneStart(s[end]) {
		end++
	}
	t := text.New(s[start:end])
	if from = t.PrevGrapheme(t.NextGrapheme(at - start)); start+from == at {
		return at, at
	}
	return start + from, start + t.NextGrapheme(from)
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
	if m.takesAll(s) {
		return findMatch(m.all(s, -1), r, back)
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

// takesAll reports whether all matches in a text are looked for to find one. The regexp package
// cannot start in the middle and still see what ^ and \b need to. In a large text only a part is
// looked at, if the pattern cannot ask for the start or the end of the text, which that has elsewhere.
func (m *matcher) takesAll(s string) bool {
	p := m.re.String()
	return len(s) < largeText || strings.Contains(p, `\A`) || strings.Contains(p, `\z`) || strings.Contains(p, "(?-")
}

// after returns the first match from a place on. It begins at the start of the line, as ^
// and \b depend on what is before.
func (m *matcher) after(s string, at int) []int {
	start := lineStartIn(s, at)
	for n := 16; ; n *= 8 {
		list := m.each(s[start:], n)
		more := len(list) == n
		for _, x := range m.whole(s[start:], list) {
			if a, b := start+x[0], start+x[1]; a < b && a >= at {
				return []int{a, b}
			}
		}
		if !more {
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
