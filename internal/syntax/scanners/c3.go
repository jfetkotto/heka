// The scanner of c3, a port of src/scanner.c of https://github.com/c3lang/tree-sitter-c3.
// Copyright (c) 2024 Christian Buttner, MIT License.

package scanners

func init() { known["c3"] = func() scanner { return c3Scanner{} } }

const (
	c3BlockCommentText = iota
	c3BlockCommentEndOrEOF
	c3DocCommentText
	c3RealLiteral
	c3ErrorSentinel
)

type c3Scanner struct{ stateless }

// c3BlockText reads a block comment, which can have others inside, up to its
// end or that of the text.
func c3BlockText(l *lexer) {
	for stack := 0; ; {
		if l.eof() {
			l.markEnd()
			return
		}
		switch l.next() {
		case '/':
			l.advance()
			if l.next() == '*' {
				l.advance()
				stack++
			}
		case '*':
			l.markEnd()
			l.advance()
			if l.next() == '/' {
				l.advance()
				stack--
				if stack == -1 {
					return
				}
			}
		default:
			l.advance()
		}
	}
}

func c3BlockEnd(l *lexer) bool {
	if l.eof() {
		l.markEnd()
		return true
	}
	if l.next() == '*' {
		l.advance()
		if l.next() == '/' {
			l.advance()
			l.markEnd()
			return true
		}
	}
	return false
}

func c3IsSpace(c rune) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == '\v'
}

// c3DocText reads a doc comment up to its end or an @ that starts a line.
func c3DocText(l *lexer) bool {
	prev := '\n'
	hasText := false
	for {
		if l.eof() {
			l.markEnd()
			return false
		}
		c := l.next()
		if c == '@' && prev == '\n' {
			return hasText
		} else if c == '*' {
			l.advance()
			if l.next() == '>' {
				return hasText
			}
			// C goes on after the next character, which can be a * as well.
			l.markEnd()
			hasText, prev = true, c
			continue
		}
		l.advance()
		if !c3IsSpace(c) {
			l.markEnd()
			hasText = true
			prev = c
		} else if c == '\n' {
			prev = c
		}
	}
}

// c3RealType reads the suffix of a real number. C keeps only the low byte of
// the character.
func c3RealType(l *lexer) bool {
	c := byte(l.next() | 32)
	if c == 'f' || c == 'd' {
		l.advance()
		return true
	}
	return false
}

// c3Digits reads one or more digits, with underscores after the first one if
// under is set.
func c3Digits(l *lexer, digit func(rune) bool, under bool) bool {
	if !digit(l.next()) {
		return false
	}
	l.advance()
	for digit(l.next()) || under && l.next() == '_' {
		l.advance()
	}
	return true
}

// c3Exponent reads an exponent from its letter.
func c3Exponent(l *lexer) bool {
	l.advance()
	if l.next() == '+' || l.next() == '-' {
		l.advance()
	}
	return c3Digits(l, isDigit, false)
}

func c3Real(l *lexer) bool {
	c := l.next()
	if !isDigit(c) {
		return false
	}
	l.advance()

	if c == '0' && l.next()|32 == 'x' {
		l.advance()
		if !c3Digits(l, isHex, true) {
			return false
		}
		if l.next() == '.' {
			l.advance()
			if l.next() == '.' {
				return false
			}
			c3Digits(l, isHex, true)
		}
		// The exponent is required.
		if l.next()|32 != 'p' || !c3Exponent(l) {
			return false
		}
	} else {
		for isDigit(l.next()) || l.next() == '_' {
			l.advance()
		}
		if c3RealType(l) {
			return true
		}
		hasFraction, hasExponent := false, false
		if l.next() == '.' {
			hasFraction = true
			l.advance()
			if l.next() == '.' {
				return false
			}
			c3Digits(l, isDigit, true)
		}
		if l.next()|32 == 'e' {
			hasExponent = true
			if !c3Exponent(l) {
				return false
			}
		}
		if !hasFraction && !hasExponent {
			return false
		}
	}
	c3RealType(l)
	return true
}

func (c3Scanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[c3ErrorSentinel] {
		return 0, false
	}
	if valid[c3BlockCommentText] {
		c3BlockText(l)
		return c3BlockCommentText, true
	}
	if valid[c3BlockCommentEndOrEOF] && c3BlockEnd(l) {
		return c3BlockCommentEndOrEOF, true
	}
	for c3IsSpace(l.next()) {
		l.skip()
	}
	if valid[c3DocCommentText] && c3DocText(l) {
		return c3DocCommentText, true
	}
	if valid[c3RealLiteral] && c3Real(l) {
		return c3RealLiteral, true
	}
	return 0, false
}
