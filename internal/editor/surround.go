package editor

import (
	"cmp"
	"slices"

	"github.com/jfetkotto/heka/internal/edit"
)

// surroundAdd puts a pair of the next character typed around each range, and
// selects it too, so that another goes around that.
func (e *Editor) surroundAdd() {
	e.onChar = func(c rune) {
		if c < ' ' {
			return
		}
		a, b := pairOf(c)
		opening, closing := string(a), string(b)
		v := e.view
		var changes []edit.Change
		var after []edit.Range
		moved := 0
		for _, r := range v.sel.Ranges() {
			changes = append(changes,
				edit.Change{From: r.From(), To: r.From(), Text: opening},
				edit.Change{From: r.To(), To: r.To(), Text: closing})
			from := r.From() + moved
			moved += len(opening) + len(closing)
			after = append(after, directed(edit.Range{Anchor: from, Head: r.To() + moved}, r))
		}
		cs, err := edit.NewChangeSet(v.doc.text.Len(), changes...)
		if err != nil {
			e.fail(err)
			return
		}
		e.apply(cs, edit.Select(v.sel.PrimaryIndex(), after...))
		e.mode = Normal
	}
}

// surroundDelete deletes the pair of the next character typed that is around
// each range, or the nearest pair of any kind for m.
func (e *Editor) surroundDelete() {
	n := e.times()
	e.onChar = func(c rune) { e.changePairs(c, n, "", "") }
}

// surroundReplace puts a pair of the second character typed in the place of
// one of the first.
func (e *Editor) surroundReplace() {
	n := e.times()
	e.onChar = func(c rune) {
		e.onChar = func(to rune) {
			if to >= ' ' {
				a, b := pairOf(to)
				e.changePairs(c, n, string(a), string(b))
			}
		}
	}
}

// changePairs replaces both ends of the pairs around the ranges.
func (e *Editor) changePairs(c rune, n int, opening, closing string) {
	t := e.view.doc.text
	pairs := e.pairs()
	var changes []edit.Change
	for _, r := range e.view.sel.Ranges() {
		p, ok := pairs.around(r, c, n)
		if !ok {
			continue
		}
		_, size := t.Rune(p.From())
		first := edit.Change{From: p.From(), To: p.From() + size, Text: opening}
		_, size = t.RuneBefore(p.To())
		last := edit.Change{From: p.To() - size, To: p.To(), Text: closing}
		if c == '\n' { // a line can end with "\r\n"
			first.From, last.From = t.PrevGrapheme(first.To), t.PrevGrapheme(last.To)
		}
		changes = append(changes, first, last)
	}
	if len(changes) == 0 {
		e.miss("there is no such pair around the selection")
		return
	}
	// Pairs can be inside each other, and several ranges inside one pair.
	slices.SortFunc(changes, func(a, b edit.Change) int { return cmp.Compare(a.From, b.From) })
	e.changeLines(slices.Compact(changes))
	e.mode = Normal
}
