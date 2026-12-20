// The scanner of tql, a port of src/scanner.c of https://github.com/tenzir/tree-sitter-tql.
// Apache License 2.0. Its LICENSE names no holder of the copyright; its author is Tenzir.

package scanners

import (
	"encoding/binary"
	"math"
)

func init() { known["tql"] = func() scanner { return &tqlScanner{} } }

const (
	tqlUnterminatedFormatText = iota
	tqlFormatOpen
	tqlFormatClose
	tqlLbrace
	tqlRbrace
	tqlFormatLbrace
	tqlFormatRbrace
	tqlRecoveryFormatText
	tqlRecoveryFormatString
	tqlStatementFormatString
	tqlNever         // no token, for parts of the grammar used in recovery only
	tqlErrorSentinel // valid in error recovery only
)

// tqlOutcome is that of skipping a literal.
type tqlOutcome int

const (
	tqlClosed tqlOutcome = iota
	tqlUnclosed
	tqlUnknown // nested too deeply to tell, so it is left to the grammar
)

const (
	tqlMaxNesting     = 64  // of format strings when looking ahead
	tqlMaxFormatDepth = 128 // of open format strings with known braces
	tqlMaxHashes      = 8   // of raw and byte strings
)

type tqlScanner struct {
	// depth is how many format strings are open, and overflow how many more
	// than tqlMaxFormatDepth.
	depth    int
	overflow uint32
	// braces has how many are open in the replacement that each format string
	// is in, or 0 if it is in none.
	braces [tqlMaxFormatDepth]uint32
}

func (s *tqlScanner) save(buf []byte) int {
	if s.depth == 0 && s.overflow == 0 {
		return 0
	}
	out := append(buf[:0], byte(s.depth))
	out = binary.LittleEndian.AppendUint32(out, s.overflow)
	for _, n := range s.braces[:s.depth] {
		out = binary.LittleEndian.AppendUint32(out, n)
	}
	return len(out)
}

func (s *tqlScanner) load(buf []byte) {
	s.depth = 0
	s.overflow = 0
	if len(buf) < 5 {
		return
	}
	depth := int(buf[0])
	if depth > tqlMaxFormatDepth || len(buf) < 5+4*depth {
		return
	}
	s.depth = depth
	s.overflow = binary.LittleEndian.Uint32(buf[1:])
	for i := range depth {
		s.braces[i] = binary.LittleEndian.Uint32(buf[5+4*i:])
	}
}

// top returns the braces of the innermost format string, or nil if they are
// not known or none is open.
func (s *tqlScanner) top() *uint32 {
	if s.depth == 0 || s.overflow > 0 {
		return nil
	}
	return &s.braces[s.depth-1]
}

func (s *tqlScanner) push() {
	if s.depth < tqlMaxFormatDepth {
		s.braces[s.depth] = 0
		s.depth++
	} else if s.overflow < math.MaxUint32 {
		s.overflow++
	}
}

func (s *tqlScanner) pop() {
	if s.overflow > 0 {
		s.overflow--
	} else if s.depth > 0 {
		s.depth--
	}
}

func tqlIsWord(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || isDigit(c) || c == '_' || c == '$'
}

// tqlSkipExtras skips blanks and line breaks after a backslash. It returns
// false at the end of the text or a backslash that is something else.
func tqlSkipExtras(l *lexer) bool {
	for !l.eof() {
		switch l.next() {
		case ' ', '\t', '\r':
			l.skip()
		case '\\':
			l.skip()
			for l.next() == ' ' || l.next() == '\t' {
				l.skip()
			}
			if l.next() != '\n' {
				return false
			}
			l.skip()
		default:
			return true
		}
	}
	return false
}

// tqlQuoted skips a plain or byte string from its opening quote.
func tqlQuoted(l *lexer) tqlOutcome {
	l.advance()
	for !l.eof() {
		c := l.next()
		l.advance()
		if c == '"' {
			return tqlClosed
		}
		if c == '\\' {
			if l.eof() {
				break
			}
			l.advance()
		}
	}
	return tqlUnclosed
}

