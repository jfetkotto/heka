package editor

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
)

// compile returns the regex for a pattern. Case only matters if there is an
// upper-case letter in it, and ^ and $ match at every line.
func compile(pattern string) (*regexp.Regexp, error) {
	flags := "(?m)"
	if !hasUpper(pattern) {
		flags = "(?im)"
	}
	re, err := regexp.Compile(flags + pattern)
	if err != nil {
		return nil, errors.New(strings.TrimPrefix(err.Error(), "error parsing regexp: "))
	}
	return re, nil
}

// unescaped returns a pattern without its escapes, so that the S of \S does
// not count as upper case.
func unescaped(pattern string) string {
	var sb strings.Builder
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '\\' {
			i++
			continue
		}
		sb.WriteByte(pattern[i])
	}
	return sb.String()
}

// promptSelect asks for a regex and selects its matches inside the selection,
// or with split what is between them. The result shows as it is typed.
func (e *Editor) promptSelect(split bool) {
	v := e.view
	before := v.sel
	label := "select:"
	if split {
		label = "split:"
	}
	size := 0
	for _, r := range before.Ranges() {
		size += r.Len()
	}
	try := func(pattern string) error {
		e.setSelection(v, before)
		if pattern == "" {
			return nil
		}
		re, err := newMatcher(pattern)
		if err != nil {
			return err
		}
		t := v.doc.text
		if !e.splitEach(func(r edit.Range) []edit.Range {
			var out []edit.Range
			at, from := r.From(), r.From()
			for _, m := range re.all(t.Text(r.From(), r.To()), -1) {
				a, b := from+m[0], from+m[1]
				switch {
				case !split && a < b:
					out = append(out, edit.Range{Anchor: a, Head: b})
				case split && a < b:
					if at < a {
						out = append(out, edit.Range{Anchor: at, Head: a})
					}
					at = b
				}
			}
			if split && at < r.To() {
				out = append(out, edit.Range{Anchor: at, Head: r.To()})
			}
			return out
		}) {
			return errors.New("nothing was selected")
		}
		return nil
	}
	e.prompt = &Prompt{
		Label: label,
		changed: func(p string) {
			if size <= 2*typedReach { // or each key would take too long
				_ = try(p)
			}
		},
		done: func(p string) {
			if p == "" {
				p = e.lastSearch()
			}
			err := try(p)
			if err == nil && p != "" {
				e.fail(e.registers.write(searchRegister, []string{p}))
			}
			e.fail(err)
		},
		cancel: func() { e.setSelection(v, before) },
	}
}

func (e *Editor) lastSearch() string {
	if v := e.registers.read(searchRegister); len(v) > 0 {
		return v[0]
	}
	return ""
}

// promptSearch asks for a regex and goes to its next match, which shows as it
// is typed.
func (e *Editor) promptSearch(back bool) {
	v := e.view
	before, top, skip, left, closed := v.sel, v.top, v.skip, v.left, v.doc.folded.closed
	version := v.doc.version
	restore := func() {
		if v.doc.version == version {
			v.doc.folded.set(closed) // some can have been opened to show a match
		}
		e.setSelection(v, before)
		v.top, v.skip, v.left = top, skip, left
	}
	label := "/"
	if back {
		label = "?"
	}
	e.prompt = &Prompt{
		Label: label,
		changed: func(p string) {
			restore()
			if p != "" {
				_ = e.search(p, back, true, 1)
			}
		},
		done: func(p string) {
			restore()
			if p == "" {
				p = e.lastSearch()
			}
			if p == "" {
				return
			}
			e.fail(e.registers.write(searchRegister, []string{p}))
			e.jump(func() { e.fail(e.search(p, back, false, 1)) })
		},
		cancel: restore,
	}
}

func (e *Editor) searchAgain(back bool) {
	p := e.lastSearch()
	if p == "" {
		e.fail(errors.New("there is nothing to search for yet"))
		return
	}
	e.fail(e.search(p, back, false, e.times()))
}

// search moves the primary range to the nth match after it, or before it. In
// select mode it adds the matches instead. It goes round at the ends. typing is set while
// the pattern can still become another.
func (e *Editor) search(pattern string, back, typing bool, n int) error {
	re, err := newMatcher(pattern)
	if err != nil {
		return err
	}
	v := e.view
	t := v.doc.text
	s := t.String()
	for range n {
		r := v.sel.Primary()
		m, wrapped := re.find(s, r, back, typing)
		if m == nil {
			return errors.New("no match for " + pattern)
		}
		if wrapped {
			e.say("went round the end of the file")
		}
		found := edit.Range{Anchor: m[0], Head: m[1]}
		if e.mode == Select {
			e.setSelection(v, v.sel.Add(found))
			continue
		}
		ranges := append([]edit.Range(nil), v.sel.Ranges()...)
		ranges[v.sel.PrimaryIndex()] = found
		e.setSelection(v, edit.Select(v.sel.PrimaryIndex(), ranges...))
	}
	return nil
}

// findMatch returns the match that comes next after r, or the last before it.
// Matches of nothing are passed over.
func findMatch(re *regexp.Regexp, s string, r edit.Range, back bool) (m []int, wrapped bool) {
	// All matches are looked for, not only from r on: the regexp package
	// cannot start in the middle and still see what ^ and \b need to.
	var first, last, before []int
	for _, m := range re.FindAllStringIndex(s, -1) {
		if m[0] == m[1] {
			continue
		}
		if first == nil {
			first = m
		}
		if !back && m[0] >= r.To() {
			return m, false
		}
		if m[1] <= r.From() {
			before = m
		}
		last = m
	}
	switch {
	case !back:
		return first, true
	case before != nil:
		return before, false
	}
	return last, true
}

// searchSelection makes the selected texts what n looks for.
func (e *Editor) searchSelection() {
	v := e.view
	var parts []string
	for _, r := range v.sel.Ranges() {
		p := regexp.QuoteMeta(v.doc.text.Text(r.From(), r.To()))
		if p != "" && !slices.Contains(parts, p) {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return
	}
	p := strings.Join(parts, "|")
	e.say("searching for %s", p)
	e.fail(e.registers.write(searchRegister, []string{p}))
}
