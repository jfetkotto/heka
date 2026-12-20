// The scanner of t32, a port of src/scanner.c of https://codeberg.org/xasc/tree-sitter-t32.
// Copyright 2022 Christoph Sax and 2026 Philipp Foth, MIT License.

package scanners

import "encoding/binary"

func init() { known["t32"] = func() scanner { return &t32Scanner{} } }

// The externals of the grammar.
const (
	t32LabelIdentifier = iota
	t32AndOperatorPreHook
	t32DecimalNumber
	t32DecimalNumberPreHook
	t32HllNumberLiteral
	t32HllNumberLiteralPreHook
	t32Path
	t32LogicalAnd
	t32BitwiseAnd
	t32AmpersandChar
)

// t32Scanner holds the lengths of the tokens that the hooks, which have no
// width, found to be next.
type t32Scanner struct{ andOperator, decimalNumber, hllNumber uint32 }

func (s *t32Scanner) save(buf []byte) int {
	binary.LittleEndian.PutUint32(buf, s.andOperator)
	binary.LittleEndian.PutUint32(buf[4:], s.decimalNumber)
	binary.LittleEndian.PutUint32(buf[8:], s.hllNumber)
	return 12
}

func (s *t32Scanner) load(buf []byte) {
	*s = t32Scanner{}
	if len(buf) >= 12 {
		s.andOperator = binary.LittleEndian.Uint32(buf)
		s.decimalNumber = binary.LittleEndian.Uint32(buf[4:])
		s.hllNumber = binary.LittleEndian.Uint32(buf[8:])
	}
}

func (s *t32Scanner) scan(l *lexer, valid []bool) (int, bool) {
	if t32IsSpace(l.next()) {
		return 0, false
	}

	switch {
	// Labels must start in the first column.
	case valid[t32LabelIdentifier] && l.column() == 0:
		devicePrefix := l.next() == 'B' || l.next() == 'E'
		n := t32LabelLength(l)
		if n > 0 && l.next() == ':' {
			l.markEnd()
			l.advance()
			// B:: and E:: are device prompts at the start of commands.
			if n == 1 && devicePrefix && l.next() == ':' {
				return 0, false
			}
			return t32LabelIdentifier, true
		}

	case valid[t32AndOperatorPreHook] && l.next() == '&':
		s.andOperator = t32AndOperatorLength(l)
		return t32AndOperatorPreHook, s.andOperator > 0

	case (valid[t32LogicalAnd] || valid[t32BitwiseAnd]) && s.andOperator > 0:
		n := s.andOperator
		t32Advance(l, n)
		if n == 1 {
			s.andOperator = 0
			return t32BitwiseAnd, true
		}
		if n == 2 {
			s.andOperator = 0
			return t32LogicalAnd, true
		}

	case valid[t32AmpersandChar] && l.next() == '&':
		l.advance()
		l.markEnd()
		// The names of macros do not start with a digit.
		if l.eof() || t32IsAlpha(l.next()) ||
			(l.next() == '(' || l.next() == '{') && t32IsBracedMacro(l) {
			return 0, false
		}
		return t32AmpersandChar, true

	case valid[t32DecimalNumberPreHook] && isDigit(l.next()):
		s.decimalNumber = t32DecimalLength(l)
		return t32DecimalNumberPreHook, s.decimalNumber > 0

	case valid[t32DecimalNumber] && s.decimalNumber > 0:
		t32Advance(l, s.decimalNumber)
		s.decimalNumber = 0
		return t32DecimalNumber, true

	case valid[t32HllNumberLiteralPreHook] && (isDigit(l.next()) || t32IsSign(l.next())):
		s.hllNumber = t32HllNumberLength(l)
		return t32HllNumberLiteralPreHook, s.hllNumber > 0

	case valid[t32HllNumberLiteral] && s.hllNumber > 0:
		t32Advance(l, s.hllNumber)
		s.hllNumber = 0
		return t32HllNumberLiteral, true

	case valid[t32Path]:
		return t32Path, t32ScanPath(l)
	}
	return 0, false
}

func t32Advance(l *lexer, n uint32) {
	for range n {
		l.advance()
	}
}

func t32IsAlpha(c rune) bool { return 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' }
func t32IsAlnum(c rune) bool { return t32IsAlpha(c) || isDigit(c) }
func t32IsSpace(c rune) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }
func t32IsSign(c rune) bool  { return c == '+' || c == '-' }

