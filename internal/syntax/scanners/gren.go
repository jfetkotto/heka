// The scanner of gren, a port of src/scanner.c of https://github.com/MaeBrooks/tree-sitter-gren.
// Copyright (c) 2018 Kolja Lampe. The MIT License.

package scanners

import (
	"encoding/binary"
	"slices"
)

func init() { known["gren"] = func() scanner { return &grenScanner{indents: []byte{0}} } }

const (
	grenVirtualEndDecl = iota
	grenVirtualOpenSection
	grenVirtualEndSection
	grenMinusWithoutTrailingWhitespace
	grenBlockCommentContent
)

// What can be in runback.
const (
	grenEndDecl = iota
	grenEndSection
)

// grenScanner has the indents of the open sections, outermost first, and the
// tokens that are still to be given, last first.
type grenScanner struct {
	indent  uint32
	indents []byte
	runback []byte
}

func (s *grenScanner) popIndent() {
	if len(s.indents) > 0 {
		s.indents = s.indents[:len(s.indents)-1]
	}
}

// grenIn reads an "in" that ends a let, and reports whether it is there.
func grenIn(l *lexer, valid []bool) bool {
	if !valid[grenVirtualEndSection] || l.next() != 'i' {
		return false
	}
	l.skip()
	if l.next() != 'n' {
		return false
	}
	l.skip()
	return l.next() == ' ' || l.next() == '\r' || l.next() == '\n' || l.eof()
}

// grenBlockComment reads a comment and those in it. The token ends before the
// last of them to start.
func grenBlockComment(l *lexer) bool {
	l.markEnd()
	depth := 0
	for {
		switch l.next() {
		case '{':
			l.markEnd()
			l.advance()
			if l.next() == '-' {
				l.advance()
				depth++
			} else if depth == 0 {
				return false
			}
		case '-':
			if depth == 0 {
				return false
			}
			l.advance()
			if l.next() == '}' {
				l.advance()
				if depth--; depth == 0 {
					return true
				}
			}
		case 0:
			return depth > 0
		default:
			if depth == 0 {
				return false
			}
			l.advance()
		}
	}
}

// takeRunback returns the next token that is still to be given, if it is valid.
func (s *grenScanner) takeRunback(valid []bool) (int, bool) {
	if len(s.runback) == 0 {
		return 0, false
	}
	token := grenVirtualEndDecl
	if s.runback[len(s.runback)-1] == grenEndSection {
		token = grenVirtualEndSection
	}
	if !valid[token] {
		return 0, false
	}
	s.runback = s.runback[:len(s.runback)-1]
	return token, true
}

func (s *grenScanner) scan(l *lexer, valid []bool) (int, bool) {
	if !slices.Contains(valid, false) { // recovering from an error
		return 0, false
	}

	if token, ok := s.takeRunback(valid); ok {
		return token, true
	}
	s.runback = s.runback[:0]

	hasNewline := false
	foundIn := false
	canMarkEnd := true
	l.markEnd()
space:
	for {
		switch {
		case l.next() == ' ' || l.next() == '\r':
			l.skip()
		case l.next() == '\n':
			l.skip()
			hasNewline = true
			for l.next() == ' ' {
				l.skip()
			}
			s.indent = uint32(l.column())
		case !valid[grenBlockCommentContent] && l.next() == '-':
			l.advance()
			next := l.next()
			// A minus without a space after it negates.
			if valid[grenMinusWithoutTrailingWhitespace] &&
				('a' <= next && next <= 'z' || 'A' <= next && next <= 'Z' || next == '(') {
				if !canMarkEnd {
					return 0, false
				}
				l.markEnd()
				return grenMinusWithoutTrailingWhitespace, true
			}
			if next != '-' || !hasNewline {
				return 0, false
			}
			// Line comments are like space here. After one the end must not be
			// marked, or the comment is lost.
			canMarkEnd = false
			l.advance()
			for l.next() != '\n' && !l.eof() {
				l.advance()
			}
		case l.eof():
			if valid[grenVirtualEndSection] {
				return grenVirtualEndSection, true
			}
			if valid[grenVirtualEndDecl] {
				return grenVirtualEndDecl, true
			}
			break space
		default:
			break space
		}
	}

	if grenIn(l, valid) {
		if !hasNewline {
			s.popIndent()
			return grenVirtualEndSection, true
		}
		foundIn = true
	}

	if valid[grenVirtualOpenSection] && !l.eof() {
		s.indents = append(s.indents, byte(l.column()))
		return grenVirtualOpenSection, true
	}
	if valid[grenBlockCommentContent] {
		if !canMarkEnd {
			return 0, false
		}
		grenCommentContent(l)
		return grenBlockCommentContent, true
	}
	if hasNewline {
		s.unwind(l, foundIn)
		if token, ok := s.takeRunback(valid); ok {
			return token, true
		}
		if l.eof() && valid[grenVirtualEndSection] {
			return grenVirtualEndSection, true
		}
	}

	return 0, false
}

// grenCommentContent reads what is in a comment, up to the end of it.
func grenCommentContent(l *lexer) {
	l.markEnd()
	for l.next() != 0 {
		if l.next() != '{' && l.next() != '-' {
			l.advance()
		} else if l.next() == '-' {
			l.markEnd()
			l.advance()
			if l.next() == '}' {
				return
			}
		} else if grenBlockComment(l) {
			l.markEnd()
			l.advance()
			if l.next() == '-' {
				return
			}
		}
	}
}

// unwind sets runback to the tokens that lead to the indent of a new line.
func (s *grenScanner) unwind(l *lexer, foundIn bool) {
	s.runback = s.runback[:0]
	for len(s.indents) > 0 {
		top := uint32(s.indents[len(s.indents)-1])
		if s.indent > top {
			break
		}
		if s.indent < top {
			s.popIndent()
			s.runback = append(s.runback, grenEndSection)
			foundIn = false
			continue
		}
		if foundIn {
			s.runback = append(s.runback, grenEndSection)
			foundIn = false
			break
		}
		// A comment that comes next does not end a declaration.
		if l.next() == '-' {
			l.skip()
			if l.next() == '-' {
				break
			}
		}
		if l.next() == '{' {
			l.skip()
			if l.next() == '-' {
				break
			}
		}
		s.runback = append(s.runback, grenEndDecl)
		break
	}
	// The let can be in the line before that of the in.
	if foundIn {
		s.runback = append(s.runback, grenEndSection)
	}
	slices.Reverse(s.runback)
}

func (s *grenScanner) save(buf []byte) int {
	if 3+len(s.indents)+len(s.runback) >= len(buf) {
		return 0
	}
	n := min(len(s.runback), 255)
	buf[0] = byte(n)
	size := 1 + copy(buf[1:], s.runback[:n])
	binary.LittleEndian.PutUint32(buf[size:], s.indent)
	size += 4
	if len(s.indents) > 0 {
		size += copy(buf[size:], s.indents[1:])
	}
	return size
}

func (s *grenScanner) load(buf []byte) {
	s.indent = 0
	s.runback = s.runback[:0]
	s.indents = append(s.indents[:0], 0)
	if len(buf) == 0 || len(buf) < 5+int(buf[0]) {
		return
	}
	n := 1 + int(buf[0])
	s.runback = append(s.runback, buf[1:n]...)
	s.indent = binary.LittleEndian.Uint32(buf[n:])
	s.indents = append(s.indents, buf[n+4:]...)
}
