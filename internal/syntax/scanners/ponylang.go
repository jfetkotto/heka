// The scanner of ponylang, a port of src/scanner.c of https://github.com/mfelsche/tree-sitter-ponylang.
// Copyright (c) 2021 Matthias Wahl, MIT License.

package scanners

func init() { known["ponylang"] = func() scanner { return &ponylangScanner{} } }

const (
	ponylangBlockComment = iota
	ponylangString
	ponylangCharacter
	ponylangLparen
	ponylangLparenNew
	ponylangLsquare
	ponylangLsquareNew
)

type ponylangScanner struct {
	newline bool // whether there was a line break before this place
}

func (s *ponylangScanner) save(buf []byte) int {
	buf[0] = 0
	if s.newline {
		buf[0] = 1
	}
	return 1
}

func (s *ponylangScanner) load(buf []byte) { s.newline = len(buf) > 0 && buf[0] != 0 }

func (s *ponylangScanner) scan(l *lexer, valid []bool) (int, bool) {
	for isSpace(l.next()) {
		if l.next() == '\n' {
			s.newline = true
		}
		l.skip()
	}
	newline := s.newline
	s.newline = false

	if (valid[ponylangLparen] || valid[ponylangLparenNew]) && l.next() == '(' {
		l.advance()
		if newline {
			return ponylangLparenNew, true
		}
		return ponylangLparen, true
	}
	if (valid[ponylangLsquare] || valid[ponylangLsquareNew]) && l.next() == '[' {
		l.advance()
		if newline {
			return ponylangLsquareNew, true
		}
		return ponylangLsquare, true
	}

	if valid[ponylangBlockComment] && l.next() == '/' {
		l.advance()
		if l.next() != '*' {
			return 0, false
		}
		l.advance()
		return ponylangBlockComment, ponylangComment(l)
	}
	if valid[ponylangCharacter] && l.next() == '\'' {
		l.advance()
		return ponylangCharacter, ponylangQuoted(l, '\'')
	}
	if !valid[ponylangString] {
		return 0, false
	}
	quotes := 0
	for l.next() == '"' && quotes < 3 {
		quotes++
		l.advance()
	}
	switch quotes {
	case 2: // an empty string
		return ponylangString, true
	case 1:
		return ponylangString, ponylangQuoted(l, '"')
	case 3:
		return ponylangString, ponylangDocstring(l)
	}
	return 0, false
}

// ponylangComment reads a block comment, which can have others inside, after
// its first slash and star.
func ponylangComment(l *lexer) bool {
	afterAsterisk := false
	depth := 1
	for {
		switch l.next() {
		case 0:
			return false
		case '*':
			l.advance()
			afterAsterisk = true
		case '/':
			l.advance()
			if afterAsterisk {
				depth--
				if depth == 0 {
					return true
				}
			} else if l.next() == '*' {
				depth++
				l.advance()
			}
			// In C this goes on into the default case.
			fallthrough
		default:
			l.advance()
			afterAsterisk = false
		}
	}
}

// ponylangQuoted reads up to and with the closing quote, in which a backslash
// escapes a character.
func ponylangQuoted(l *lexer, quote rune) bool {
	escaped := false
	for {
		switch l.next() {
		case 0:
			return false
		case '\\':
			l.advance()
			escaped = !escaped
		case quote:
			l.advance()
			if !escaped {
				return true
			}
			escaped = false
		default:
			l.advance()
			escaped = false
		}
	}
}

// ponylangDocstring reads up to and with three closing quotes, and any more
// that follow.
func ponylangDocstring(l *lexer) bool {
	for quotes := 0; quotes < 3; {
		if l.next() == '"' {
			quotes++
		} else {
			quotes = 0
			if l.next() == 0 {
				return false
			}
		}
		l.advance()
	}
	for l.next() == '"' {
		l.advance()
	}
	return true
}
