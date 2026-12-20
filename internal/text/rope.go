// Package text holds the text of a document and the units it is measured in.
//
// A position is always a byte offset into a Rope. Lines, UTF-16 columns,
// graphemes and display widths are derived from one where they are needed.
package text

import (
	"fmt"
	"iter"
	"strings"
	"unicode/utf8"
)

// Rope is an immutable text. An edit returns a new Rope that shares most of
// its memory with the old one, so a snapshot for undo or for another
// goroutine is a plain copy of the value. The zero Rope is empty.
//
// Offsets must be on character boundaries. One inside a character is not
// detected and loses no bytes, but the two parts count as invalid UTF-8, and
// UTF-16 positions after them are then wrong.
type Rope struct {
	root *node // nil when empty
}

// The sizes of the tree. Every node but the root, or one on the way to being
// joined, is at least at the minimum, which keeps the tree balanced.
const (
	maxLeaf = 1024
	minLeaf = maxLeaf / 4
	maxKids = 16
	minKids = maxKids / 4
)

// size measures a piece of text in every unit the tree can seek by.
type size struct {
	bytes    int
	newlines int
	utf16    int
}

func (s size) plus(o size) size {
	return size{s.bytes + o.bytes, s.newlines + o.newlines, s.utf16 + o.utf16}
}

func measure(s string) size {
	return size{len(s), strings.Count(s, "\n"), UTF16Len(s)}
}

// node is a leaf when height is 0, and otherwise has kids of height-1. It is
// never changed once built.
type node struct {
	size
	height int
	leaf   string
	kids   []*node
}

func newLeaf(s string) *node {
	if s == "" {
		return nil
	}
	return &node{size: measure(s), leaf: s}
}

func newParent(kids []*node) *node {
	n := &node{height: kids[0].height + 1, kids: kids}
	for _, k := range kids {
		n.size = n.size.plus(k.size)
	}
	return n
}

// full reports whether n is big enough to be a kid of another node.
func (n *node) full() bool {
	if n.height == 0 {
		return len(n.leaf) >= minLeaf
	}
	return len(n.kids) >= minKids
}

// New returns a Rope of s.
func New(s string) Rope {
	if len(s) <= maxLeaf {
		return Rope{newLeaf(s)}
	}
	var level []*node
	for len(s) > 0 {
		n := len(s)
		switch {
		case n > 2*maxLeaf:
			n = maxLeaf
		case n > maxLeaf:
			n /= 2 // share the rest, so that the last leaf is not too small
		}
		n = charStart(s, n)
		level = append(level, newLeaf(s[:n]))
		s = s[n:]
	}
	for len(level) > 1 {
		var up []*node
		for len(level) > 0 {
			n := len(level)
			switch {
			case n > 2*maxKids:
				n = maxKids
			case n > maxKids:
				n /= 2
			}
			up = append(up, newParent(level[:n:n]))
			level = level[n:]
		}
		level = up
	}
	return Rope{level[0]}
}

// charStart returns the last offset up to i that does not split a character
// of s. In a run of bytes that is not UTF-8, it returns i.
func charStart(s string, i int) int {
	if i >= len(s) {
		return len(s)
	}
	for j := i; j >= 0 && j > i-utf8.UTFMax; j-- {
		if utf8.RuneStart(s[j]) {
			if _, n := utf8.DecodeRuneInString(s[j:]); j+n > i {
				return j
			}
			return i
		}
	}
	return i
}

// join returns a followed by b. Either can be nil.
func join(a, b *node) *node {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	case a.height == b.height:
		if a.full() && b.full() {
			return newParent([]*node{a, b})
		}
		if a.height > 0 {
			return joinKids(a.kids, b.kids)
		}
		s := a.leaf + b.leaf
		if len(s) <= maxLeaf {
			return newLeaf(s)
		}
		mid := charStart(s, len(s)/2)
		return newParent([]*node{newLeaf(s[:mid]), newLeaf(s[mid:])})
	case a.height > b.height:
		if a.height == b.height+1 && b.full() {
			return joinKids(a.kids, []*node{b})
		}
		rest, last := a.kids[:len(a.kids)-1], join(a.kids[len(a.kids)-1], b)
		if last.height == a.height {
			return joinKids(rest, last.kids)
		}
		return joinKids(rest, []*node{last})
	default:
		if b.height == a.height+1 && a.full() {
			return joinKids([]*node{a}, b.kids)
		}
		first, rest := join(a, b.kids[0]), b.kids[1:]
		if first.height == b.height {
			return joinKids(first.kids, rest)
		}
		return joinKids([]*node{first}, rest)
	}
}

