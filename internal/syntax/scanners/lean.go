// The scanner of lean, a port of src/scanner.c of https://github.com/Julian/tree-sitter-lean.
// Copyright (c) 2024 Julian Berman, MIT License.

package scanners

import "encoding/binary"

func init() { known["lean"] = func() scanner { return &leanScanner{indents: []uint16{0}} } }

const (
	leanIdent = iota
	leanBlockComment
	leanDocComment
	leanModuleDocComment
	leanRawString
	leanIndent
	leanDedent
	leanNewline
	leanNormOpen
	leanNormClose
	leanErrorSentinel
)

// leanScanner knows the columns at which the open blocks begin, the first of
// which is 0.
type leanScanner struct{ indents []uint16 }

func (s *leanScanner) save(buf []byte) int {
	n := 0
	for _, v := range s.indents {
		if n+2 > maxState {
			break
		}
		binary.LittleEndian.PutUint16(buf[n:], v)
		n += 2
	}
	return n
}

func (s *leanScanner) load(buf []byte) {
	s.indents = s.indents[:0]
	for ; len(buf) >= 2; buf = buf[2:] {
		s.indents = append(s.indents, binary.LittleEndian.Uint16(buf))
	}
	if len(s.indents) == 0 {
		s.indents = append(s.indents, 0)
	}
}

func (s *leanScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[leanErrorSentinel] {
		return 0, false
	}
	// Before white space is skipped, as that is what layout is made of.
	if valid[leanIndent] || valid[leanDedent] || valid[leanNewline] {
		if token, ok := s.layout(l, valid); ok {
			return token, true
		}
	}
	for l.next() == ' ' || l.next() == '\t' || l.next() == '\r' || l.next() == '\n' {
		l.skip()
	}

	// The bars of a norm are the same at both ends. One closes wherever that
	// is possible, and takes a ₊ after it along.
	if l.next() == '‖' && (valid[leanNormOpen] || valid[leanNormClose]) {
		l.advance()
		if valid[leanNormClose] {
			if l.next() == '₊' {
				l.advance()
			}
			l.markEnd()
			return leanNormClose, true
		}
		l.markEnd()
		return leanNormOpen, true
	}

	if (valid[leanBlockComment] || valid[leanDocComment] || valid[leanModuleDocComment]) && l.next() == '/' {
		return leanComment(l, valid)
	}

	// An r begins a raw string or a name.
	if l.next() == 'r' && (valid[leanRawString] || valid[leanIdent]) {
		l.advance()
		if valid[leanRawString] && (l.next() == '"' || l.next() == '#') {
			return leanRawString, leanScanRawString(l)
		}
		if valid[leanIdent] {
			return leanIdent, leanRestOfIdent(l, false)
		}
		return 0, false
	}

	if valid[leanIdent] {
		return leanIdent, leanScanIdent(l)
	}
	return 0, false
}

func leanLetterLike(c rune) bool {
	return 0x3b1 <= c && c <= 0x3c9 && c != 0x3bb ||
		0x391 <= c && c <= 0x3a9 && c != 0x3a0 && c != 0x3a3 ||
		0x3ca <= c && c <= 0x3fb ||
		0x1f00 <= c && c <= 0x1ffe ||
		0x2100 <= c && c <= 0x214f ||
		0x1d400 <= c && c <= 0x1d7ff ||
		0xc0 <= c && c <= 0xff && c != 0xd7 && c != 0xf7 ||
		0x100 <= c && c <= 0x17f
}

func leanSubscript(c rune) bool {
	return 0x2080 <= c && c <= 0x2089 || 0x2090 <= c && c <= 0x209c ||
		0x1d62 <= c && c <= 0x1d6a || c == 0x2c7c
}

func leanIdentFirst(c rune) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c == '_' || leanLetterLike(c)
}

func leanIdentRest(c rune) bool {
	return leanIdentFirst(c) || isDigit(c) || c == '\'' || c == '!' || c == '?' || leanSubscript(c)
}