// tqlHashed skips a raw string, or a byte string with hashes, from its opening
// quote. A backslash escapes a character only if escapes is set.
func tqlHashed(l *lexer, hashes int, escapes bool) tqlOutcome {
	l.advance()
	for !l.eof() {
		c := l.next()
		l.advance()
		if escapes && c == '\\' {
			if !l.eof() {
				l.advance()
			}
			continue
		}
		if c != '"' {
			continue
		}
		count := 0
		for count < hashes && l.next() == '#' {
			l.advance()
			count++
		}
		if count == hashes {
			return tqlClosed
		}
	}
	return tqlUnclosed
}

// tqlComment skips a comment after its first slash.
func tqlComment(l *lexer) tqlOutcome {
	line := l.next() == '/'
	l.advance()
	if line {
		for !l.eof() && l.next() != '\n' {
			l.advance()
		}
		if l.eof() {
			return tqlUnclosed
		}
		return tqlClosed
	}
	star := false
	for !l.eof() {
		c := l.next()
		l.advance()
		if star && c == '/' {
			return tqlClosed
		}
		star = c == '*'
	}
	return tqlUnclosed
}

// tqlWord skips a word, and the string that it is the prefix of if that has
// hashes or is a format string. Other strings are left to the caller.
func tqlWord(l *lexer, nesting int) tqlOutcome {
	var start [3]rune
	length := 0
	for tqlIsWord(l.next()) {
		if length < len(start) {
			start[length] = l.next()
		}
		length++
		l.advance()
	}
	word := ""
	if length <= len(start) {
		word = string(start[:length])
	}
	if word == "r" || word == "br" || word == "b" && l.next() == '#' {
		hashes := 0
		for l.next() == '#' {
			l.advance()
			hashes++
		}
		if l.next() == '"' && hashes <= tqlMaxHashes {
			return tqlHashed(l, hashes, word == "b")
		}
		return tqlClosed
	}
	if word == "f" && l.next() == '"' {
		l.advance()
		return tqlFormat(l, nesting+1, 0)
	}
	return tqlClosed
}

// tqlFormat skips the rest of a format string, with what is in its
// replacements. braces is how many are open at the start.
func tqlFormat(l *lexer, nesting, braces int) tqlOutcome {
	if nesting > tqlMaxNesting {
		return tqlUnknown
	}
	for !l.eof() {
		c := l.next()
		if braces == 0 {
			l.advance()
			switch c {
			case '"':
				return tqlClosed
			case '\\':
				if l.eof() {
					return tqlUnclosed
				}
				l.advance()
			case '{':
				// Two of them stand for a brace.
				if l.next() == '{' {
					l.advance()
				} else {
					braces = 1
				}
			}
			continue
		}
		outcome := tqlClosed
		if c == '"' {
			outcome = tqlQuoted(l)
		} else if tqlIsWord(c) {
			outcome = tqlWord(l, nesting)
		} else {
			l.advance()
			switch c {
			case '{':
				braces++
			case '}':
				braces--
			case '/':
				if l.next() == '/' || l.next() == '*' {
					outcome = tqlComment(l)
				}
			}
		}
		if outcome != tqlClosed {
			return outcome
		}
	}
	return tqlUnclosed
}

// tqlWholeFormat reads a whole format string.
func tqlWholeFormat(l *lexer) bool {
	for _, c := range `f"` {
		if l.next() != c {
			return false
		}
		l.advance()
	}
	return tqlFormat(l, 0, 0) == tqlClosed
}

