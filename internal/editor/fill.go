package editor

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/snippet"
	"github.com/jfetkotto/heka/internal/text"
)

// fill is a snippet being filled in. Each of its stops can be in several places,
// which get a cursor each, so all of them have what is typed.
type fill struct {
	view  *View
	doc   *Document
	stops [][]stopAt
	at    int
	// fresh is set while the text of the stop is what the snippet has there,
	// which the next that is typed takes the place of.
	fresh bool
	outer *fill // the one that this was put in, to go on with after it
	// copied is the place of the current stop that is being given what is in the one before it, or 0.
	copied int
}

// stopAt is one place of a stop. There can have been several cursors, each with
// a snippet of its own.
type stopAt struct {
	from, to    int
	order, last int // as in snippet.Part
	cursor      int
}

// change keeps the stops where they are. What is typed at the current one is in
// it, and so not in others that only touch it.
func (f *fill) change(c edit.ChangeSet) {
	now := slices.Clone(f.stops[f.at])
	typed := func(i int) bool { // whether it is in that place of the current one
		if f.copied > 0 {
			return i == f.copied
		}
		return i == 0 || !shareCursor(now[i-1], now[i])
	}
	for i, stop := range f.stops {
		for j, q := range stop {
			from, to := edit.Before, edit.Before
			for k, p := range now {
				if p.cursor != q.cursor || i == f.at && k == j || !typed(k) {
					continue
				}
				if p.order < q.order && p.to == q.from {
					from = edit.After
				}
				if p.order > q.order && p.order <= q.last {
					to = edit.After // it is in this one
				}
			}
			if i == f.at && typed(j) {
				to = edit.After
			}
			q.from = c.MapPos(q.from, from)
			q.to = max(c.MapPos(q.to, to), q.from)
			stop[j] = q
		}
	}
}

// shareCursor reports whether there is only one cursor for two places of a stop that follow each
// other, as there is nothing between them or in the second. What is typed is in the first then.
func shareCursor(p, q stopAt) bool {
	return p.cursor == q.cursor && p.to == q.from && q.from == q.to
}

// splitStop gives such places a cursor each as soon as something is typed: in $1$1 both are to have
// it.
func (e *Editor) splitStop() {
	f, v := e.fill, e.view
	if f == nil || f.view != v || f.doc != v.doc || e.mode != Insert {
		return
	}
	stop := f.stops[f.at]
	for i := 1; i < len(stop); i++ {
		p, q := stop[i-1], stop[i]
		if !shareCursor(p, q) || p.from == p.to {
			continue
		}
		t := v.doc.text
		s := t.Text(p.from, p.to)
		c, err := edit.NewChangeSet(t.Len(), edit.Change{From: q.from, To: q.from, Text: s})
		if err != nil {
			return
		}
		first := p.from // where a cursor in it can be, and not in one before it that ends there
		if i > 1 && stop[i-2].cursor == p.cursor && stop[i-2].to == p.from {
			first++
		}
		var ranges, more []edit.Range
		for _, r := range v.sel.Ranges() {
			ranges = append(ranges, edit.Range{Anchor: c.MapPos(r.Anchor, edit.Before), Head: c.MapPos(r.Head, edit.Before)})
			if first <= r.Head && r.Head <= p.to {
				more = append(more, edit.Point(q.from+r.Head-p.from))
			}
		}
		// With several cursors in it, it is what all of them have got: a completion in the place of
		// all that was there leaves nothing to tell where one ends.
		if len(more) > 1 {
			n := 1
			for i+n < len(stop) && shareCursor(p, stop[i+n]) {
				n++
			}
			if size := len(s) / n; s == strings.Repeat(s[:size], n) {
				for k := range n {
					stop[i-1+k].from, stop[i-1+k].to = p.from+k*size, p.from+(k+1)*size
				}
			}
			continue
		}
		f.copied = i
		e.apply(c, edit.Select(v.sel.PrimaryIndex(), append(ranges, more...)...))
		f.copied = 0
	}
}

// goToStop selects a stop. At the last one the snippet is done, unless there is
// something in it to type over.
func (e *Editor) goToStop(i int) {
	f := e.fill
	f.at, f.fresh = i, false
	var ranges []edit.Range
	primary, found := 0, false
	for n, p := range f.stops[i] {
		if p.cursor == 0 && !found {
			primary, found = n, true
		}
		f.fresh = f.fresh || p.from < p.to
		ranges = append(ranges, edit.Range{Anchor: p.from, Head: p.to})
	}
	e.setSelection(f.view, edit.Select(primary, ranges...))
	if i == len(f.stops)-1 && !f.fresh {
		e.fill = f.outer
	}
}