// joinKids returns a node with the kids of both, or a parent of two nodes if
// they are too many for one.
func joinKids(a, b []*node) *node {
	kids := make([]*node, 0, len(a)+len(b))
	kids = append(append(kids, a...), b...)
	if len(kids) <= maxKids {
		return newParent(kids)
	}
	mid := len(kids) / 2
	return newParent([]*node{newParent(kids[:mid:mid]), newParent(kids[mid:])})
}

// cut returns the text of n from a to b, as a node that may be nil.
func (n *node) cut(a, b int) *node {
	switch {
	case n == nil || a >= b || a >= n.bytes || b <= 0:
		return nil
	case a <= 0 && b >= n.bytes:
		return n
	case n.height == 0:
		return newLeaf(n.leaf[max(a, 0):min(b, len(n.leaf))])
	}
	var out *node
	for _, k := range n.kids {
		out = join(out, k.cut(a, b))
		a -= k.bytes
		b -= k.bytes
	}
	return out
}

func (r Rope) size() size {
	if r.root == nil {
		return size{}
	}
	return r.root.size
}

func (r Rope) check(a, b int) {
	if a < 0 || b < a || b > r.Len() {
		panic(fmt.Sprintf("text: range %d:%d of a rope of %d bytes", a, b, r.Len()))
	}
}

// Len returns the length in bytes.
func (r Rope) Len() int { return r.size().bytes }

// Lines returns the number of lines: one more than there are newlines, so a
// text that ends in one has an empty last line.
func (r Rope) Lines() int { return r.size().newlines + 1 }

// Slice returns the text from a to b.
func (r Rope) Slice(a, b int) Rope {
	r.check(a, b)
	return Rope{r.root.cut(a, b)}
}

// Append returns r followed by s.
func (r Rope) Append(s Rope) Rope { return Rope{join(r.root, s.root)} }

// Replace returns the text with s in place of what was from a to b.
func (r Rope) Replace(a, b int, s string) Rope {
	r.check(a, b)
	left := join(r.root.cut(0, a), New(s).root)
	return Rope{join(left, r.root.cut(b, r.Len()))}
}

// Chunk returns the stored piece of text that holds the byte at off, and the
// offset the piece starts at. At the end of the text it returns the last one.
func (r Rope) Chunk(off int) (s string, start int) {
	r.check(off, off)
	n := r.root
	if n == nil {
		return "", 0
	}
	for n.height > 0 {
		for i, k := range n.kids {
			if off-start < k.bytes || i == len(n.kids)-1 {
				n = k
				break
			}
			start += k.bytes
		}
	}
	return n.leaf, start
}

// Byte returns the byte at off.
func (r Rope) Byte(off int) byte {
	s, start := r.Chunk(off)
	return s[off-start]
}

// Chunks yields the text from a to b in pieces.
func (r Rope) Chunks(a, b int) iter.Seq[string] {
	r.check(a, b)
	return func(yield func(string) bool) {
		r.root.chunks(a, b, yield)
	}
}

func (n *node) chunks(a, b int, yield func(string) bool) bool {
	if n == nil || a >= b {
		return true
	}
	if n.height == 0 {
		return yield(n.leaf[max(a, 0):min(b, len(n.leaf))])
	}
	for _, k := range n.kids {
		if b <= 0 {
			break
		}
		if a < k.bytes && !k.chunks(a, b, yield) {
			return false
		}
		a -= k.bytes
		b -= k.bytes
	}
	return true
}

// String returns the whole text.
func (r Rope) String() string { return r.Text(0, r.Len()) }

