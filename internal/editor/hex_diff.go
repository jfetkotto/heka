package editor

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"

	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/hexdump"
)

// beforeHex is how a document was before a comparison showed it in hex, to go back to.
type beforeHex struct {
	hex    *hexdump.Layout // nil if it was a text
	last   *hexdump.Layout
	layout hexdump.Layout // what it got for the comparison
}

func beforeOf(all []*beforeHex, i int) *beforeHex {
	if all == nil {
		return nil
	}
	return all[i]
}

// hexTogether shows documents in hex if one of them is, or is not text, all in the same
// layout for their rows to have the same bytes. It returns how each was, or nil.
func (e *Editor) hexTogether(docs []*Document, main int) ([]*beforeHex, error) {
	if !slices.ContainsFunc(docs, func(d *Document) bool { return d.hex != nil || notText(d.text) }) {
		return nil, nil
	}
	l := e.lastHexLayout(docs[main])
	for _, d := range docs {
		if d.hex != nil && docs[main].hex == nil {
			l = d.hex.layout
		}
	}
	// What the user has chosen stays, but the usual rows can be too long for two of them.
	if l == e.lastHexLayout(&Document{}) && l.Row > 8 && e.view.W > 0 {
		rows := 0
		for _, d := range docs {
			rows = max(rows, d.fileSize()/l.Row+1)
		}
		gutter := max(len(strconv.Itoa(rows)), 3) + 2
		if gutter+len(l.AppendRow(nil, 0, make([]byte, l.Row))) > (e.view.W-1)/2 {
			l.Row = 8
		}
	}
	was := make([]*beforeHex, len(docs))
	for i, d := range docs {
		b := &beforeHex{last: d.lastHex, layout: l}
		var err error
		switch h := d.hex; {
		case (h == nil || h.layout != l) && e.comparing(d):
			err = errCompared // in another view, where the other side would stay as it is
		case h != nil:
			old := h.layout
			b.hex = &old
			err = e.layAs(d, l)
		default:
			err = e.dumped(d, l)
		}
		if err != nil {
			for k := range i {
				e.hexBefore(docs[k], was[k])
			}
			return nil, fmt.Errorf("%s: %w", d.Name(), err)
		}
		was[i] = b
	}
	return was, nil
}

// fileSize returns about how many bytes the file has.
func (d *Document) fileSize() int {
	if d.hex != nil {
		return len(d.hex.data)
	}
	return d.text.Len()
}

// hexBefore shows a document as it was before it was compared, unless the user has chosen
// another layout since. A dump that was changed keeps the layout that its history is of.
func (e *Editor) hexBefore(d *Document, was *beforeHex) {
	switch {
	case was == nil || d.hex == nil || d.fixed:
	case was.hex == nil:
		if err := e.showText(d); err != nil {
			e.fail(err)
			return
		}
		if d.lastHex != nil && *d.lastHex == was.layout {
			d.lastHex = was.last
		}
	case d.hex.layout == was.layout && d.history.At() == 0:
		if err := e.layAs(d, *was.hex); err != nil {
			e.fail(err)
			return
		}
		d.lastHex = was.last
	}
}

// rowHunks returns what makes the rows of one dump of those of another, whatever their
// offsets. Files of the same size are compared byte by byte, as nothing has moved.
func rowHunks(a, b *hexView) (out []diff.Hunk) {
	if len(a.data) != len(b.data) || !slices.Equal(a.starts, b.starts) {
		return diff.Hunks(a.rowBytes(), b.rowBytes())
	}
	for r := range a.rows() {
		if bytes.Equal(a.data[a.starts[r]:a.starts[r+1]], b.data[b.starts[r]:b.starts[r+1]]) {
			continue
		}
		if n := len(out); n > 0 && out[n-1].AEnd == r {
			out[n-1].AEnd, out[n-1].BEnd = r+1, r+1
			continue
		}
		out = append(out, diff.Hunk{A: r, AEnd: r + 1, B: r, BEnd: r + 1})
	}
	return out
}

// rowBytes returns the bytes of each row.
func (h *hexView) rowBytes() []string {
	s := string(h.data)
	out := make([]string, h.rows())
	for r := range out {
		out[r] = s[h.starts[r]:h.starts[r+1]]
	}
	return out
}

// differing returns where the bytes of a row are that are not the same in a row of another
// dump, in both columns. There are none if all of them differ.
func (h *hexView) differing(row int, other *hexView, o int) (out []edit.Range) {
	if !h.since.Empty() || !other.since.Empty() || row >= h.rows() || o >= other.rows() {
		return nil
	}
	a, b := h.data[h.starts[row]:h.starts[row+1]], other.data[other.starts[o]:other.starts[o+1]]
	n := 0
	for i, c := range a {
		if i < len(b) && b[i] == c {
			continue
		}
		n++
		p := h.place(hexPlace{h.starts[row] + i, digitColumn, 0})
		q := h.place(hexPlace{h.starts[row] + i, textColumn, 0})
		out = append(out, edit.Range{Anchor: p, Head: p + 2}, edit.Range{Anchor: q, Head: q + 1})
	}
	if n == len(a) {
		return nil
	}
	return out
}

// sameFile reports whether two documents would be the same file: the same text, or the same
// bytes if one of them is not text.
func sameFile(a, b *Document) bool {
	if a.hex == nil && b.hex == nil && !notText(a.text) && !notText(b.text) {
		x, y := a.text.String(), b.text.String()
		return x == y || a.loose && x == withEndsOf(y, x)
	}
	x, errA := a.fileBytes()
	y, errB := b.fileBytes()
	return errA == nil && errB == nil && x == y
}

func (d *Document) fileBytes() (string, error) {
	if d.hex != nil {
		return string(d.hex.data), nil
	}
	return d.encoding.Encode(d.text.String())
}

// saySizes says so if files that are compared in hex have not the same size, as then all
// that comes after a byte that was added can differ.
func (e *Editor) saySizes() {
	c := e.view.compared
	if c == nil || c.merge || e.view.doc.hex == nil {
		return
	}
	if a, b := len(c.cols[0].doc.hex.data), len(c.cols[1].doc.hex.data); a != b {
		e.say("the sizes differ: %d and %d bytes", a, b)
	}
}

// firstByte returns where the first byte of a row is that differs, or else the first of all,
// as nothing can be typed in the offset before them.
func (v *View) firstByte(line int) int {
	if d, ok := v.Differs(line); ok && len(d.Parts) > 0 {
		return d.Parts[0].From()
	}
	h := v.doc.hex
	if !h.since.Empty() || line >= h.rows() {
		return v.doc.text.LineStart(line)
	}
	return h.place(hexPlace{h.starts[line], digitColumn, 0})
}
