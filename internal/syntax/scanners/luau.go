// The scanner of luau, a port of src/scanner.c of https://github.com/polychromatist/tree-sitter-luau.
// Copyright (c) 2024 polychromatist, MIT License.

package scanners

import (
	"encoding/binary"
	"slices"
)

func init() { known["luau"] = func() scanner { return &luauScanner{implicit: true} } }

// The keywords are the externals before these.
const (
	luauCommentStart = iota + 21
	luauCommentContent
	luauCommentEnd
	luauStringStart
	luauStringContent
	luauStringEnd
	luauInterpStart
	luauInterpContent
	luauInterpBraceOpen
	luauInterpBraceClose
	luauInterpEnd
	luauSimpleEscape
	luauUnicodeEscape
	luauDecEscape
	luauHexEscape
)

// luauKeywords are in the order of the externals.
var luauKeywords = [...]string{
	"true", "or", "not", "then", "break", "nil", "if", "else", "false", "return", "while",
	"in", "repeat", "elseif", "function", "end", "for", "until", "local", "do", "and",
}

// luauMode is what the scanner is in the middle of.
type luauMode byte

const (
	luauShortComment luauMode = iota + 1
	luauSingleQuoted
	luauDoubleQuoted
	luauLongComment
	luauLongString
	luauTick       // a string between backticks
	luauExpression // an expression in a string between backticks
	luauEscape     // at the backslash of an escape sequence
)

type luauScanner struct {
	started  luauMode
	stashed  luauMode // what an escape sequence is in
	depth    uint32   // how many = the long comment or string began with
	nested   uint32   // how many expressions in strings it is in
	implicit bool     // the backslash of the escape sequence is read already
}

func (s *luauScanner) save(buf []byte) int {
	buf[0] = byte(s.started)
	buf[1] = byte(s.stashed)
	binary.BigEndian.PutUint16(buf[2:], uint16(s.depth))
	binary.BigEndian.PutUint16(buf[4:], uint16(s.nested))
	buf[6] = 0 // implicit is not kept
	return 7
}

func (s *luauScanner) load(buf []byte) {
	if len(buf) != 7 {
		*s = luauScanner{implicit: true}
		return
	}
	*s = luauScanner{
		started: luauMode(buf[0]),
		stashed: luauMode(buf[1]),
		depth:   uint32(binary.BigEndian.Uint16(buf[2:])),
		nested:  uint32(binary.BigEndian.Uint16(buf[4:])),
	}
}

// release sets the state to that after a string or comment.
func (s *luauScanner) release() {
	s.started = 0
	if s.nested > 0 {
		s.started = luauExpression
	}
}

func luauTake(l *lexer, c rune) bool {
	if l.next() != c {
		return false
	}
	l.advance()
	return true
}

func luauSkipSpace(l *lexer) {
	for isSpace(l.next()) {
		l.skip()
	}
}

func luauLineEnd(l *lexer) bool { return l.eof() || l.next() == '\n' }

// luauDepth reads every = there is, and returns how many.
func luauDepth(l *lexer) uint32 {
	n := uint32(0)
	for luauTake(l, '=') {
		n++
	}
	return n
}

func (s *luauScanner) scan(l *lexer, valid []bool) (int, bool) {
	switch s.started {
	case luauEscape:
		return s.escape(l, valid)
	case luauShortComment:
		return s.comment(l, valid)
	case luauTick, luauDoubleQuoted, luauSingleQuoted:
		var token int
		var ok bool
		switch s.started {
		case luauTick:
			token, ok = s.tickString(l, valid)
		case luauDoubleQuoted:
			token, ok = s.quoted(l, valid, '"')
		default:
			token, ok = s.quoted(l, valid, '\'')
		}
		if !ok && s.started == luauEscape {
			return s.escape(l, valid)
		}
		return token, ok
	case luauLongComment:
		return s.long(l, valid, luauCommentContent, luauCommentEnd)
	case luauLongString:
		return s.long(l, valid, luauStringContent, luauStringEnd)
	case luauExpression:
		luauSkipSpace(l)
		if valid[luauInterpBraceClose] && luauTake(l, '}') {
			s.nested--
			s.started = luauTick
			return luauInterpBraceClose, true
		}
	}
	return s.start(l, valid)
}

// start finds tokens that are not in a string or comment.
func (s *luauScanner) start(l *lexer, valid []bool) (int, bool) {
	luauSkipSpace(l)
	if valid[luauCommentStart] && luauTake(l, '-') {
		if !luauTake(l, '-') {
			return 0, false
		}
		s.started = luauShortComment
		l.markEnd()
		if luauTake(l, '[') {
			depth := luauDepth(l)
			if luauTake(l, '[') {
				s.started = luauLongComment
				s.depth = depth
				l.markEnd()
			}
		}
		return luauCommentStart, true
	}

	if valid[luauStringStart] {
		if luauTake(l, '\'') {
			s.started = luauSingleQuoted
			return luauStringStart, true
		}
		if luauTake(l, '"') {
			s.started = luauDoubleQuoted
			return luauStringStart, true
		}
		if luauTake(l, '[') {
			depth := luauDepth(l)
			if luauTake(l, '[') {
				s.started = luauLongString
				s.depth = depth
				return luauStringStart, true
			}
			// C goes on here, with the bracket as a part of the next token,
			// so that t[nil] is an error.
			s.release()
			return 0, false
		}
	}

	if valid[luauInterpStart] && luauTake(l, '`') {
		s.started = luauTick
		return luauInterpStart, true
	}

	// C leaves "true", the first, out of this check.
	if !l.eof() && slices.Contains(valid[1:len(luauKeywords)], true) && luauNameChar(l.next()) {
		return s.keyword(l)
	}
	s.release()
	return 0, false
}

