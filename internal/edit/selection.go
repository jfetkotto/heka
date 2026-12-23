package edit

import (
	"cmp"
	"slices"
)

// Selection is one or more ranges, in order and without overlaps. One of them
// is the primary, which the view follows. It is immutable. The zero Selection
// is the empty range at 0.
type Selection struct {
	ranges  []Range // nil for the zero Selection
	primary int
}

var zeroRanges = []Range{{}}

// Select returns a selection of the ranges, which can be in any order. Those
// that overlap are merged. primary is an index into ranges. With no ranges it
// returns the zero Selection.
func Select(primary int, ranges ...Range) Selection {
	if len(ranges) == 0 {
		return Selection{}
	}
	main := ranges[primary]
	sorted := slices.Clone(ranges)
	slices.SortStableFunc(sorted, func(a, b Range) int { return cmp.Compare(a.From(), b.From()) })
	out := sorted[:1]
	for _, r := range sorted[1:] {
		if last := &out[len(out)-1]; last.overlaps(r) {
			*last = last.Cover(r)
		} else {
			out = append(out, r)
		}
	}
	// The primary is now the range that holds it: the last one to start no
	// later than it does.
	p, found := slices.BinarySearchFunc(out, main, func(a, b Range) int { return cmp.Compare(a.From(), b.From()) })
	if !found {
		p--
	}
	return Selection{out, p}
}

// Ranges returns the ranges in order. The caller must not change them.
func (s Selection) Ranges() []Range {
	if s.ranges == nil {
		return zeroRanges
	}
	return s.ranges
}

// Fits reports whether all of it is in a text of a length.
func (s Selection) Fits(n int) bool {
	ranges := s.Ranges()
	return ranges[0].From() >= 0 && ranges[len(ranges)-1].To() <= n
}

// Len returns the number of ranges, which is at least one.
func (s Selection) Len() int { return len(s.Ranges()) }

// Primary returns the primary range.
func (s Selection) Primary() Range { return s.Ranges()[s.primary] }

// PrimaryIndex returns the index of the primary range.
func (s Selection) PrimaryIndex() int { return s.primary }

// Add returns the selection with r added as the primary.
func (s Selection) Add(r Range) Selection {
	return Select(s.Len(), append(slices.Clip(s.Ranges()), r)...)
}

// Remove returns the selection without range i. The last one left cannot be
// removed. If i was the primary, the range before it becomes it.
func (s Selection) Remove(i int) Selection {
	if s.Len() == 1 {
		return s
	}
	p := s.primary
	if p > 0 && i <= p {
		p--
	}
	return Selection{slices.Delete(slices.Clone(s.Ranges()), i, i+1), p}
}

// OnlyPrimary returns the selection of just the primary range.
func (s Selection) OnlyPrimary() Selection { return Select(0, s.Primary()) }

// Rotate makes the range n places after the primary the primary. n can be
// negative, and wraps around.
func (s Selection) Rotate(n int) Selection {
	l := s.Len()
	s.primary = ((s.primary+n)%l + l) % l
	return s
}

// Transform returns the selection with f applied to each range. Ranges that
// then overlap are merged.
func (s Selection) Transform(f func(Range) Range) Selection {
	out := make([]Range, s.Len())
	for i, r := range s.Ranges() {
		out[i] = f(r)
	}
	return Select(s.primary, out...)
}

// Equal reports whether two selections are the same, directions and primary
// included.
func (s Selection) Equal(o Selection) bool {
	return s.primary == o.primary && slices.Equal(s.Ranges(), o.Ranges())
}

// Map returns where the selection is after the change. Text inserted at
// either end of a range stays outside it, and a cursor moves along with what
// is inserted at it.
func (s Selection) Map(c ChangeSet) Selection {
	if c.Empty() {
		return s
	}
	m := mapper{ops: c.ops}
	return s.Transform(func(r Range) Range {
		if r.Empty() {
			return Point(m.pos(r.Head, After))
		}
		from := m.pos(r.From(), After)
		to := max(from, m.pos(r.To(), Before))
		if r.Backward() {
			return Range{to, from}
		}
		return Range{from, to}
	})
}
