// The scanner of slint, a port of src/scanner.c of https://github.com/slint-ui/tree-sitter-slint.
// Copyright © SixtyFPS GmbH <info@slint.dev>, MIT License.

package scanners

func init() { known["slint"] = func() scanner { return &slintScanner{} } }

const slintBlockComment = 0

// slintScanner finds block comments, which can be nested.
type slintScanner struct{ stateless }

func (*slintScanner) scan(l *lexer, valid []bool) (int, bool) {
	if !valid[slintBlockComment] {
		return 0, false
	}
	for l.next() == ' ' || l.next() == '\t' || l.next() == '\n' || l.next() == '\r' {
		l.skip()
	}
	if l.next() != '/' {
		return 0, false
	}
	l.advance()
	if l.next() != '*' {
		return 0, false
	}
	l.advance()

	depth := 1
	for !l.eof() {
		switch l.next() {
		case '/':
			l.advance()
			if l.next() == '*' {
				l.advance()
				depth++
			}
		case '*':
			l.advance()
			if l.next() == '/' {
				l.advance()
				depth--
				if depth == 0 {
					l.markEnd()
					return slintBlockComment, true
				}
			}
		default:
			l.advance()
		}
	}
	return 0, false
}
