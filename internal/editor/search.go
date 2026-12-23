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

// matchUse is what to do with the matches of a regex in the selection.
type matchUse int

const (
	selectMatches matchUse = iota
	splitAtMatches
	keepMatching // the ranges that have one, as they are
	removeMatching
)

var matchLabels = [...]string{"select:", "split:", "keep:", "remove:"}

func nothingLeft(use matchUse) error {
	switch use {
	case keepMatching:
		return errors.New("no selection matches")
	case removeMatching:
		return errors.New("every selection matches, so none would be left")
	}
	return errors.New("nothing was selected")
}

// filtered returns a range if it is to stay, going by whether something in it matches.
func filtered(r edit.Range, matches bool, use matchUse) []edit.Range {
	if matches == (use == keepMatching) {
		return []edit.Range{r}
	}
	return nil
}

// promptSelect asks for a regex, and selects its matches inside the selection, what is between
// them, or the ranges with or without one. The result shows as it is typed.
func (e *Editor) promptSelect(use matchUse) {
	v := e.view
	before := hold(v)
	split, filters := use == splitAtMatches, use >= keepMatching
	size := 0
	for _, r := range before.sel.Ranges() {
		size += r.Len()
	}
	try := func(pattern string) error {
		if !before.back(e) || pattern == "" {
			return nil
		}
		if h := v.doc.hex; h != nil {
			column := h.searchColumn(v.doc.text, before.sel.Primary())
			f, err := h.finder(pattern, column)
			if err != nil {
				return err
			}
			if !e.splitEach(func(r edit.Range) []edit.Range {
				if filters {
					return filtered(r, len(h.selectBytes(f, r, column, false)) > 0, use)
				}
				return h.selectBytes(f, r, column, split)
			}) {
				return nothingLeft(use)
			}
			return nil
		}
		re, err := newMatcher(pattern)
		if err != nil {
			return err
		}
		t := v.doc.text
		if !e.splitEach(func(r edit.Range) []edit.Range {
			if filters {
				return filtered(r, len(re.all(t.Text(r.From(), r.To()), 1)) > 0, use)
			}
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
			return nothingLeft(use)
		}
		return nil
	}
	in, ok := e.searchIn()
	if !ok {
		return
	}
	e.prompt = &Prompt{
		Label: in + matchLabels[use],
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
		cancel: func() { before.back(e) },
		before: before,
	}
}

func (e *Editor) lastSearch() string {
	if v := e.registers.values[searchRegister]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// promptSearch asks for a regex and goes to its next match, which shows as it
// is typed.
func (e *Editor) promptSearch(back bool) {
	v := e.view
	before, top, skip, left, lead, closed := hold(v), v.top, v.skip, v.left, v.lead, v.doc.folded.closed
	marked := e.matched
	restore := func() {
		e.matched = marked
		if before.back(e) && before.same() {
			v.doc.folded.set(closed) // some can have been opened to show a match
			v.top, v.skip, v.left, v.lead = top, skip, left, lead
		}
	}
	label := "/"
	if back {
		label = "?"
	}
	in, ok := e.searchIn()
	if !ok {
		return
	}
	e.prompt = &Prompt{
		Label: in + label,
		changed: func(p string) {
			restore()
			if p != "" {
				_ = e.search(p, back, true, 1)
				e.markMatches(p)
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
			e.markMatches(p)
			e.jump(func() { e.fail(e.search(p, back, false, 1)) })
		},
		cancel: restore,
		before: before,
	}
}

// searchIn returns what to say in a prompt of what a pattern is for: in hex it depends on
// the column. ok is false if there is nothing to search in, as the dump is not right.
func (e *Editor) searchIn() (in string, ok bool) {
	h := e.view.doc.hex
	switch {
	case h == nil:
		return "", true
	case !h.since.Empty():
		e.fail(h.bad)
		return "", false
	case h.searchColumn(e.view.doc.text, e.view.sel.Primary()) == textColumn:
		return "text ", true
	}
	return "hex ", true
}

func (e *Editor) searchAgain(back bool) {
	p := e.lastSearch()
	if p == "" {
		e.fail(errors.New("there is nothing to search for yet"))
		return
	}
	e.markMatches(p)
	e.fail(e.search(p, back, false, e.times()))
}

// search moves the primary range to the nth match after it, or before it. In
// select mode it adds the matches instead. It goes round at the ends. typing is set while
// the pattern can still become another.
func (e *Editor) search(pattern string, back, typing bool, n int) error {
	if e.view.doc.hex != nil {
		return e.searchBytes(pattern, back, typing, n)
	}
	re, err := newMatcher(pattern)
	if err != nil {
		return err
	}
	v := e.view
	t := v.doc.text
	s := t.String()
	find := func(r edit.Range) ([]int, bool) { return re.find(s, r, back, typing) }
	if n > 1 && re.takesAll(s) {
		all := re.all(s, -1)
		find = func(r edit.Range) ([]int, bool) { return findMatch(all, r, back) }
	}
	// Where it has been before it only goes round from there. was is looked for longer
	// each time, to find rounds of any length.
	was, since, limit := v.sel, 0, 1
	for ; n > 0; n-- {
		if since > 0 && v.sel.Equal(was) {
			if n %= since; n == 0 {
				break
			}
		}
		if since == limit {
			was, since, limit = v.sel, 0, 2*limit
		}
		since++
		r := v.sel.Primary()
		m, wrapped := find(r)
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

// findMatch returns the one of all matches that comes next after r, or the last before it.
// Matches of nothing are passed over.
func findMatch(all [][]int, r edit.Range, back bool) (m []int, wrapped bool) {
	var first, last, before []int
	for _, m := range all {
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
	p := strings.Join(parts, "|")
	if h := v.doc.hex; h != nil && h.since.Empty() {
		p = h.selectedPattern(v.doc.text, v.sel)
	}
	if p == "" {
		return
	}
	e.say("searching for %s", p)
	e.markMatches(p)
	e.fail(e.registers.write(searchRegister, []string{p}))
}
