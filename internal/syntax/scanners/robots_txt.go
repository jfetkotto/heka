// The scanner of robots-txt, a port of src/scanner.c of https://github.com/opa-oz/tree-sitter-robots-txt.
// Copyright (c) 2024 Vladimir Levin, MIT License.

package scanners

func init() {
	known["robots-txt"] = func() scanner { return &robotsTxtScanner{indents: []uint16{0}} }
}

// The externals of the grammar.
const (
	robotsTxtNewline = iota
	robotsTxtIndent
	robotsTxtDedent
)

// robotsTxtScanner holds the widths of the open indents, the first of which is
// always 0.
type robotsTxtScanner struct{ indents []uint16 }

func (s *robotsTxtScanner) save(buf []byte) int {
	size := 0
	for i := 1; i < len(s.indents) && size < len(buf); i++ {
		buf[size] = byte(s.indents[i])
		size++
	}
	return size
}

func (s *robotsTxtScanner) load(buf []byte) {
	s.indents = append(s.indents[:0], 0)
	for _, b := range buf {
		s.indents = append(s.indents, uint16(b))
	}
}

func (s *robotsTxtScanner) scan(l *lexer, valid []bool) (int, bool) {
	if l.next() == '\n' {
		if valid[robotsTxtNewline] {
			l.skip()
			return robotsTxtNewline, true
		}
		return 0, false
	}

	if l.next() != 0 && l.column() == 0 {
		// Indents have no width.
		l.markEnd()

		var indent uint32
	loop:
		for {
			switch l.next() {
			case ' ':
				indent++
				l.skip()
			case '\t':
				indent += 8
				l.skip()
			default:
				break loop
			}
		}

		current := uint32(s.indents[len(s.indents)-1])
		if indent > current && valid[robotsTxtIndent] {
			s.indents = append(s.indents, uint16(indent))
			return robotsTxtIndent, true
		}
		if indent < current && valid[robotsTxtDedent] {
			s.indents = s.indents[:len(s.indents)-1]
			return robotsTxtDedent, true
		}
	}
	return 0, false
}