// t32IsBracedMacro reads a name in brackets from the opening one.
func t32IsBracedMacro(l *lexer) bool {
	l.advance()
	if l.eof() || !t32IsAlpha(l.next()) {
		return false
	}
	for t32IsAlnum(l.next()) {
		l.advance()
		if l.eof() {
			return false
		}
	}
	return l.next() == ')' || l.next() == '}'
}

func t32LabelLength(l *lexer) (n uint32) {
	for t32IsAlnum(l.next()) || l.next() == '_' || l.next() == '.' {
		l.advance()
		n++
		if l.eof() {
			break
		}
	}
	return n
}

func t32ScanIdentifier(l *lexer) {
	l.advance()
	for t32IsAlnum(l.next()) || l.next() == '_' {
		l.advance()
		if l.eof() {
			break
		}
	}
}

// t32AndOperatorLength returns how many of the ampersands that are next are an
// operator, rather than the start of a macro, as in:
//
//	&b = FALSE()&&&a
//	&d = 0xf&&c
//	&e = 0xf&14.
//	&f = FALSE()&&sYmbol.Exit(main)
//	&g = FALSE()&&(&macro!=0)
func t32AndOperatorLength(l *lexer) uint32 {
	l.markEnd()

	var n uint32
	var delim rune
loop:
	for {
		switch l.next() {
		case '&':
			if delim != 0 {
				// In &(&macro) the first ampersand is an operator.
				break loop
			}
			n++
		case '(':
			delim = ')'
		case '{':
			delim = '}'
		default:
			break loop
		}
		l.advance()
		if l.eof() {
			break
		}
	}

	// A number is on the right hand side.
	if n == 0 || !t32IsAlpha(l.next()) {
		return n
	}

	// A function call or an expression in brackets is.
	t32ScanIdentifier(l)
	if l.next() == '.' || delim != 0 && delim != l.next() {
		return n
	}
	return n - 1
}

// t32DecimalLength returns the length of a decimal number, or 0 if what is next
// is something else that starts with a digit, such as 1.ms, 1.0% or 4Lane. The
// dots of a range, as in 1..2 and 1...4, are not part of the number.
func t32DecimalLength(l *lexer) uint32 {
	l.markEnd()

	var n, dots uint32
	for isDigit(l.next()) || l.next() == '.' {
		if isDigit(l.next()) {
			if dots == 1 {
				// A floating point number.
				return 0
			}
			if dots > 1 {
				// The number after a range operator.
				break
			}
			n++
		} else {
			dots++
		}
		l.advance()
		if l.eof() {
			break
		}
	}

	// Bit masks, hexadecimal numbers, times, frequencies, strings and symbols.
	if l.next() == '\'' || l.next() == '`' || t32IsAlpha(l.next()) || l.next() == '_' {
		return 0
	}

	// Percentages are followed by a space or a comma.
	if l.next() == '%' {
		l.advance()
		if t32IsSpace(l.next()) || l.next() == ',' {
			return 0
		}
	}

	if dots == 1 || dots == 3 {
		n++
	}
	return n
}

