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
	type mark struct {
		edit.Change
		opens bool
	}
	var marks []mark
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
		marks = append(marks, mark{first, true}, mark{last, false})
	}
	if len(marks) == 0 {
		e.miss("there is no such pair around the selection")
		return
	}
	// Pairs can be inside each other, and several ranges inside one pair. A quote can end one
	// and begin the next: it does so again if it becomes another quote, and else it becomes two.
	slices.SortFunc(marks, func(a, b mark) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(btoi(a.opens), btoi(b.opens)))
	})
	var changes []edit.Change
	for _, m := range slices.Compact(marks) {
		n := len(changes)
		switch {
		case n == 0 || changes[n-1].From != m.From:
			changes = append(changes, m.Change)
		case changes[n-1].Text != m.Text:
			changes[n-1].Text += m.Text
		}
	}
	e.changeLines(changes)
	e.mode = Normal
}
