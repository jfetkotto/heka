// The scanner of haskell-persistent, a port of src/scanner.c of https://github.com/MercuryTechnologies/tree-sitter-haskell-persistent.
// Copyright (c) 2023 Borys Lykah and Mercury. The MIT License.

package scanners

func init() {
	known["haskell-persistent"] = func() scanner { return &haskellPersistentScanner{[]uint16{0}} }
}

const (
	haskellPersistentNewline = iota
	haskellPersistentIndent
	haskellPersistentDedent
)

// haskellPersistentScanner has the indents of the open blocks, outermost first.
type haskellPersistentScanner struct{ indents []uint16 }

func (s *haskellPersistentScanner) scan(l *lexer, valid []bool) (int, bool) {
	l.markEnd()

	foundEndOfLine := false
	indent := uint32(0)
space:
	for {
		switch l.next() {
		case '\n':
			foundEndOfLine = true
			indent = 0
			l.skip()
		case ' ':
			indent++
			l.skip()
		case '\r', '\f':
			indent = 0
			l.skip()
		case '\t':
			indent += 8
			l.skip()
		case '\\':
			l.skip()
			if l.next() == '\r' {
				l.skip()
			}
			if l.next() != '\n' {
				return 0, false
			}
			l.skip()
		case 0:
			indent = 0
			foundEndOfLine = true
			break space
		default:
			break space
		}
	}

	if foundEndOfLine {
		if len(s.indents) > 0 {
			current := uint32(s.indents[len(s.indents)-1])
			if valid[haskellPersistentIndent] && indent > current {
				s.indents = append(s.indents, uint16(indent))
				return haskellPersistentIndent, true
			}
			if (valid[haskellPersistentDedent] || !valid[haskellPersistentNewline]) && indent < current {
				s.indents = s.indents[:len(s.indents)-1]
				return haskellPersistentDedent, true
			}
		}
		if valid[haskellPersistentNewline] {
			return haskellPersistentNewline, true
		}
	}

	return 0, false
}

func (s *haskellPersistentScanner) save(buf []byte) int {
	size := 0
	for i := 1; i < len(s.indents) && size < len(buf); i++ {
		buf[size] = byte(s.indents[i])
		size++
	}
	return size
}

func (s *haskellPersistentScanner) load(buf []byte) {
	s.indents = append(s.indents[:0], 0)
	for _, b := range buf {
		s.indents = append(s.indents, uint16(b))
	}
}
