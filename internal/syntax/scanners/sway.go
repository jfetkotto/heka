// The scanner of sway, a port of src/scanner.c of https://github.com/FuelLabs/tree-sitter-sway.
// Apache License 2.0 (the LICENSE file names no copyright holder).

package scanners

func init() { known["sway"] = func() scanner { return &swayScanner{} } }

// The externals of the grammar.
const (
	swayStringContent = iota
	swayRawStringLiteral
	swayFloatLiteral
	swayBlockComment
)

// swayScanner finds the text of strings, raw strings, floats, and comments,
// which nest.
type swayScanner struct{ stateless }

func (*swayScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[swayStringContent] && !valid[swayFloatLiteral] {
		hasContent := false
		for l.next() != '"' && l.next() != '\\' {
			if l.next() == 0 {
				return 0, false
			}
			hasContent = true
			l.advance()
		}
		return swayStringContent, hasContent
	}

	for isSpace(l.next()) {
		l.skip()
	}
	if valid[swayRawStringLiteral] && (l.next() == 'r' || l.next() == 'b') {
		return swayRawStringLiteral, swayRawString(l)
	}
	if valid[swayFloatLiteral] && isDigit(l.next()) {
		return swayFloatLiteral, swayFloat(l)
	}
	return swayBlockComment, l.next() == '/' && swayComment(l)
}

func swayIsNumChar(c rune) bool { return c == '_' || isDigit(c) }

// swayRawString reads a raw string from its r or b.
func swayRawString(l *lexer) bool {
	if l.next() == 'b' {
		l.advance()
	}
	if l.next() != 'r' {
		return false
	}
	l.advance()

	opening := 0
	for l.next() == '#' {
		l.advance()
		opening++
	}
	if l.next() != '"' {
		return false
	}
	l.advance()

	for {
		switch l.next() {
		case 0:
			return false
		case '"':
			l.advance()
			hashes := 0
			for l.next() == '#' && hashes < opening {
				l.advance()
				hashes++
			}
			if hashes == opening {
				return true
			}
		default:
			l.advance()
		}
	}
}

// swayFloat reads a number from its first digit, and reports whether it is a
// float.
func swayFloat(l *lexer) bool {
	l.advance()
	for swayIsNumChar(l.next()) {
		l.advance()
	}

	hasFraction, hasExponent := false, false
	if l.next() == '.' {
		hasFraction = true
		l.advance()
		if isAlpha(l.next()) {
			// The dot is followed by a letter: 1.max(2) is an integer.
			return false
		}
		if l.next() == '.' {
			return false
		}
		for swayIsNumChar(l.next()) {
			l.advance()
		}
	}
	l.markEnd()

	if l.next() == 'e' || l.next() == 'E' {
		hasExponent = true
		l.advance()
		if l.next() == '+' || l.next() == '-' {
			l.advance()
		}
		if !swayIsNumChar(l.next()) {
			return true
		}
		l.advance()
		for swayIsNumChar(l.next()) {
			l.advance()
		}
		l.markEnd()
	}

	if !hasExponent && !hasFraction {
		return false
	}
	if l.next() != 'u' && l.next() != 'i' && l.next() != 'f' {
		return true
	}
	l.advance()
	if !isDigit(l.next()) {
		return true
	}
	for isDigit(l.next()) {
		l.advance()
	}
	l.markEnd()
	return true
}

// swayComment reads a comment from its first slash.
func swayComment(l *lexer) bool {
	l.advance()
	if l.next() != '*' {
		return false
	}
	l.advance()

	afterStar := false
	for depth := 1; ; {
		switch l.next() {
		case 0:
			return false
		case '*':
			l.advance()
			afterStar = true
		case '/':
			l.advance()
			if afterStar {
				afterStar = false
				depth--
				if depth == 0 {
					return true
				}
			} else if l.next() == '*' {
				depth++
				l.advance()
			}
		default:
			l.advance()
			afterStar = false
		}
	}
}
