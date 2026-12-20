// The scanner of slang, a port of src/scanner.c of https://github.com/tree-sitter-grammars/tree-sitter-slang.
// Copyright (c) 2023 Stephan Seitz, MIT License.

package scanners

import "encoding/binary"

func init() { known["slang"] = func() scanner { return &slangScanner{} } }

const (
	slangRawStringDelimiter = iota
	slangRawStringContent
)

// slangMaxDelimiter is how long the delimiter of a raw string can be.
const slangMaxDelimiter = 16

// slangScanner finds the parts of raw strings: R"delimiter(content)delimiter".
type slangScanner struct {
	// delimiter is that of the string this is in, or empty.
	delimiter []rune
}

func (s *slangScanner) scan(l *lexer, valid []bool) (int, bool) {
	switch {
	case valid[slangRawStringDelimiter] && valid[slangRawStringContent]:
		return 0, false // in error recovery
	case valid[slangRawStringDelimiter]:
		return slangRawStringDelimiter, s.scanDelimiter(l)
	case valid[slangRawStringContent]:
		return slangRawStringContent, s.scanContent(l)
	}
	return 0, false
}

func (s *slangScanner) scanDelimiter(l *lexer) bool {
	if len(s.delimiter) > 0 {
		// The closing one has to be the same as the opening one.
		for _, c := range s.delimiter {
			if l.next() != c {
				return false
			}
			l.advance()
		}
		s.delimiter = nil
		return true
	}
	for {
		if len(s.delimiter) >= slangMaxDelimiter || l.eof() || l.next() == '\\' || isSpace(l.next()) {
			return false
		}
		if l.next() == '(' {
			// The grammar has a rule without a delimiter for an empty one.
			return len(s.delimiter) > 0
		}
		s.delimiter = append(s.delimiter, l.next())
		l.advance()
	}
}

func (s *slangScanner) scanContent(l *lexer) bool {
	// index is how much of the delimiter was read since the last ')', or -1.
	for index := -1; ; {
		if l.eof() {
			l.markEnd()
			return true
		}
		if index >= 0 {
			if index == len(s.delimiter) {
				if l.next() == '"' {
					return true
				}
				index = -1
			} else if l.next() == s.delimiter[index] {
				index++
			} else {
				index = -1
			}
		}
		if index == -1 && l.next() == ')' {
			// The end of the string is read, but is not part of the token.
			l.markEnd()
			index = 0
		}
		l.advance()
	}
}

func (s *slangScanner) save(buf []byte) int {
	for i, c := range s.delimiter {
		binary.LittleEndian.PutUint32(buf[4*i:], uint32(c))
	}
	return 4 * len(s.delimiter)
}

func (s *slangScanner) load(buf []byte) {
	s.delimiter = nil
	for ; len(buf) >= 4; buf = buf[4:] {
		s.delimiter = append(s.delimiter, rune(binary.LittleEndian.Uint32(buf)))
	}
}
