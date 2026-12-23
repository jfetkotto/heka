package edit

import (
	"encoding/binary"
	"errors"
	"time"
)

// The encoding is for keeping a history between sessions. It is read back
// with suspicion, since a change set that does not fit its text panics when
// it is applied.

var errEncoding = errors.New("not a valid encoding of a history")

// Append adds the encoding of the history to b.
func (h *History) Append(b []byte) []byte {
	for _, n := range []int{len(h.revs), h.first, h.at, h.saved} {
		b = appendInt(b, n)
	}
	for _, r := range h.revs {
		b = appendInt(b, r.parent)
		b = appendInt(b, r.child)
		b = binary.AppendVarint(b, r.time.UnixNano())
		b = r.redo.append(b)
		b = r.undo.append(b)
		b = r.before.Append(b)
		b = r.after.Append(b)
	}
	return b
}

// Append adds the encoding of the selection to b.
func (s Selection) Append(b []byte) []byte {
	b = appendInt(b, s.Len())
	b = appendInt(b, s.primary)
	for _, r := range s.Ranges() {
		b = appendInt(b, r.Anchor)
		b = appendInt(b, r.Head)
	}
	return b
}

func (c ChangeSet) append(b []byte) []byte {
	b = appendInt(b, len(c.ops))
	for _, o := range c.ops {
		b = append(b, byte(o.kind))
		b = appendInt(b, o.len())
		b = append(b, o.text...)
	}
	return b
}

func appendInt(b []byte, n int) []byte { return binary.AppendUvarint(b, uint64(n)) }

// DecodeHistory reads the encoding of a history that is at a text of n bytes,
// and returns what follows it.
func DecodeHistory(b []byte, n int) (h History, rest []byte, err error) {
	d := decoder{b: b}
	count := d.int(len(b))
	h.first, h.at, h.saved = d.int(count), d.int(count), d.int(count)
	for range count {
		if d.bad {
			break
		}
		var r revision
		r.parent = d.int(len(h.revs)) // always older than the revision
		r.child = d.int(count)
		r.time = time.Unix(0, d.varint())
		r.redo, r.undo = d.changeSet(), d.changeSet()
		r.before = d.selection(r.redo.oldLen)
		r.after = d.selection(r.redo.newLen)
		h.revs = append(h.revs, r)
	}
	if d.bad || !h.Fits(n) {
		return History{}, nil, errEncoding
	}
	return h, d.b, nil
}

// DecodeSelection reads the encoding of a selection in a text of n bytes, and
// returns what follows it.
func DecodeSelection(b []byte, n int) (s Selection, rest []byte, err error) {
	d := decoder{b: b}
	s = d.selection(n)
	if d.bad {
		return Selection{}, nil, errEncoding
	}
	return s, d.b, nil
}

// Fits reports whether every change fits the text it is for, given the length
// of the text in effect.
func (h *History) Fits(n int) bool {
	root := n
	if len(h.revs) > 0 {
		root = h.revs[0].redo.oldLen // the first is always made at the root
	}
	size := func(i int) int {
		if i == 0 {
			return root
		}
		return h.rev(i).redo.newLen
	}
	if size(h.at) != n || h.first != 0 && h.rev(h.first).parent != 0 {
		return false
	}
	for i, r := range h.revs {
		if r.redo.oldLen != size(r.parent) || r.undo.oldLen != r.redo.newLen || r.undo.newLen != r.redo.oldLen {
			return false
		}
		if r.child != 0 && h.rev(r.child).parent != i+1 {
			return false
		}
	}
	return true
}

// decoder takes values off the front of b. After a mistake it is bad, and
// gives zeros.
type decoder struct {
	b   []byte
	bad bool
}

func (d *decoder) fail() {
	d.b, d.bad = nil, true
}

// int reads a number from 0 to limit.
func (d *decoder) int(limit int) int {
	v, n := binary.Uvarint(d.b)
	if n <= 0 || limit < 0 || v > uint64(limit) {
		d.fail()
		return 0
	}
	d.b = d.b[n:]
	return int(v)
}

func (d *decoder) varint() int64 {
	v, n := binary.Varint(d.b)
	if n <= 0 {
		d.fail()
		return 0
	}
	d.b = d.b[n:]
	return v
}

func (d *decoder) changeSet() ChangeSet {
	const longest = 1 << 40 // so that adding them up cannot overflow
	var c builder
	for range d.int(len(d.b)) {
		if len(d.b) == 0 {
			d.fail()
			return ChangeSet{}
		}
		o := op{kind: opKind(d.b[0])}
		d.b = d.b[1:]
		switch o.kind {
		case keep, remove:
			o.n = d.int(longest)
		case insert:
			n := d.int(len(d.b))
			if n > len(d.b) { // now that the number itself is off it
				d.fail()
				return ChangeSet{}
			}
			o.text = string(d.b[:n])
			d.b = d.b[n:]
		default:
			d.fail()
			return ChangeSet{}
		}
		c.add(o)
	}
	return c.done()
}

func (d *decoder) selection(size int) Selection {
	n := d.int(len(d.b))
	if n == 0 {
		d.fail()
		return Selection{}
	}
	primary := d.int(n - 1)
	ranges := make([]Range, n)
	for i := range ranges {
		ranges[i] = Range{d.int(size), d.int(size)}
	}
	return Select(primary, ranges...)
}