func luauNameChar(c rune) bool {
	return 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || c == '_'
}

// keyword finds keywords even where they are not valid, as they are never
// names.
func (s *luauScanner) keyword(l *lexer) (int, bool) {
	var name []byte
	l.markEnd()
	// C leaves out the digits, and finds the keyword end in the name end1.
	for luauNameChar(l.next()) || isDigit(l.next()) {
		name = append(name, byte(l.next()))
		l.advance()
	}
	s.release()
	token := slices.Index(luauKeywords[:], string(name))
	if token < 0 {
		return 0, false
	}
	l.markEnd()
	return token, true
}

// comment finds the parts of a comment of one line.
func (s *luauScanner) comment(l *lexer, valid []bool) (int, bool) {
	if luauLineEnd(l) {
		if valid[luauCommentEnd] {
			s.release()
			return luauCommentEnd, true
		}
	} else if valid[luauCommentContent] {
		for !luauLineEnd(l) {
			l.advance()
		}
		return luauCommentContent, true
	}
	return 0, false
}

// atEscape reports whether there is an escape sequence that is a token here,
// and makes it what the scanner is in. Those that only go on to the next line
// are not, and are read. Skip leaves them out of the token.
func (s *luauScanner) atEscape(l *lexer, skip bool) bool {
	if l.next() != '\\' {
		return false
	}
	step := l.advance
	if skip {
		step = l.skip
	}
	l.markEnd()
	for {
		l.advance()
		if l.eof() {
			return false
		}
		switch l.next() {
		case '\r':
			step()
			if l.eof() {
				return false
			}
			step()
		case '\n':
			step()
		case 'z':
			step()
			for !l.eof() && isSpace(l.next()) {
				step()
			}
		default:
			s.stashed = s.started
			s.started = luauEscape
			return true
		}
		l.markEnd()
		if l.next() != '\\' {
			return false
		}
	}
}

// escape finds the part of an escape sequence that the grammar does not.
func (s *luauScanner) escape(l *lexer, valid []bool) (int, bool) {
	if l.eof() {
		return 0, false
	}
	if s.implicit {
		s.implicit = false
	} else if !luauTake(l, '\\') {
		return 0, false
	}
	if l.eof() {
		return 0, false
	}

	token := luauSimpleEscape
	switch c := l.next(); {
	case c == 'u':
		token = luauUnicodeEscape
	case isDigit(c):
		token = luauDecEscape
	case c == 'x':
		token = luauHexEscape
	case c == '\r' || c == '\n' || c == 'z':
		return 0, false
	}
	if !valid[token] {
		return 0, false
	}
	if token != luauDecEscape {
		l.advance()
	}
	l.markEnd()
	s.started = s.stashed
	s.stashed = 0
	return token, true
}

// quoted finds the parts of a string that ends with the quote that it began
// with.
func (s *luauScanner) quoted(l *lexer, valid []bool, quote rune) (int, bool) {
	if s.atEscape(l, true) {
		s.implicit = true
		return 0, false
	}
	if luauTake(l, quote) && valid[luauStringEnd] {
		s.release()
		return luauStringEnd, true
	}
	if luauLineEnd(l) || !valid[luauStringContent] {
		return 0, false
	}
	for {
		if s.atEscape(l, false) {
			break
		}
		l.advance()
		if luauLineEnd(l) || l.next() == quote {
			break
		}
	}
	return luauStringContent, true
}

// tickString finds the parts of a string between backticks.
func (s *luauScanner) tickString(l *lexer, valid []bool) (int, bool) {
	end := l.next() == '`'
	brace := l.next() == '{'
	if s.atEscape(l, true) {
		s.implicit = true
		return 0, false
	}
	if valid[luauInterpEnd] && end {
		l.advance()
		s.release()
		return luauInterpEnd, true
	}
	if valid[luauInterpBraceOpen] && brace {
		l.advance()
		s.nested++
		s.started = luauExpression
		return luauInterpBraceOpen, true
	}
	if luauLineEnd(l) || !valid[luauInterpContent] {
		return 0, false
	}
	if !end && !brace {
		for l.next() != '{' && !s.atEscape(l, false) {
			l.advance()
			if luauLineEnd(l) || l.next() == '`' {
				break
			}
		}
	}
	return luauInterpContent, true
}

// long finds the parts of a comment or string that ends with brackets. The
// tokens are its content and end.
func (s *luauScanner) long(l *lexer, valid []bool, content, end int) (int, bool) {
	// closed reads the = between the brackets at the end.
	closed := func() bool {
		n := s.depth
		for n > 0 && luauTake(l, '=') {
			n--
		}
		return n == 0
	}
	read := false
	if valid[end] && luauTake(l, ']') {
		if closed() && luauTake(l, ']') {
			s.release()
			s.depth = 0
			return end, true
		}
		read = true
	}
	if !valid[content] {
		return 0, false
	}
	if !read {
		if l.eof() {
			return 0, false
		}
		l.advance()
	}
	for {
		l.markEnd()
		if luauTake(l, ']') {
			if !closed() {
				continue
			}
			if luauTake(l, ']') {
				break
			}
		}
		if l.eof() {
			break
		}
		l.advance()
	}
	return content, true
}
