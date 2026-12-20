// The scanner of ohm, a port of src/scanner.c of https://github.com/novusnota/tree-sitter-ohm.
// Copyright (c) 2024 Novus Nota, MIT License.

package scanners

func init() { known["ohm"] = func() scanner { return &ohmScanner{} } }

// The externals of the grammar.
const (
	ohmUnicodeChar = iota
	ohmMultilineComment
)

// ohmScanner finds the text of strings, and comments, which nest.
type ohmScanner struct{ stateless }

func (*ohmScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[ohmUnicodeChar] {
		hasContent := false
		for l.next() != '"' && l.next() != '\\' {
			if l.next() == 0 {
				return 0, false
			}
			hasContent = true
			l.advance()
		}
		return ohmUnicodeChar, hasContent
	}

	for isSpace(l.next()) {
		l.skip()
	}
	return ohmMultilineComment, l.next() == '/' && ohmComment(l)
}

// ohmComment reads a comment from its first slash.
func ohmComment(l *lexer) bool {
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