// nextStop goes to another stop of the snippet being filled in. It reports
// whether there is one, which there is not if the cursor has left it.
func (e *Editor) nextStop(by int) bool {
	for e.fill != nil {
		f := e.fill
		at := e.view.sel.Primary().Head
		if f.view != e.view || !slices.ContainsFunc(f.stops[f.at], func(p stopAt) bool { return p.from <= at && at <= p.to }) {
			e.fill = nil
			break
		}
		if i := f.at + by; i < len(f.stops) {
			e.goToStop(max(i, 0))
			return true
		}
		e.fill = f.outer
	}
	return false
}

// typeOver deletes what the snippet has at the stop, if nothing was typed there
// yet. It reports whether it did.
func (e *Editor) typeOver() bool {
	f := e.fill
	if f == nil || !f.fresh {
		return false
	}
	f.fresh = false
	e.change(func(_ int, r edit.Range) (edit.Change, func(int) edit.Range) {
		return edit.Change{From: r.From(), To: r.To()}, edit.Point
	})
	return true
}

// endFill leaves one cursor for each that there was before the snippet.
func (e *Editor) endFill() {
	f := e.fill
	if f == nil {
		return
	}
	e.fill = nil
	if f.view != e.view {
		return
	}
	first := map[int]stopAt{}
	for _, p := range f.stops[f.at] {
		if o, ok := first[p.cursor]; !ok || p.order < o.order {
			first[p.cursor] = p
		}
	}
	var ranges []edit.Range
	for _, r := range e.view.sel.Ranges() {
		for _, p := range first {
			if p.from <= r.Head && r.Head <= p.to {
				ranges = append(ranges, edit.Point(r.Head))
				break
			}
		}
	}
	if len(ranges) > 0 {
		e.setSelection(e.view, edit.Select(0, ranges...))
	}
}

// accepted is what was chosen to be put in. It is remembered in place of the
// keys that chose it, as a server could have something else for them next time.
type accepted struct {
	text          string
	snippet       bool
	asIs          bool // whether it stays as it is indented
	path          bool
	before, after string // what is around the cursor that it takes the place of
	again         bool   // it was put in once, and there can be something else there now
	// edits are made elsewhere, the first time only.
	edits func(d *Document) []edit.Change
	// rest is done after that, also once. It can be nil.
	rest func()
}

// accept puts in what was chosen at each cursor.
func (e *Editor) accept(a *accepted) {
	v := e.view
	d := v.doc
	t := d.text
	if e.fill != nil {
		e.fill.fresh = false
	}
	var stops [][]stopAt
	done, primary := 0, v.sel.PrimaryIndex()
	e.change(func(i int, r edit.Range) (edit.Change, func(int) edit.Range) {
		from, to := r.Head-len(a.before), r.Head+len(a.after)
		start := t.LineStart(t.Line(r.Head))
		switch {
		case from >= 0 && t.Text(from, r.Head) == a.before:
		case a.again:
			from = sameBefore(t, r.Head, a.before)
		default: // another cursor
			from = start + wordBefore(t.Text(start, r.Head))
		}
		if to > t.Len() || t.Text(r.Head, to) != a.after {
			to = r.Head
		}
		from, to = max(from, done), max(to, done)
		done = to
		s := snippet.Snippet{Text: d.withEnds(a.text)}
		if !a.asIs {
			s.Text = d.fitText(a.text, leadingSpace(t, start, r.Head))
		}
		if a.snippet {
			s = snippet.Parse(s.Text, e.snippetVariable)
		} else if to == r.Head {
			return insertAt(r, from, s.Text)
		}
		return edit.Change{From: from, To: to, Text: s.Text}, func(at int) edit.Range {
			if stops == nil && a.snippet {
				stops = make([][]stopAt, len(s.Stops))
			}
			cursor := i + 1
			if i == primary {
				cursor = 0
			}
			for j, stop := range s.Stops {
				for _, p := range stop.Parts {
					stops[j] = append(stops[j], stopAt{at + p.From, at + p.To, p.Order, p.Last, cursor})
				}
			}
			return edit.Point(at + len(s.Text))
		}
	})
	if stops != nil {
		e.fill = &fill{view: v, doc: d, stops: stops, outer: e.fill}
	}
	if a.edits != nil {
		if changes := a.edits(d); len(changes) > 0 {
			e.changeLines(changes)
		}
		a.edits = nil
	}
	if a.rest != nil {
		a.rest()
		a.rest = nil
	}
	if stops != nil {
		e.goToStop(0)
	}
	a.again = true
	// For the next character to line up what has just been put in, such as end.
	c := []rune(a.text)
	e.typedWord = !a.snippet && len(c) > 0 && classify(c[len(c)-1]) == wordChar
}