// leanIdentPart reads one part of a name, which is between « and » if it is
// not an ordinary word.
func leanIdentPart(l *lexer) bool {
	if l.next() == '«' {
		l.advance()
		for l.next() != 0 && l.next() != '»' && l.next() != '\n' {
			l.advance()
		}
		if l.next() != '»' {
			return false
		}
		l.advance()
		return true
	}
	if !leanIdentFirst(l.next()) {
		return false
	}
	l.advance()
	for leanIdentRest(l.next()) {
		l.advance()
	}
	return true
}

// leanIdentParts reads the parts of a name that come after a dot, and reports
// whether there are any.
func leanIdentParts(l *lexer) bool {
	found := false
	for l.next() == '.' {
		l.advance()
		if l.next() != '«' && !leanIdentFirst(l.next()) {
			break
		}
		found = true
		if !leanIdentPart(l) {
			break
		}
		l.markEnd()
	}
	return found
}

// leanRestOfIdent reads what comes after the first character of a name. It
// fails if the name is a plain word, which the lexer of the grammar finds, as
// that can tell keywords. Unusual says that the first character was not ASCII.
func leanRestOfIdent(l *lexer, unusual bool) bool {
	for leanIdentRest(l.next()) {
		if l.next() >= 0x80 {
			unusual = true
		}
		l.advance()
	}
	l.markEnd()
	return leanIdentParts(l) || unusual
}

func leanScanIdent(l *lexer) bool {
	c := l.next()
	if c == '«' {
		if !leanIdentPart(l) {
			return false
		}
		l.markEnd()
		leanIdentParts(l)
		return true
	}
	if !leanIdentFirst(c) {
		return false
	}
	l.advance()
	return leanRestOfIdent(l, c >= 0x80)
}

func leanComment(l *lexer, valid []bool) (int, bool) {
	l.advance()
	if l.next() != '-' {
		return 0, false
	}
	l.advance()

	kind := leanBlockComment
	switch {
	case l.next() == '-' && valid[leanDocComment]:
		l.advance()
		kind = leanDocComment
	case l.next() == '!' && valid[leanModuleDocComment]:
		l.advance()
		kind = leanModuleDocComment
	case !valid[leanBlockComment]:
		return 0, false
	}

	for depth := 1; depth > 0; {
		if l.eof() {
			return 0, false
		}
		c := l.next()
		l.advance()
		if c == '/' && l.next() == '-' {
			l.advance()
			depth++
		} else if c == '-' && l.next() == '/' {
			l.advance()
			depth--
		}
	}
	return kind, true
}

// leanScanRawString reads a string such as r#"a"#, after its r.
func leanScanRawString(l *lexer) bool {
	hashes := 0
	for l.next() == '#' {
		l.advance()
		hashes++
	}
	if l.next() != '"' {
		return false
	}
	l.advance()
	for !l.eof() {
		quote := l.next() == '"'
		l.advance()
		if !quote {
			continue
		}
		seen := 0
		for seen < hashes && l.next() == '#' {
			l.advance()
			seen++
		}
		if seen == hashes {
			return true
		}
	}
	return false
}

// layout compares the indentation of the next line that is not empty with that
// of the block, if this is the end of a line.
func (s *leanScanner) layout(l *lexer, valid []bool) (int, bool) {
	for l.next() == ' ' || l.next() == '\t' || l.next() == '\r' {
		l.skip()
	}
	if l.next() != '\n' && !l.eof() {
		return 0, false
	}

	indent := uint32(0)
	newline := false
line:
	for {
		switch l.next() {
		case '\n':
			indent = 0
			newline = true
		case ' ':
			indent++
		case '\t':
			indent += 8
		case '\r':
		default:
			break line
		}
		l.skip()
	}
	last := len(s.indents) - 1
	if l.eof() {
		if valid[leanDedent] && last > 0 {
			s.indents = s.indents[:last]
			return leanDedent, true
		}
		return 0, false
	}
	if !newline {
		return 0, false
	}

	// A line that begins with a bar goes on with the rule before it.
	if l.next() == '|' {
		return 0, false
	}
	top := uint32(s.indents[last])
	switch {
	case indent > top && valid[leanIndent]:
		s.indents = append(s.indents, uint16(indent))
		return leanIndent, true
	case indent < top && valid[leanDedent]:
		s.indents = s.indents[:last]
		return leanDedent, true
	case indent == top && valid[leanNewline]:
		return leanNewline, true
	}
	return 0, false
}
