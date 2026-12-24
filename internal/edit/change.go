package edit

import (
	"cmp"
	"fmt"
	"iter"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/text"
)

// Change replaces the text between two offsets.
type Change struct {
	From, To int
	Text     string
}

// op is one step through a text: insert some, or else keep or delete n bytes
// of the old text.
type op struct {
	kind opKind
	n    int // of keep and remove
	text string
}

type opKind uint8

const (
	keep opKind = iota
	remove
	insert
)

func (o op) len() int {
	if o.kind == insert {
		return len(o.text)
	}
	return o.n
}

// ChangeSet is a set of changes made to a text at once. It covers the whole
// text, so it can only be used on one of the right length. It is immutable.
//
// Its form is canonical: no two steps in a row are of one kind, and where
// text is replaced the insertion is first.
type ChangeSet struct {
	ops            []op
	oldLen, newLen int
}

// NewChangeSet returns the changes as one change to a text of n bytes. Their
// offsets are all in the old text. They can be in any order; those that
// insert in the same place do so in the order given. It is an error for
// changes to overlap or to be outside the text, which happens when a language
// server is out of step.
func NewChangeSet(n int, changes ...Change) (ChangeSet, error) {
	sorted := slices.Clone(changes)
	slices.SortStableFunc(sorted, func(a, b Change) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To))
	})
	var c builder
	at := 0
	for _, ch := range sorted {
		if ch.From < 0 || ch.To < ch.From || ch.To > n {
			return ChangeSet{}, fmt.Errorf("change of %d:%d is outside a text of %d bytes", ch.From, ch.To, n)
		}
		if ch.From < at {
			return ChangeSet{}, fmt.Errorf("change of %d:%d overlaps one that ends at %d", ch.From, ch.To, at)
		}
		c.add(op{kind: keep, n: ch.From - at})
		c.add(op{kind: insert, text: ch.Text})
		c.add(op{kind: remove, n: ch.To - ch.From})
		at = ch.To
	}
	c.add(op{kind: keep, n: n - at})
	return c.done(), nil
}

// builder puts a change together from its steps.
type builder struct {
	ChangeSet
	// parts are the texts of the insertion at the index last. They are only joined once there
	// are no more: with many at one place that would copy all of the text for each.
	parts []string
	last  int
}

// add appends a step, keeping the form canonical.
func (b *builder) add(o op) {
	n := o.len()
	if n == 0 {
		return
	}
	if o.kind != insert {
		b.oldLen += n
	}
	if o.kind != remove {
		b.newLen += n
	}
	i := len(b.ops)
	if o.kind == insert && i > 0 && b.ops[i-1].kind == remove {
		i-- // goes before the deletion
	}
	if i > 0 && b.ops[i-1].kind == o.kind {
		if o.kind == insert {
			b.parts = append(b.parts, o.text)
		} else {
			b.ops[i-1].n += o.n
		}
		return
	}
	if o.kind == insert {
		b.join()
		b.parts, b.last = append(b.parts, o.text), i
	}
	b.ops = slices.Insert(b.ops, i, o)
}

func (b *builder) join() {
	if len(b.parts) > 1 {
		b.ops[b.last].text = strings.Join(b.parts, "")
	}
	b.parts = b.parts[:0]
}

// done returns the change of all the steps.
func (b *builder) done() ChangeSet {
	b.join()
	return b.ChangeSet
}

// OldLen returns the length of the texts the change applies to.
func (c ChangeSet) OldLen() int { return c.oldLen }

// NewLen returns the length of the text after the change.
func (c ChangeSet) NewLen() int { return c.newLen }

// Added returns how many bytes the change puts in.
func (c ChangeSet) Added() (n int) {
	for _, o := range c.ops {
		n += len(o.text)
	}
	return n
}

// Empty reports whether the change does nothing.
func (c ChangeSet) Empty() bool {
	return len(c.ops) == 0 || len(c.ops) == 1 && c.ops[0].kind == keep
}