// t32HllNumberLength returns the length of a number of C or C++, or 0 if there
// is none.
func t32HllNumberLength(l *lexer) uint32 {
	l.markEnd()

	hasSign := t32IsSign(l.next())
	if hasSign {
		l.advance()
		if l.eof() {
			return 0
		}
	}

	// Both 1. and .1 are numbers.
	startsWithFraction := l.next() == '.'
	if startsWithFraction {
		l.advance()
		if l.eof() {
			return 0
		}
	}
	if !isDigit(l.next()) {
		return 0
	}

	var n, digits uint32
	if hasSign {
		n++
	}
	if startsWithFraction {
		n++
	}

	// The prefix of hexadecimal and binary numbers.
	hex, bin := false, false
	if l.next() == '0' {
		n++
		l.advance()
		if l.eof() {
			return n
		}
		hex = l.next() == 'x' || l.next() == 'X'
		bin = l.next() == 'b' || l.next() == 'B'
		if hex || bin {
			n++
			l.advance()
			if l.eof() {
				return n
			}
		} else {
			digits++
		}
	}

	if bin {
		for l.next() == '0' || l.next() == '1' {
			digits++
			n++
			l.advance()
			if l.eof() {
				break
			}
		}
		if l.next() == '.' {
			// A range operator.
			return n
		}
	} else {
		isDigit := isDigit
		if hex {
			isDigit = isHex
		}
		dots := 0
		for isDigit(l.next()) || l.next() == '.' {
			if l.next() == '.' {
				dots++
			} else {
				digits++
			}
			if dots > 1 {
				// A range operator.
				return n - 1
			}
			n++
			l.advance()
			if l.eof() {
				break
			}
		}
	}
	if digits == 0 {
		return 0
	}

	// Exponents.
	var exponent bool
	if hex {
		exponent = l.next() == 'p' || l.next() == 'P'
	} else if !bin {
		exponent = l.next() == 'e' || l.next() == 'E'
	}
	if exponent {
		l.advance()
		if l.eof() {
			return n
		}
		hasSign := t32IsSign(l.next())
		if hasSign {
			l.advance()
			if l.eof() {
				return n
			}
		}
		isDigit := isDigit
		if hex {
			isDigit = isHex
		}
		if !isDigit(l.next()) {
			return 0
		}
		n++
		if hasSign {
			n++
		}
		for isDigit(l.next()) {
			n++
			l.advance()
			if l.eof() {
				break
			}
		}
	}

	// Suffixes of types.
	switch l.next() {
	case 'f', 'F', 'l', 'L':
		n++
		l.advance()
	default:
		for suffixes := 0; l.next() == 'u' || l.next() == 'U' || l.next() == 'l' || l.next() == 'L'; {
			n++
			suffixes++
			if suffixes >= 3 {
				break
			}
			l.advance()
			if l.eof() {
				break
			}
		}
	}
	return n
}

// t32Count returns the length of a run of the character sym: n was that before
// the character c.
func t32Count(sym, c rune, n int) int {
	if c == sym {
		return n + 1
	}
	return 0
}

// t32ScanPath reads a path without quotes.
func t32ScanPath(l *lexer) bool {
	var isExpression, isComment, isLineContinuation, isOption, isSymbol, isBinop bool
	var hasDirShorthand, hasFileSuffix, hasDrive, hasWildcard, hasRoot, hasLetters bool
	// How many of each are right before this place, and in all.
	var tildes, dots, slashes, backslashes int
	var allTildes, allDots, allSlashes, allBackslashes int

	i := 0
loop:
	for ; !t32IsSpace(l.next()) && !l.eof(); i++ {
		c := l.next()
		switch {
		case c == '(', c == ')', c == '&', c == '%', c == '+', c == '"', c == '`', c == '\'',
			(i == 0 || tildes > 0) && isDigit(c):
			// Expressions with tilde operators, macros or times.
			isExpression = true
			break loop
		case c == '/':
			if slashes > 0 {
				isComment = true
				break loop
			}
			if i == 0 {
				isOption = true
				hasRoot = true
			}
		case c == '\\' && backslashes > 0:
			isSymbol = true
			break loop
		case t32IsAlpha(c):
			hasLetters = true
		}

		switch {
		case i == 1 && c == ':':
			hasDrive = true
		case i == 2 && hasDrive:
			hasDrive = c == '\\' || c == '/'
		case c == '*' || c == '?':
			if slashes > 0 || backslashes > 0 || dots > 0 {
				hasWildcard = true
			}
		case c == '/' || c == '\\':
			if tildes > 0 || dots > 0 {
				hasDirShorthand = true
			}
		case dots > 0 && t32IsAlpha(c):
			hasFileSuffix = true
		}

		tildes = t32Count('~', c, tildes)
		dots = t32Count('.', c, dots)
		slashes = t32Count('/', c, slashes)
		backslashes = t32Count('\\', c, backslashes)

		switch c {
		case '/':
			allSlashes++
		case '\\':
			allBackslashes++
		case '.':
			allDots++
		case '~':
			allTildes++
		}
		l.advance()
	}

	if backslashes > 0 && (l.next() == '\r' || l.next() == '\n') {
		isLineContinuation = true
	} else if isOption && allSlashes != 1 {
		isOption = false
	}
	if t32IsSign(l.next()) && allBackslashes > 0 && allSlashes == 0 && allTildes == 0 && allDots == 0 {
		isBinop = true
	}
	if isComment || isLineContinuation || isOption || isSymbol || isBinop {
		return false
	}

	// Paths that start with a directory or a drive may have macros in them.
	if hasDirShorthand || hasDrive && i > 2 {
		return true
	}
	if isExpression {
		return false
	}
	return hasFileSuffix || hasWildcard || hasRoot && hasLetters && allSlashes > 1
}
