// The scanner of sourcepawn, a port of src/scanner.c of https://github.com/nilshelmig/tree-sitter-sourcepawn.
// Copyright (c) 2021 Nils Helmig, MIT License.

package scanners

func init() { known["sourcepawn"] = func() scanner { return sourcepawnScanner{} } }

const (
	sourcepawnAutomaticSemicolon = iota
	sourcepawnTernaryColon
	sourcepawnPreprocArg
)

type sourcepawnScanner struct{ stateless }

func (sourcepawnScanner) scan(l *lexer, valid []bool) (int, bool) {
	switch {
	case valid[sourcepawnAutomaticSemicolon] && l.next() != ':' && l.next() != '?':
		return sourcepawnAutomaticSemicolon, sourcepawnSemicolon(l)
	case valid[sourcepawnPreprocArg]:
		return sourcepawnPreprocArg, sourcepawnArg(l)
	case valid[sourcepawnTernaryColon]:
		return sourcepawnTernaryColon, sourcepawnColon(l)
	}
	return 0, false
}

// sourcepawnIsWord reports whether c can be in a symbol, or start one.
func sourcepawnIsWord(c rune, first bool) bool {
	if first {
		return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c == '_'
	}
	return isAlnum(c) || c == '_'
}

// sourcepawnSpace skips blanks and comments, and returns false at a slash that
// does not start a comment.
func sourcepawnSpace(l *lexer) bool {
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
			for l.next() != 0 {
				if l.next() != '*' {
					l.skip()
					continue
				}
				l.skip()
				if l.next() == '/' {
					l.skip()
					break
				}
			}
		default:
			return false
		}
	}
}

// sourcepawnArg reads the value of a define, which goes on after a line break
// that is escaped or in a comment.
func sourcepawnArg(l *lexer) bool {
	if l.next() == '(' {
		return false // a macro
	}
	escaped := false
	endsWithComment := false
	for {
		if l.next() == '/' {
			// The value ends before a comment.
			l.markEnd()
			l.advance()
			if l.next() == '/' {
				return true
			}
			if l.next() == '*' {
				l.advance()
				for end := false; !end; {
					if l.next() == 0 || l.next() == '\n' && !escaped {
						return true
					}
					if l.next() != '\r' {
						escaped = l.next() == '\\'
					}
					if l.next() != '*' {
						l.advance()
						continue
					}
					l.advance()
					end = l.next() == '/' || l.next() == 0
				}
				endsWithComment = true
				l.advance()
			}
		}

		if !isSpace(l.next()) && l.next() != 0 && endsWithComment {
			// There is more after the comment.
			endsWithComment = false
		}

		if l.next() == '\n' && !escaped || l.next() == 0 {
			if !endsWithComment {
				l.markEnd()
			}
			l.advance()
			return true
		}

		if l.next() != '\r' {
			escaped = l.next() == '\\'
		}
		l.advance()
	}
}

// sourcepawnSemicolon reports whether a statement ends here without a
// semicolon. C also ends one at the start of an included range, which is not
// asked here as a text is always parsed whole.
func sourcepawnSemicolon(l *lexer) bool {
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

	if !sourcepawnSpace(l) {
		return false
	}

	switch l.next() {
	case ',', '.', ':', ';', '*', '%', '>', '<', '=', '[', '(', '?', '^', '|', '&', '/':
		return false
	// There is one before -- and ++, but not before a binary + or -.
	case '+':
		l.skip()
		return l.next() == '+'
	case '-':
		l.skip()
		return l.next() == '-'
	// There is none before !=, but there is before a unary !.
	case '!':
		l.skip()
		return l.next() != '='
	}

	// A type can be in a line of its own, with the names of the variables
	// after it. There is no semicolon after such a type.
	for first := true; sourcepawnIsWord(l.next(), first); first = false {
		l.skip()
	}
	sourcepawnSpace(l)
	switch l.next() {
	case ',', ';', '[':
		return false
	}
	return true
}

func sourcepawnColon(l *lexer) bool {
	for isSpace(l.next()) {
		l.skip()
	}
	if l.next() == ':' {
		l.advance()
		l.markEnd()
		return l.next() != ':'
	}
	return false
}