// Same reports whether a text stays as it is, because all that the change puts in is there already.
func (c ChangeSet) Same(t text.Rope) bool {
	for ch := range c.Changes() {
		if len(ch.Text) != ch.To-ch.From || ch.Text != t.Text(ch.From, ch.To) {
			return false
		}
	}
	return true
}

// Changes yields the single changes in order, with offsets in the old text,
// and for each where it starts in the new text. Someone who keeps a copy of
// the text can make the changes one at a time, in this order, at the latter.
func (c ChangeSet) Changes() iter.Seq2[Change, int] {
	return func(yield func(Change, int) bool) {
		from, to := 0, 0 // the offsets in the old and new text
		for i := 0; i < len(c.ops); i++ {
			if c.ops[i].kind == keep {
				from += c.ops[i].n
				to += c.ops[i].n
				continue
			}
			ch := Change{From: from, To: from}
			if c.ops[i].kind == insert {
				ch.Text = c.ops[i].text
				if i+1 < len(c.ops) && c.ops[i+1].kind == remove {
					i++
				}
			}
			if c.ops[i].kind == remove {
				ch.To += c.ops[i].n
			}
			if !yield(ch, to) {
				return
			}
			from = ch.To
			to += len(ch.Text)
		}
	}
}

func (c ChangeSet) check(n int) {
	if n != c.oldLen {
		panic(fmt.Sprintf("edit: change to %d bytes used on %d", c.oldLen, n))
	}
}

// dense is how few bytes there are to a step when the text is put together anew. Hardly any part of
// the old one could stay as it is, and to change it step by step takes many times as long.
const dense = 256

// Apply returns the text after the change.
func (c ChangeSet) Apply(t text.Rope) text.Rope {
	c.check(t.Len())
	if len(c.ops) > 64 && len(c.ops) > t.Len()/dense {
		return text.New(c.applied(t.String()))
	}
	for ch, at := range c.Changes() {
		t = t.Replace(at, at+ch.To-ch.From, ch.Text)
	}
	return t
}

func (c ChangeSet) applied(s string) string {
	var sb strings.Builder
	sb.Grow(c.newLen)
	for _, o := range c.ops {
		switch o.kind {
		case keep:
			sb.WriteString(s[:o.n])
			s = s[o.n:]
		case remove:
			s = s[o.n:]
		case insert:
			sb.WriteString(o.text)
		}
	}
	return sb.String()
}

// Invert returns the change that undoes c. old is the text before c.
func (c ChangeSet) Invert(old text.Rope) ChangeSet {
	c.check(old.Len())
	var inv builder
	at := 0
	for _, o := range c.ops {
		switch o.kind {
		case keep:
			inv.add(o)
			at += o.n
		case remove:
			inv.add(op{kind: insert, text: old.Text(at, at+o.n)})
			at += o.n
		case insert:
			inv.add(op{kind: remove, n: len(o.text)})
		}
	}
	return inv.done()
}

// Compose returns the change that does c and then d.
func (c ChangeSet) Compose(d ChangeSet) ChangeSet {
	d.check(c.newLen)
	var out builder
	a, b := stepper{ops: c.ops}, stepper{ops: d.ops}
	for !a.done() || !b.done() {
		switch {
		case !a.done() && a.kind() == remove:
			out.add(a.take(a.left()))
		case !b.done() && b.kind() == insert:
			out.add(b.take(b.left()))
		default:
			// a has written some text, which b keeps or deletes.
			n := min(a.left(), b.left())
			x, y := a.take(n), b.take(n)
			switch {
			case y.kind == keep:
				out.add(x)
			case x.kind == keep:
				out.add(y)
			}
		}
	}
	return out.done()
}

// stepper walks through steps, taking them in parts.
type stepper struct {
	ops  []op
	used int // of the first
}

func (s *stepper) done() bool   { return len(s.ops) == 0 }
func (s *stepper) kind() opKind { return s.ops[0].kind }
func (s *stepper) left() int    { return s.ops[0].len() - s.used }

