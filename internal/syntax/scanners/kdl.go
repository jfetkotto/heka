// The scanner of kdl, a port of src/scanner.c of https://github.com/amaanq/tree-sitter-kdl.
// Copyright (c) 2023 Amaan Qureshi, Andrew Hlynskyi, MIT License.

package scanners

import (
	"encoding/binary"
	"math"
)

func init() { known["kdl"] = func() scanner { return &kdlScanner{} } }

const (
	kdlEOF = iota
	kdlComment
	kdlRawStart
	kdlRawContent
	kdlRawEnd
)

// kdlScanner knows the raw string that it is in.
type kdlScanner struct {
	hashes    uint32
	multiline bool
	newlines  bool // whether the string can have line ends
}

func (s *kdlScanner) save(buf []byte) int {
	buf[0] = 0
	if s.multiline {
		buf[0] |= 1
	}
	if s.newlines {
		buf[0] |= 2
	}
	binary.LittleEndian.PutUint32(buf[1:], s.hashes)
	return 5
}

func (s *kdlScanner) load(buf []byte) {
	*s = kdlScanner{}
	if len(buf) != 5 {
		return
	}
	s.multiline = buf[0]&1 != 0
	s.newlines = buf[0]&2 != 0
	s.hashes = binary.LittleEndian.Uint32(buf[1:])
}

func (s *kdlScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[kdlRawContent] || valid[kdlRawEnd] {
		return s.rawBody(l, valid)
	}
	if valid[kdlEOF] && l.eof() {
		return kdlEOF, true
	}
	if valid[kdlRawStart] && (l.next() == 'r' || l.next() == '#') {
		return kdlRawStart, s.rawStart(l)
	}
	if valid[kdlComment] && l.next() == '/' {
		return kdlComment, kdlScanComment(l)
	}
	return 0, false
}

func kdlNewline(c rune) bool {
	switch c {
	case '\r', '\n', 0x85, 0x0b, 0x0c, 0x2028, 0x2029:
		return true
	}
	return false
}

// kdlConsume reads c n times, and reports whether it was there that often.
func kdlConsume(l *lexer, c rune, n uint32) bool {
	for range n {
		if l.next() != c {
			return false
		}
		l.advance()
	}
	return true
}

func (s *kdlScanner) rawStart(l *lexer) bool {
	legacy := l.next() == 'r'
	if legacy {
		l.advance()
	}
	hashes := uint32(0)
	for l.next() == '#' && hashes < math.MaxUint32 {
		hashes++
		l.advance()
	}
	if !legacy && hashes == 0 || l.next() != '"' {
		return false
	}
	l.advance()
	l.markEnd()

	multiline := false
	if l.next() == '"' {
		l.advance()
		if l.next() == '"' {
			l.advance()
			if !kdlNewline(l.next()) {
				return false
			}
			cr := l.next() == '\r'
			l.advance()
			if cr && l.next() == '\n' {
				l.advance()
			}
			l.markEnd()
			multiline = true
		}
	}
	*s = kdlScanner{hashes, multiline, legacy || multiline}
	return true
}

func (s *kdlScanner) rawBody(l *lexer, valid []bool) (int, bool) {
	quotes := uint32(1)
	if s.multiline {
		quotes = 3
	}
	content := false
	l.markEnd()
	for {
		if l.eof() || !s.newlines && kdlNewline(l.next()) {
			return 0, false
		}
		if l.next() == '"' {
			if kdlConsume(l, '"', quotes) && kdlConsume(l, '#', s.hashes) {
				if content {
					return kdlRawContent, valid[kdlRawContent]
				}
				if !valid[kdlRawEnd] {
					return 0, false
				}
				l.markEnd()
				*s = kdlScanner{}
				return kdlRawEnd, true
			}
		} else {
			l.advance()
		}
		content = true
		l.markEnd()
	}
}

func kdlScanComment(l *lexer) bool {
	l.advance()
	if l.next() != '*' {
		return false
	}
	l.advance()
	for depth := 1; depth > 0; {
		if l.eof() {
			return false
		}
		c := l.next()
		l.advance()
		if c == '/' && l.next() == '*' {
			depth++
			l.advance()
		} else if c == '*' && l.next() == '/' {
			depth--
			l.advance()
		}
	}
	return true
}