// Text returns the text from a to b as a string.
func (r Rope) Text(a, b int) string {
	r.check(a, b)
	if b > a {
		if s, start := r.Chunk(a); b-start <= len(s) {
			return s[a-start : b-start]
		}
	}
	var sb strings.Builder
	sb.Grow(b - a)
	for s := range r.Chunks(a, b) {
		sb.WriteString(s)
	}
	return sb.String()
}

// Line returns the line, from 0, that the offset is on.
func (r Rope) Line(off int) int { return r.before(off).newlines }

// UTF16 returns how many UTF-16 code units come before off.
func (r Rope) UTF16(off int) int { return r.before(off).utf16 }

// before measures the text up to off.
func (r Rope) before(off int) size {
	r.check(off, off)
	var sum size
	n := r.root
	if n == nil {
		return sum
	}
	for n.height > 0 {
		for i, k := range n.kids {
			if off <= k.bytes || i == len(n.kids)-1 {
				n = k
				break
			}
			off -= k.bytes
			sum = sum.plus(k.size)
		}
	}
	return sum.plus(measure(n.leaf[:off]))
}

// LineStart returns the offset of the first byte of a line. The line after
// the last starts at the end of the text.
func (r Rope) LineStart(line int) int {
	if line < 0 || line > r.Lines() {
		panic(fmt.Sprintf("text: line %d of %d", line, r.Lines()))
	}
	if line == 0 {
		return 0
	}
	if line == r.Lines() {
		return r.Len()
	}
	off := 0
	n := r.root
	for n.height > 0 {
		for _, k := range n.kids {
			if line <= k.newlines {
				n = k
				break
			}
			line -= k.newlines
			off += k.bytes
		}
	}
	for at := 0; ; line-- {
		at += strings.IndexByte(n.leaf[at:], '\n') + 1
		if line == 1 {
			return off + at
		}
	}
}

// LineEnd returns the offset after the last byte of a line, before its line
// ending, which is "\n" or "\r\n".
func (r Rope) LineEnd(line int) int {
	end := r.LineStart(line + 1)
	if line == r.Lines()-1 {
		return end
	}
	end--
	if end > r.LineStart(line) && r.Byte(end-1) == '\r' {
		end--
	}
	return end
}

// UTF16Offset returns the offset with units UTF-16 code units before it. It
// is the inverse of UTF16. Units past the end of the text give its end, and
// units that fall inside a surrogate pair give the start of the character:
// both come from language servers.
func (r Rope) UTF16Offset(units int) int {
	if units <= 0 {
		return 0
	}
	if units >= r.size().utf16 {
		return r.Len()
	}
	off := 0
	n := r.root
	for n.height > 0 {
		for _, k := range n.kids {
			if units < k.utf16 {
				n = k
				break
			}
			units -= k.utf16
			off += k.bytes
		}
	}
	for i, c := range n.leaf {
		units -= utf16Width(c)
		if units < 0 {
			return off + i
		}
	}
	return off + len(n.leaf)
}

// UTF16Len returns the length of s in UTF-16 code units. A byte that is not
// UTF-8 counts as one, for the replacement character it is sent as.
func UTF16Len(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			i++
			n++
			continue
		}
		c, w := utf8.DecodeRuneInString(s[i:])
		i += w
		n += utf16Width(c)
	}
	return n
}

func utf16Width(c rune) int {
	if c > 0xffff {
		return 2
	}
	return 1
}

// Rune returns the character at off and its length, which is 0 at the end of
// the text.
func (r Rope) Rune(off int) (rune, int) {
	if off >= r.Len() {
		return 0, 0
	}
	s, start := r.Chunk(off)
	return utf8.DecodeRuneInString(s[off-start:])
}

// RuneBefore returns the character that ends at off and its length, which is
// 0 at the start of the text.
func (r Rope) RuneBefore(off int) (rune, int) {
	if off <= 0 {
		return 0, 0
	}
	s, start := r.Chunk(off - 1)
	return utf8.DecodeLastRuneInString(s[:off-start])
}
