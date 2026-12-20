// The scanner of klog, a port of src/scanner.c of https://github.com/ansimorph/tree-sitter-klog.
// Copyright (c) 2026 Björn Ganslandt, MIT License.

package scanners

func init() {
	known["klog"] = func() scanner { return &klogScanner{indents: []uint16{0}} }
}

// The externals of the grammar.
const (
	klogNewline = iota
	klogIndent
	klogDedent
)

// klogScanner holds the widths of the open indents, the first of which is
// always 0.
type klogScanner struct{ indents []uint16 }

func (s *klogScanner) save(buf []byte) int {
	size := 0
	for i := 1; i < len(s.indents) && size < len(buf); i++ {
		buf[size] = byte(s.indents[i])
		size++
	}
	return size
}

func (s *klogScanner) load(buf []byte) {
	s.indents = append(s.indents[:0], 0)
	for _, b := range buf {
		s.indents = append(s.indents, uint16(b))
	}
}

func (s *klogScanner) scan(l *lexer, valid []bool) (int, bool) {
	l.markEnd()

	endOfLine := false
	var indent uint32
loop:
	for {
		switch l.next() {
		case '\n':
			endOfLine = true
			indent = 0
			l.skip()
		case ' ':
			indent++
			l.skip()
		case '\r', '\f':
			indent = 0
			l.skip()
		case '\t':
			indent += 4
			l.skip()
		case 0:
			indent = 0
			endOfLine = true
			break loop
		default:
			break loop
		}
	}

	if endOfLine {
		current := uint32(s.indents[len(s.indents)-1])
		if valid[klogIndent] && indent > current {
			s.indents = append(s.indents, uint16(indent))
			return klogIndent, true
		}
		if (valid[klogDedent] || !valid[klogNewline]) && indent < current {
			s.indents = s.indents[:len(s.indents)-1]
			return klogDedent, true
		}
		if valid[klogNewline] {
			return klogNewline, true
		}
	}
	return 0, false
}
