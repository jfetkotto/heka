// The scanner of moonbit, a port of src/scanner.c of https://github.com/moonbitlang/tree-sitter-moonbit.
// Apache License 2.0. Its LICENSE names no holder of the copyright; its author is the Moonbit Language Team.

package scanners

import "unicode"

func init() { known["moonbit"] = func() scanner { return &moonbitScanner{} } }

const (
	moonbitScannerReset = iota
	moonbitAutomaticSemicolon
	moonbitSemicolon
	moonbitMultilineStringSeparator
	moonbitMultilineInterpolationSeparator
	moonbitFloatLiteral
	moonbitForKeyword
	moonbitErrorSentinel
)

type moonbitScanner struct {
	removeSemi      bool // no semicolon comes from the next line break
	multilineString bool // the last line was one of a string
}

func (s *moonbitScanner) save(buf []byte) int {
	buf[0], buf[1] = 0, 0
	if s.removeSemi {
		buf[0] = 1
	}
	if s.multilineString {
		buf[1] = 1
	}
	return 2
}

func (s *moonbitScanner) load(buf []byte) {
	*s = moonbitScanner{}
	if len(buf) == 2 {
		s.removeSemi = buf[0] != 0
		s.multilineString = buf[1] != 0
	}
}

// moonbitIsBlank is iswblank of C.
func moonbitIsBlank(c rune) bool {
	return c == '\t' || unicode.Is(unicode.Zs, c) && isSpace(c)
}

// moonbitSkipSpaces skips blanks, but no line break where that can be a
// semicolon.
func moonbitSkipSpaces(l *lexer, valid []bool) {
	space := isSpace
	if valid[moonbitAutomaticSemicolon] {
		space = moonbitIsBlank
	}
	for space(l.next()) && !l.eof() {
		l.skip()
	}
}

// moonbitResult says whether there was a float.
type moonbitResult int

const (
	moonbitFloatOK  moonbitResult = iota
	moonbitFloatNot               // no number
	moonbitFloatErr               // a number of another kind
)

// moonbitDigits reads digits and underscores.
func moonbitDigits(l *lexer, digit func(rune) bool) {
	for digit(l.next()) || l.next() == '_' {
		l.advance()
	}
}

// moonbitFraction reads a float after its point.
func moonbitFraction(l *lexer) moonbitResult {
	if l.next() == '.' {
		return moonbitFloatErr
	}
	moonbitDigits(l, isDigit)
	if l.next() == 'e' || l.next() == 'E' {
		l.advance()
		if l.next() == '+' || l.next() == '-' {
			l.advance()
		}
		moonbitDigits(l, isDigit)
	}
	return moonbitFloatOK
}

// moonbitDecimal reads a float after its first digits.
func moonbitDecimal(l *lexer) moonbitResult {
	moonbitDigits(l, isDigit)
	if l.next() != '.' {
		return moonbitFloatErr
	}
	l.advance()
	return moonbitFraction(l)
}

func moonbitFloat(l *lexer, valid []bool) moonbitResult {
	moonbitSkipSpaces(l, valid)
	if !isDigit(l.next()) {
		return moonbitFloatNot
	}
	if l.next() != '0' {
		l.advance()
		return moonbitDecimal(l)
	}
	l.advance()
	if l.next() == '.' {
		l.advance()
		return moonbitFraction(l)
	}
	if isDigit(l.next()) {
		l.advance()
		return moonbitDecimal(l)
	}
	if l.next() != 'x' && l.next() != 'X' {
		return moonbitFloatErr
	}
	l.advance()
	moonbitDigits(l, isHex)
	if l.next() != '.' {
		return moonbitFloatErr
	}
	l.advance()
	if l.next() == '.' {
		return moonbitFloatErr
	}
	moonbitDigits(l, isHex)
	if l.next() == 'p' || l.next() == 'P' {
		l.advance()
		if l.next() == '+' || l.next() == '-' {
			l.advance()
		}
		for isDigit(l.next()) {
			l.advance()
		}
	}
	return moonbitFloatOK
}

// moonbitASI says what a line break does.
type moonbitASI int

const (
	moonbitRemove moonbitASI = iota // it is only a blank
	moonbitInsert                   // it is a semicolon
	moonbitSkip                     // a comment follows, so it is not known yet
)

// moonbitRemoveIf returns moonbitRemove if ok, and moonbitInsert otherwise.
func moonbitRemoveIf(ok bool) moonbitASI {
	if ok {
		return moonbitRemove
	}
	return moonbitInsert
}

// moonbitSymbol reads a word, and reports whether it was there and ends here.
func moonbitSymbol(l *lexer, word string) bool {
	for _, c := range word {
		if l.next() != c {
			return false
		}
		l.advance()
	}
	return !isAlpha(l.next()) && l.next() != '_'
}