// text finds a token directly in a format string, where blanks count.
func (s *tqlScanner) text(l *lexer, valid []bool) (int, bool) {
	recovering := valid[tqlErrorSentinel]
	if valid[tqlFormatClose] && l.next() == '"' {
		l.advance()
		s.pop()
		return tqlFormatClose, true
	}
	if !recovering && valid[tqlUnterminatedFormatText] {
		if !valid[tqlFormatLbrace] || l.next() != '{' {
			if tqlFormat(l, 0, 0) == tqlUnclosed {
				s.pop()
				return tqlUnterminatedFormatText, true
			}
			return 0, false
		}
		l.advance()
		l.markEnd()
		braces := 1
		if l.next() == '{' {
			// Two of them stand for a brace, and are part of the text.
			l.advance()
			braces = 0
		}
		if tqlFormat(l, 0, braces) == tqlUnclosed {
			l.markEnd()
			s.pop()
			return tqlUnterminatedFormatText, true
		}
		if braces == 0 {
			return 0, false
		}
		*s.top() = 1
		return tqlFormatLbrace, true
	}
	if valid[tqlFormatLbrace] && l.next() == '{' {
		l.advance()
		l.markEnd()
		if l.next() == '{' {
			return 0, false
		}
		*s.top() = 1
		return tqlFormatLbrace, true
	}
	if recovering && valid[tqlRecoveryFormatText] {
		return tqlRecoveryFormatText, tqlRecoverText(l)
	}
	return 0, false
}

// tqlRecoverText reads the text of a format string up to a replacement or the
// closing quote, and reports whether there was any.
func tqlRecoverText(l *lexer) bool {
	consumed := false
	for !l.eof() && l.next() != '"' {
		switch l.next() {
		case '{':
			l.markEnd()
			l.advance()
			if l.next() != '{' {
				return consumed
			}
			l.advance()
		case '\\':
			l.advance()
			if !l.eof() {
				l.advance()
			}
		default:
			l.advance()
		}
		l.markEnd()
		consumed = true
	}
	return consumed
}

// rbrace reads a closing brace, which ends a replacement or something in one.
func (s *tqlScanner) rbrace(l *lexer, valid []bool) (int, bool) {
	braces := s.top()
	inside := braces != nil && *braces > 0
	format := valid[tqlFormatRbrace]
	if valid[tqlErrorSentinel] {
		// Both are valid in recovery, so it depends on what is open.
		format = inside && *braces == 1
	}
	switch {
	case format && valid[tqlFormatRbrace]:
		l.advance()
		if inside {
			*braces = 0
		}
		return tqlFormatRbrace, true
	case !format && valid[tqlRbrace]:
		l.advance()
		if inside && *braces > 1 {
			*braces--
		}
		return tqlRbrace, true
	}
	return 0, false
}

func (s *tqlScanner) scan(l *lexer, valid []bool) (int, bool) {
	recovering := valid[tqlErrorSentinel]
	braces := s.top()
	if braces != nil && *braces == 0 {
		return s.text(l, valid)
	}

	// With too many open format strings to count braces, the tokens still
	// work outside of recovery.
	if !recovering && s.overflow > 0 {
		if valid[tqlFormatClose] && l.next() == '"' {
			l.advance()
			s.pop()
			return tqlFormatClose, true
		}
		if valid[tqlFormatLbrace] && l.next() == '{' {
			l.advance()
			l.markEnd()
			return tqlFormatLbrace, l.next() != '{'
		}
	}

	if !tqlSkipExtras(l) {
		return 0, false
	}

	if valid[tqlLbrace] && l.next() == '{' {
		l.advance()
		if braces != nil && *braces < math.MaxUint32 {
			*braces++
		}
		return tqlLbrace, true
	}
	if l.next() == '}' {
		return s.rbrace(l, valid)
	}

	if !recovering && valid[tqlFormatOpen] && l.next() == 'f' {
		l.advance()
		if l.next() != '"' {
			return 0, false
		}
		l.advance()
		s.push()
		return tqlFormatOpen, true
	}
	if recovering && valid[tqlRecoveryFormatString] && tqlWholeFormat(l) {
		return tqlRecoveryFormatString, true
	}
	if !recovering && valid[tqlStatementFormatString] && tqlWholeFormat(l) {
		return tqlStatementFormatString, true
	}
	return 0, false
}
