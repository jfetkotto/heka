package editor

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// byteFinder looks for a pattern in the bytes of a dump, as those of a match can be in
// several rows. In the digits the pattern is of digits, and in the text it is a regex.
type byteFinder struct {
	next func(data []byte, r edit.Range, back, typing bool) (m []int, wrapped bool)
	all  func(data []byte) [][]int
}

// searchColumn returns the column that a selection is in, for what a pattern is about. One
// over several columns is taken for the digits.
func (h *hexView) searchColumn(t text.Rope, r edit.Range) hexColumn {
	if _, column := h.parts(r.Block(t)); column == textColumn {
		return textColumn
	}
	return digitColumn
}

func (h *hexView) finder(pattern string, column hexColumn) (*byteFinder, error) {
	if column == digitColumn || !utf8.ValidString(pattern) {
		l := h.layout
		if column == textColumn { // the bytes themselves, from the selection
			pattern = fmt.Sprintf("% x", regexpUnquote(pattern))
			l.Little = false
		}
		p, err := l.Pattern(pattern)
		if err != nil {
			return nil, fmt.Errorf("%w: g x goes to the text, to search in that", err)
		}
		return &byteFinder{func(data []byte, r edit.Range, back, _ bool) ([]int, bool) {
			if back {
				if m := p.Last(data, r.From()); m != nil {
					return m, false
				}
				return p.Last(data, len(data)), true
			}
			if m := p.Next(data, r.To()); m != nil {
				return m, false
			}
			return p.Next(data, 0), true
		}, p.All}, nil
	}
	re, err := newMatcher(pattern)
	if err != nil {
		return nil, err
	}
	re.bytes = true
	return &byteFinder{func(data []byte, r edit.Range, back, typing bool) ([]int, bool) {
		return re.find(string(data), r, back, typing)
	}, func(data []byte) [][]int {
		return slices.DeleteFunc(re.all(string(data), -1), func(m []int) bool { return m[0] == m[1] })
	}}, nil
}

// regexpUnquote is the opposite of regexp.QuoteMeta.
func regexpUnquote(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		sb.WriteByte(s[i])
	}
	return sb.String()
}

// bytesIn returns which bytes a range has something of.
func (h *hexView) bytesIn(r edit.Range) edit.Range {
	a := h.where(r.From()).at
	if r.Empty() {
		return edit.Point(a)
	}
	return edit.Range{Anchor: a, Head: min(max(h.where(r.To()-1).at+1, a), len(h.data))}
}

// shown returns the ranges that some bytes have in a column, at least one for each row.
func (h *hexView) shown(from, to int, column hexColumn) (out []edit.Range) {
	size := 2
	if column == textColumn {
		size = 1
	}
	var at []int
	for i := from; i < to; i++ {
		at = append(at, h.place(hexPlace{i, column, 0}))
	}
	slices.Sort(at) // little-endian groups are the other way round
	for _, p := range at {
		if n := len(out); n > 0 && p <= out[n-1].Head+1 && h.base.Byte(p-1) != '\n' {
			out[n-1].Head = p + size
			continue
		}
		out = append(out, edit.Range{Anchor: p, Head: p + size})
	}
	return out
}

// run returns the ranges around the primary one that are bytes in a row, as those of a match
// are over the end of a line: from which to before which, and the bytes.
func (h *hexView) run(sel edit.Selection) (first, last int, r edit.Range) {
	ranges := sel.Ranges()
	first = sel.PrimaryIndex()
	last = first + 1
	r = h.bytesIn(ranges[first])
	for first > 0 && !r.Empty() && h.bytesIn(ranges[first-1]).To() == r.From() {
		first--
		r.Anchor = h.bytesIn(ranges[first]).From()
	}
	for last < len(ranges) && !r.Empty() && h.bytesIn(ranges[last]).From() == r.To() {
		r.Head = h.bytesIn(ranges[last]).To()
		last++
	}
	return first, last, r
}

// searchBytes is search for a document in hex.
func (e *Editor) searchBytes(pattern string, back, typing bool, n int) error {
	v := e.view
	h := v.doc.hex
	if !h.since.Empty() {
		return h.bad
	}
	column := h.searchColumn(v.doc.text, v.sel.Primary())
	f, err := h.finder(pattern, column)
	if err != nil {
		return err
	}
	for range n {
		first, last, r := h.run(v.sel)
		m, wrapped := f.next(h.data, r, back, typing)
		if m == nil {
			return errors.New("no match for " + pattern)
		}
		if wrapped {
			e.say("went round the end of the file")
		}
		found := h.shown(m[0], m[1], column)
		if e.mode == Select {
			for _, r := range found {
				e.setSelection(v, v.sel.Add(r))
			}
			continue
		}
		ranges := slices.Clone(v.sel.Ranges())
		ranges = slices.Replace(ranges, first, last, found...)
		e.setSelection(v, edit.Select(first+len(found)-1, ranges...))
	}
	return nil
}

// selectBytes returns what of a range matches, or with split what is between that.
func (h *hexView) selectBytes(f *byteFinder, r edit.Range, column hexColumn, split bool) (out []edit.Range) {
	in := h.bytesIn(r)
	at := in.From()
	for _, m := range f.all(h.data[in.From():in.To()]) {
		a, b := in.From()+m[0], in.From()+m[1]
		if !split {
			out = append(out, h.shown(a, b, column)...)
			continue
		}
		out = append(out, h.shown(at, a, column)...)
		at = b
	}
	if split {
		out = append(out, h.shown(at, in.To(), column)...)
	}
	return out
}

// selectedPattern returns what finds the bytes that are selected.
func (h *hexView) selectedPattern(t text.Rope, sel edit.Selection) string {
	column := h.searchColumn(t, sel.Primary())
	var runs []edit.Range
	for _, r := range sel.Ranges() {
		b := h.bytesIn(r)
		if n := len(runs); n > 0 && b.From() <= runs[n-1].Head {
			runs[n-1].Head = max(b.To(), runs[n-1].Head)
			continue
		}
		runs = append(runs, b)
	}
	var parts []string
	for _, r := range runs {
		data := h.data[r.From():r.To()]
		p := fmt.Sprintf("% x", data)
		if column == textColumn {
			p = regexp.QuoteMeta(string(data))
		}
		if p != "" && !slices.Contains(parts, p) {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, "|")
}