// newline decides by what follows a line break whether it is a semicolon.
func (s *moonbitScanner) newline(l *lexer) moonbitASI {
	if s.multilineString && (l.next() == '#' || l.next() == '$') {
		l.advance()
		if l.next() == '|' {
			return moonbitRemove
		}
	}
	c := l.next()
	switch c {
	case ':', ',', ')', ']', ';', '=', '?':
		return moonbitRemove
	case '+', '-', '*', '/', '|', '<', '%', '.', '!', 'a', 'i', 'e', 'c', 'd', 'w', 'n':
		l.advance()
	default:
		return moonbitInsert
	}
	switch c {
	case '/':
		if l.next() == '/' {
			return moonbitSkip
		}
		return moonbitRemoveIf(l.next() == '=')
	case '|':
		return moonbitRemoveIf(l.next() != '|')
	case '<':
		return moonbitRemoveIf(l.next() == '+' || l.next() == '?' || l.next() == '|')
	case '.':
		if l.next() != '.' {
			return moonbitRemove
		}
		l.advance()
		return moonbitRemoveIf(l.next() != '.')
	case '!':
		for moonbitIsBlank(l.next()) {
			l.advance()
		}
		// f\n!(args) and f\n!!(args) are old forms of a call, while other
		// things such as !predicate() are a new statement.
		return moonbitRemoveIf(l.next() == '(' || l.next() == '!' || l.next() == '=')
	case 'a':
		return moonbitRemoveIf(moonbitSymbol(l, "s"))
	case 'i':
		if l.next() != 's' && l.next() != 'n' {
			return moonbitInsert
		}
		l.advance()
		return moonbitRemoveIf(moonbitSymbol(l, ""))
	case 'e':
		return moonbitRemoveIf(moonbitSymbol(l, "lse"))
	case 'c':
		return moonbitRemoveIf(moonbitSymbol(l, "atch"))
	case 'd':
		return moonbitRemoveIf(moonbitSymbol(l, "erive"))
	case 'w':
		return moonbitRemoveIf(moonbitSymbol(l, "ith"))
	case 'n':
		return moonbitRemoveIf(moonbitSymbol(l, "obreak"))
	}
	return moonbitRemoveIf(l.next() == '=') // + - * %
}

// separator reads the mark that starts a line of a string.
func (s *moonbitScanner) separator(l *lexer, valid []bool) (int, bool) {
	moonbitSkipSpaces(l, valid)
	token := moonbitMultilineStringSeparator
	if !valid[token] || l.next() != '#' {
		token = moonbitMultilineInterpolationSeparator
		if !valid[token] || l.next() != '$' {
			return 0, false
		}
	}
	l.advance()
	if l.next() != '|' {
		return 0, false
	}
	l.advance()
	l.markEnd()
	s.multilineString = true
	return token, true
}

func (s *moonbitScanner) scan(l *lexer, valid []bool) (int, bool) {
	if l.eof() || valid[moonbitErrorSentinel] {
		return 0, false
	}

	if valid[moonbitFloatLiteral] {
		switch moonbitFloat(l, valid) {
		case moonbitFloatOK:
			l.markEnd()
			return moonbitFloatLiteral, true
		case moonbitFloatErr:
			return 0, false
		}
	}

	if valid[moonbitMultilineStringSeparator] || valid[moonbitMultilineInterpolationSeparator] {
		if token, ok := s.separator(l, valid); ok {
			return token, true
		}
	}

	if valid[moonbitForKeyword] {
		moonbitSkipSpaces(l, valid)
		l.markEnd()
		begun := l.next() == 'f'
		if moonbitSymbol(l, "for") {
			l.markEnd()
			s.removeSemi = true
			return moonbitForKeyword, true
		}
		if begun {
			// A part of a name is read, so none of the rest is for here, unlike in C.
			if valid[moonbitScannerReset] && s.removeSemi && !valid[moonbitAutomaticSemicolon] {
				*s = moonbitScanner{}
				return moonbitScannerReset, true
			}
			return 0, false
		}
	}

	if valid[moonbitSemicolon] {
		moonbitSkipSpaces(l, valid)
		if l.next() == ';' {
			l.advance()
			l.markEnd()
			s.removeSemi = true
			return moonbitSemicolon, true
		}
	}

	if valid[moonbitAutomaticSemicolon] {
		for moonbitIsBlank(l.next()) {
			l.skip()
		}
		if l.next() != '\n' {
			return 0, false
		}
		l.advance()
		l.markEnd()
		for isSpace(l.next()) {
			l.advance()
		}
		asi := s.newline(l)
		if asi == moonbitSkip {
			return 0, false
		}
		if s.removeSemi {
			asi = moonbitRemove
		}
		if s.removeSemi || s.multilineString {
			*s = moonbitScanner{}
			if asi == moonbitRemove {
				return moonbitScannerReset, true
			}
		}
		return moonbitAutomaticSemicolon, asi == moonbitInsert
	}

	if valid[moonbitScannerReset] && s.removeSemi {
		l.markEnd()
		*s = moonbitScanner{}
		return moonbitScannerReset, true
	}
	return 0, false
}
