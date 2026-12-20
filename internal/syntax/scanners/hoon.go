// The scanner of hoon, a port of src/scanner.c of https://github.com/urbit-pilled/tree-sitter-hoon.
// Copyright (c) 2023, urbit-pilled. BSD 3-Clause License.

package scanners

func init() { known["hoon"] = func() scanner { return &hoonScanner{indents: []uint16{0}} } }

const (
	hoonIndent = iota
	hoonStringStart
	hoonStringContent
	hoonStringEnd
)

// What a string is delimited by.
const (
	hoonSingleQuote = 1 << iota
	hoonDoubleQuote
	hoonTriple
)

// hoonScanner has the indents and the strings that are open, outermost first.
type hoonScanner struct {
	indents    []uint16
	delimiters []byte
}

// hoonEnd returns the character that ends a string, or 0.
func hoonEnd(delimiter byte) rune {
	if delimiter&hoonSingleQuote != 0 {
		return '\''
	}
	if delimiter&hoonDoubleQuote != 0 {
		return '"'
	}
	return 0
}

func (s *hoonScanner) popDelimiter() { s.delimiters = s.delimiters[:len(s.delimiters)-1] }

func (s *hoonScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[hoonStringContent] && len(s.delimiters) > 0 {
		if token, ok, done := s.scanString(l); done {
			return token, ok
		}
	}

	l.markEnd()

	foundEndOfLine := false
	indent := uint32(0)
space:
	for {
		switch {
		case l.next() == '\n':
			foundEndOfLine = true
			indent = 0
			l.skip()
		case l.next() == ' ':
			indent++
			l.skip()
		case l.next() == '\r' || l.next() == '\f':
			indent = 0
			l.skip()
		case l.next() == '\t':
			indent += 8
			l.skip()
		case l.next() == '\\':
			l.skip()
			if l.next() == '\r' {
				l.skip()
			}
			if l.next() != '\n' && !l.eof() {
				return 0, false
			}
			l.skip()
		case l.eof():
			indent = 0
			foundEndOfLine = true
			break space
		default:
			break space
		}
	}

	if foundEndOfLine && len(s.indents) > 0 {
		if valid[hoonIndent] && indent > uint32(s.indents[len(s.indents)-1]) {
			s.indents = append(s.indents, uint16(indent))
			return hoonIndent, true
		}
	}

	if valid[hoonStringStart] {
		delimiter := byte(0)
		switch l.next() {
		case '\'':
			delimiter = hoonSingleQuote
		case '"':
			delimiter = hoonDoubleQuote
		default:
			return 0, false
		}
		quote := l.next()
		l.advance()
		l.markEnd()
		if l.next() == quote {
			l.advance()
			if l.next() == quote {
				l.advance()
				l.markEnd()
				delimiter |= hoonTriple
			}
		}
		s.delimiters = append(s.delimiters, delimiter)
		return hoonStringStart, true
	}

	return 0, false
}

// scanString finds what is next in a string. It is not done if the text ends
// before the string does.
func (s *hoonScanner) scanString(l *lexer) (token int, ok, done bool) {
	delimiter := s.delimiters[len(s.delimiters)-1]
	end := hoonEnd(delimiter)
	triple := delimiter&hoonTriple != 0
	hasContent := false
	for l.next() != 0 {
		if l.next() == '{' && delimiter&hoonDoubleQuote != 0 {
			l.markEnd()
			return hoonStringContent, hasContent, true
		}
		if l.next() == '\\' {
			l.advance()
			if l.next() == end || l.next() == '\\' || l.next() == '{' || l.next() == '}' {
				l.advance()
			}
			if delimiter&hoonDoubleQuote != 0 {
				continue
			}
			if delimiter&hoonSingleQuote != 0 {
				l.markEnd()
				return hoonStringContent, hasContent, true
			}
		} else if l.next() == end {
			if triple {
				l.markEnd()
				l.advance()
				if l.next() == end {
					l.advance()
					if l.next() == end {
						if hasContent {
							return hoonStringContent, true, true
						}
						l.advance()
						l.markEnd()
						s.popDelimiter()
						return hoonStringEnd, true, true
					}
				}
				l.markEnd()
				return hoonStringContent, true, true
			}
			token = hoonStringContent
			if !hasContent {
				l.advance()
				s.popDelimiter()
				token = hoonStringEnd
			}
			l.markEnd()
			return token, true, true
		} else if l.next() == '\n' && hasContent && !triple {
			return 0, false, true
		}
		l.advance()
		hasContent = true
	}
	return 0, false, false
}

func (s *hoonScanner) save(buf []byte) int {
	n := min(len(s.delimiters), 255)
	buf[0] = byte(n)
	size := 1 + copy(buf[1:], s.delimiters[:n])
	for i := 1; i < len(s.indents) && size < len(buf); i++ {
		buf[size] = byte(s.indents[i])
		size++
	}
	return size
}

func (s *hoonScanner) load(buf []byte) {
	s.delimiters = s.delimiters[:0]
	s.indents = append(s.indents[:0], 0)
	if len(buf) == 0 {
		return
	}
	n := min(int(buf[0]), len(buf)-1)
	s.delimiters = append(s.delimiters, buf[1:1+n]...)
	for _, b := range buf[1+n:] {
		s.indents = append(s.indents, uint16(b))
	}
}