// sameBefore returns from where on the text before an offset is the same as the end of another.
// When a completion is repeated that has what was typed for it, and not what was there before.
func sameBefore(t text.Rope, at int, s string) int {
	for at > 0 {
		before := t.PrevGrapheme(at)
		rest, ok := strings.CutSuffix(s, t.Text(before, at))
		if !ok {
			break
		}
		at, s = before, rest
	}
	return at
}

// wordBefore returns where the word begins that a text ends in. A mark goes with what is before it,
// which can be an emoji.
func wordBefore(s string) int {
	word := s[len(strings.TrimRightFunc(s, func(c rune) bool { return classify(c) == wordChar })):]
	return len(s) - len(strings.TrimLeftFunc(word, unicode.IsMark))
}

// fitText gives a text the line ends and the indentation of the document, and
// moves the lines after the first in as far as the one that it goes in.
func (d *Document) fitText(s, indent string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, l := range lines[1:] {
		if l == "" {
			continue
		}
		rest := strings.TrimLeft(l, "\t")
		lines[i+1] = indent + strings.Repeat(d.indent, len(l)-len(rest)) + rest
	}
	return strings.Join(lines, d.eol)
}

// snippetVariable returns what the names that VS Code has stand for.
func (e *Editor) snippetVariable(name string) (string, bool) {
	d := e.view.doc
	at := e.view.sel.Primary().Head
	line := d.text.Line(at)
	whole := d.text.Text(d.text.LineStart(line), d.text.LineEnd(line))
	base := ""
	if d.path != "" {
		base = filepath.Base(d.path)
	}
	switch name {
	case "TM_FILENAME":
		return base, true
	case "TM_FILENAME_BASE":
		return strings.TrimSuffix(base, filepath.Ext(base)), true
	case "TM_FILEPATH":
		return d.path, true
	case "TM_DIRECTORY":
		if d.path == "" {
			return "", true
		}
		return filepath.Dir(d.path), true
	case "TM_LINE_INDEX":
		return strconv.Itoa(line), true
	case "TM_LINE_NUMBER":
		return strconv.Itoa(line + 1), true
	case "TM_CURRENT_LINE":
		return whole, true
	case "TM_CURRENT_WORD":
		before := whole[:at-d.text.LineStart(line)]
		return before[wordBefore(before):], true
	case "TM_SELECTED_TEXT", "CLIPBOARD":
		return "", true
	}
	if layout, ok := map[string]string{
		"CURRENT_YEAR": "2006", "CURRENT_YEAR_SHORT": "06", "CURRENT_MONTH": "01", "CURRENT_MONTH_NAME": "January", "CURRENT_MONTH_NAME_SHORT": "Jan",
		"CURRENT_DATE": "02", "CURRENT_DAY_NAME": "Monday", "CURRENT_DAY_NAME_SHORT": "Mon",
		"CURRENT_HOUR": "15", "CURRENT_MINUTE": "04", "CURRENT_SECOND": "05",
	}[name]; ok {
		return time.Now().Format(layout), true
	}
	return "", false
}

// since maps an offset in an older version of the document to the text as it is
// now. It reports whether that version is still known.
func (d *Document) since(version int) (func(off int, side edit.Side) int, text.Rope, bool) {
	if version == d.version {
		return func(off int, _ edit.Side) int { return off }, d.text, true
	}
	i := slices.IndexFunc(d.past, func(p past) bool { return p.version == version })
	if i < 0 {
		return nil, text.Rope{}, false
	}
	later := d.past[i:]
	return func(off int, side edit.Side) int {
		for _, p := range later {
			off = p.change.MapPos(off, side)
		}
		return off
	}, later[0].text, true
}

// overtypes sees to a command that finds the text of a snippet as it is there
// selected. It reports whether that was all there is to do.
func (e *Editor) overtypes(command string) bool {
	f := e.fill
	if f == nil || !f.fresh {
		return false
	}
	switch command {
	case "insert_tab", "prev_snippet_stop", "normal_mode", "completion", "commit_undo_checkpoint":
		return false
	case "insert_newline", "insert_register":
		e.typeOver()
		return false
	}
	if strings.HasPrefix(command, "delete_") {
		return e.typeOver()
	}
	f.fresh = false
	e.setSelection(e.view, e.view.sel.Transform(func(r edit.Range) edit.Range { return edit.Point(r.Head) }))
	return false
}
