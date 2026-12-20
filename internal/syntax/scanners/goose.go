// The scanner of goose, a port of tree-sitter/src/scanner.c of https://github.com/aardappel/goose.
// Apache License 2.0 (the LICENSE file names no copyright holder).

package scanners

func init() { known["goose"] = func() scanner { return &gooseScanner{} } }

// The externals of the grammar.
const (
	gooseBlockComment = iota
	gooseReturnFrom
	gooseFromName
)

// gooseScanner finds block comments, which nest, and tells apart the two
// meanings of from right after return: a keyword if a name follows it, else a
// variable.
type gooseScanner struct{ stateless }

func (*gooseScanner) scan(l *lexer, valid []bool) (int, bool) {
	// gooseReturnFrom is valid right after return only; elsewhere from is left
	// to the grammar.
	if !valid[gooseBlockComment] && !valid[gooseReturnFrom] {
		return 0, false
	}
	for isSpace(l.next()) || l.next() == 0xFEFF {
		l.skip()
	}
	if l.next() == 'f' {
		if !valid[gooseReturnFrom] {
			return 0, false
		}
		return gooseFrom(l, valid)
	}
	return gooseBlockComment, valid[gooseBlockComment] && gooseComment(l)
}

func gooseIsIdentStart(c rune) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c == '_'
}

func gooseIsIdentChar(c rune) bool { return gooseIsIdentStart(c) || isDigit(c) }

// gooseNameFollows reports whether an identifier or :: is next. The keyword as
// is not a name: return from as i64 casts a variable.
func gooseNameFollows(l *lexer) bool {
	for isSpace(l.next()) {
		l.advance()
	}
	if l.next() == ':' {
		l.advance()
		return l.next() == ':'
	}
	if !gooseIsIdentStart(l.next()) {
		return false
	}
	n, as := 0, true
	for ; gooseIsIdentChar(l.next()); n++ {
		as = as && n < 2 && l.next() == rune("as"[n])
		l.advance()
	}
	return !(as && n == 2)
}

func gooseFrom(l *lexer, valid []bool) (int, bool) {
	for _, c := range "from" {
		if l.next() != c {
			return 0, false
		}
		l.advance()
	}
	if gooseIsIdentChar(l.next()) {
		return 0, false
	}
	l.markEnd()
	token := gooseFromName
	if gooseNameFollows(l) {
		token = gooseReturnFrom
	}
	return token, valid[token]
}

// gooseComment reads a comment, which goes on to the end of the text if it is
// not closed.
func gooseComment(l *lexer) bool {
	if l.next() != '/' {
		return false
	}
	l.advance()
	if l.next() != '*' {
		return false
	}
	l.advance()

	for depth := 1; depth > 0 && !l.eof(); {
		switch l.next() {
		case '*':
			l.advance()
			if l.next() == '/' {
				l.advance()
				depth--
			}
		case '/':
			l.advance()
			if l.next() == '*' {
				l.advance()
				depth++
			}
		default:
			l.advance()
		}
	}
	l.markEnd()
	return true
}
