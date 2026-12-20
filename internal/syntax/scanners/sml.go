// The scanner of sml, a port of src/scanner.c of https://github.com/Giorbo/tree-sitter-sml.
// Copyright (c) 2022 Matthew Fluet, MIT License.

package scanners

func init() { known["sml"] = func() scanner { return &smlScanner{} } }

const (
	smlBlockComment = iota
	smlLineComment
)

type smlScanner struct{ stateless }

func (*smlScanner) scan(l *lexer, valid []bool) (int, bool) {
	block, line := valid[smlBlockComment], valid[smlLineComment]
	if !block && !line {
		return 0, false
	}
	for !l.eof() && isSpace(l.next()) {
		l.skip()
	}
	if l.next() != '(' {
		return 0, false
	}
	l.advance()
	if l.next() != '*' {
		return 0, false
	}
	l.advance()
	if l.eof() {
		return 0, false
	}
	if line && l.next() == ')' {
		l.advance()
		return smlLineComment, smlFinishLine(l)
	}
	return smlBlockComment, block && smlFinishBlock(l, line)
}

// smlFinishLine reads the rest of a line comment with the newline.
func smlFinishLine(l *lexer) bool {
	for !l.eof() {
		switch l.next() {
		case '\n':
			l.advance()
			return true
		case '\r':
			l.advance()
			if l.next() == '\n' {
				l.advance()
			}
			return true
		default:
			l.advance()
		}
	}
	return false
}

// smlFinishBlock reads the rest of a block comment with those inside it. If
// line is set, there can also be line comments in it.
func smlFinishBlock(l *lexer, line bool) bool {
	depth := 1
	for !l.eof() {
		switch l.next() {
		case '(':
			l.advance()
			if l.next() != '*' {
				continue
			}
			l.advance()
			if line && l.next() == ')' {
				l.advance()
				if !smlFinishLine(l) {
					return false
				}
			} else {
				depth++
			}
		case '*':
			l.advance()
			if l.next() != ')' {
				continue
			}
			l.advance()
			depth--
			if depth == 0 {
				return true
			}
		default:
			l.advance()
		}
	}
	return false
}