func (s *stepper) take(n int) op {
	o := s.ops[0]
	if o.kind == insert {
		o.text = o.text[s.used : s.used+n]
	} else {
		o.n = n
	}
	if s.used += n; s.used == s.ops[0].len() {
		s.ops, s.used = s.ops[1:], 0
	}
	return o
}

// Side says which side of inserted text an offset goes to when the text is
// inserted right at it.
type Side int

const (
	Before Side = iota
	After
)

// MapPos returns where an offset in the old text is in the new one.
//
// When text is replaced, its start and end stay the start and end of what
// replaces it, and an offset inside it goes to the side given.
func (c ChangeSet) MapPos(off int, side Side) int {
	m := mapper{ops: c.ops}
	return m.pos(off, side)
}

// OldPos is the opposite of MapPos: it returns where an offset in the new
// text was in the old one. What was inserted was nowhere, and gives the offset
// it was inserted at.
func (c ChangeSet) OldPos(off int) int { return c.OldPositions()(off) }

// OldPositions returns OldPos for many offsets. It is fast when they are in order, since it goes on
// from where the last one was.
func (c ChangeSet) OldPositions() func(off int) int {
	i, before, after := 0, 0, 0 // the offsets that ops[i] starts at
	return func(off int) int {
		if off < after {
			i, before, after = 0, 0, 0
		}
		for ; i < len(c.ops); i++ {
			o := c.ops[i]
			switch o.kind {
			case keep:
				if off < after+o.n {
					return before + off - after
				}
				before += o.n
				after += o.n
			case insert:
				if off < after+len(o.text) {
					return before
				}
				after += len(o.text)
			case remove:
				before += o.n
			}
		}
		return before
	}
}

// mapper maps many offsets. It is fast when they are in order, since it goes
// on from where the last one was.
type mapper struct {
	ops      []op
	i        int
	old, new int // the offsets that ops[i] starts at
}

func (m *mapper) pos(off int, side Side) int {
	if off < m.old || off == m.old && m.i > 0 {
		m.i, m.old, m.new = m.back(off)
	}
	for m.i < len(m.ops) {
		o := m.ops[m.i]
		ins, del, steps := 0, 0, 1
		switch o.kind {
		case keep:
			if off < m.old+o.n {
				return m.new + off - m.old
			}
			m.old += o.n
			m.new += o.n
			m.i++
			continue
		case insert:
			ins = len(o.text)
			if m.i+1 < len(m.ops) && m.ops[m.i+1].kind == remove {
				del, steps = m.ops[m.i+1].n, 2
			}
		case remove:
			del = o.n
		}
		switch {
		case off == m.old && (del > 0 || side == Before):
			return m.new
		case off < m.old+del:
			if side == Before {
				return m.new
			}
			return m.new + ins
		case off == m.old: // text inserted right at it
			return m.new + ins
		}
		m.old += del
		m.new += ins
		m.i += steps
	}
	return m.new + off - m.old
}

// back returns the place to start from again for an offset that is not after
// the current one. Most are just behind it, so it is searched for backwards.
func (m *mapper) back(off int) (i, old, new int) {
	i, old, new = m.i, m.old, m.new
	for i > 0 && old >= off {
		i--
		o := m.ops[i]
		if o.kind != insert {
			old -= o.n
		}
		if o.kind != remove {
			new -= o.len()
		}
	}
	// Never start between the two halves of a replacement.
	if i > 0 && i < len(m.ops) && m.ops[i].kind == remove && m.ops[i-1].kind == insert {
		i--
		new -= m.ops[i].len()
	}
	return i, old, new
}

// String shows the change for tests and logs, such as `=3 +"ab" -2`.
func (c ChangeSet) String() string {
	var sb strings.Builder
	for i, o := range c.ops {
		if i > 0 {
			sb.WriteByte(' ')
		}
		switch o.kind {
		case keep:
			fmt.Fprintf(&sb, "=%d", o.n)
		case remove:
			fmt.Fprintf(&sb, "-%d", o.n)
		case insert:
			fmt.Fprintf(&sb, "+%q", o.text)
		}
	}
	return sb.String()
}
