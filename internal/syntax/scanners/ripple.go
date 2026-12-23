// The scanner of ripple, a port of packages/tree-sitter/src/scanner.c of https://github.com/Ripple-TS/ripple.
// Copyright (c) 2025 Dominic Gannaway, MIT License.

package scanners

func init() { known["ripple"] = func() scanner { return &rippleScanner{} } }

const (
	rippleAutomaticSemicolon = iota
	rippleTemplateChars
	rippleTernaryQmark
	rippleJSXText
)

// rippleScanner finds the semicolons that are left out, the text of templates
// and of JSX, and the question mark of a conditional expression.
type rippleScanner struct{ stateless }

func (*rippleScanner) scan(l *lexer, valid []bool) (int, bool) {
	switch {
	case valid[rippleTemplateChars] && valid[rippleAutomaticSemicolon]:
		return 0, false // the parser looks for a way out of a mistake
	case valid[rippleTemplateChars]:
		return rippleTemplateChars, rippleScanTemplateChars(l)
	case valid[rippleAutomaticSemicolon]:
		return rippleAutomaticSemicolon, rippleScanAutomaticSemicolon(l)
	case valid[rippleTernaryQmark]:
		return rippleTernaryQmark, rippleScanTernaryQmark(l)
	case valid[rippleJSXText]:
		return rippleJSXText, rippleScanJSXText(l)
	}
	return 0, false
}

// rippleSkipSpace skips white space and comments, and reports false if there
// is a slash that starts no comment or a comment without an end.
func rippleSkipSpace(l *lexer) bool {
	for {
		for isSpace(l.next()) {
			l.skip()
		}
		if l.next() != '/' {
			return true
		}
		l.skip()
		switch l.next() {
		case '/':
			l.skip()
			for l.next() != 0 && l.next() != '\n' {
				l.skip()
			}
		case '*':
			l.skip()
			for closed := false; !closed; {
				switch l.next() {
				case 0:
					return false
				case '*':
					l.skip()
					if l.next() == '/' {
						l.skip()
						closed = true
					}
				default:
					l.skip()
				}
			}
		default:
			return false
		}
	}
}

// rippleScanAutomaticSemicolon leaves out the check in C for the start of an
// included range, as texts are always parsed whole.
func rippleScanAutomaticSemicolon(l *lexer) bool {
	l.markEnd()
	for l.next() != '\n' {
		if l.next() == 0 || l.next() == '}' {
			return true
		}
		if !isSpace(l.next()) {
			return false
		}
		l.skip()
	}
	l.skip()
	if !rippleSkipSpace(l) {
		return false
	}
	switch l.next() {
	case ',', '.', ':', ';', '*', '%', '^', '+', '-', '/', '<', '=', '>', '|', '&', '?', '[', '(':
		return false
	}
	return true
}

func rippleScanTemplateChars(l *lexer) bool {
	for hasContent := false; ; hasContent = true {
		l.markEnd()
		switch l.next() {
		case '`', '\\':
			return hasContent
		case '$':
			l.advance()
			if l.next() == '{' {
				return hasContent
			}
		case 0:
			return false
		default:
			l.advance()
		}
	}
}

func rippleScanTernaryQmark(l *lexer) bool {
	for isSpace(l.next()) {
		l.skip()
	}
	if l.next() != '?' {
		return false
	}
	l.advance()
	if l.next() == '?' {
		return false
	}
	l.markEnd()
	return l.next() != '.'
}

func rippleScanJSXText(l *lexer) bool {
	for hasContent := false; ; hasContent = true {
		l.markEnd()
		switch l.next() {
		case '<', '{', 0:
			return hasContent
		default:
			l.advance()
		}
	}
}
