// The scanner of vento, a port of src/scanner.c of https://github.com/ventojs/tree-sitter-vento.
// Copyright (c) 2024 Matthew Taylor, MIT License.

package scanners

func init() { known["vento"] = func() scanner { return ventoScanner{} } }

const (
	ventoCode    = iota
	ventoRawCode // as ventoCode, but a keyword can start it
	ventoParameterDefaultValue
	ventoTagStartSimple
	ventoTagStartTrim
	ventoTagStartJavascript
	ventoTagStartJavascriptTrim
	ventoTagStartComment
	ventoTagStartCommentTrim
)

var ventoKeywords = []string{
	"if", "else", "for", "include", "set", "import", "export", "layout",
	"function", "fragment", "echo", "slot", "default",
}

type ventoScanner struct{ stateless }

// ventoKeyword reads as much of a word as can be a keyword, and reports
// whether it is one.
func ventoKeyword(l *lexer) bool {
	active := ventoKeywords
	for pos := 0; l.next() != 0; pos++ {
		var left []string
		for _, k := range active {
			if pos < len(k) && rune(k[pos]) == l.next() {
				left = append(left, k)
			}
		}
		active = left
		if len(active) == 0 {
			break
		}
		l.advance()

		if isSpace(l.next()) || l.next() == '}' || l.eof() {
			for _, k := range active {
				if len(k) == pos+1 {
					return true
				}
			}
			// The word is only the start of a keyword. There may be no other
			// before the end of the tag, so the code has to end here.
			l.markEnd()
			break
		}
	}
	return false
}

// ventoBalanced reads from an opening bracket to after the one that closes it.
func ventoBalanced(l *lexer, open, end rune) bool {
	depth := 0
	for !l.eof() {
		if !ventoBrackets(l, open) {
			return false
		}
		switch l.next() {
		case open:
			depth++
		case end:
			depth--
			if depth == 0 {
				l.advance()
				return true
			}
		}
		l.advance()
	}
	return false
}

// ventoBrackets reads what is in brackets if an opening one other than except
// is here, and returns false if nothing closes it.
func ventoBrackets(l *lexer, except rune) bool {
	c := l.next()
	if c == except {
		return true
	}
	switch c {
	case '{':
		return ventoBalanced(l, '{', '}')
	case '[':
		return ventoBalanced(l, '[', ']')
	case '(':
		return ventoBalanced(l, '(', ')')
	}
	return true
}

// ventoDefault reads the default value of a parameter, up to a comma or the
// closing parenthesis. If there is neither before the end of the tag, it is
// code where that can be.
func ventoDefault(l *lexer, codeAllowed bool) (int, bool) {
	for !l.eof() {
		if !ventoBrackets(l, 0) {
			return 0, false
		}
		switch l.next() {
		case ',', ')':
			l.markEnd()
			return ventoParameterDefaultValue, true
		case '}':
			if codeAllowed {
				l.markEnd()
				return ventoCode, true
			}
			return 0, false
		}
		l.advance()
	}
	return 0, false
}

// ventoTagStart reads the start of a tag, which is here so that the blanks
// before it are not part of it.
func ventoTagStart(l *lexer, valid []bool) (int, bool) {
	for range 2 {
		if l.next() != '{' {
			return 0, false
		}
		l.advance()
	}
	// more is whether the next character is part of the token too.
	token, more := ventoTagStartSimple, false
	switch l.next() {
	case '#':
		l.advance()
		token = ventoTagStartComment
		if l.next() == '-' {
			token, more = ventoTagStartCommentTrim, true
		}
	case '>':
		token, more = ventoTagStartJavascript, true
	case '-':
		l.advance()
		token = ventoTagStartTrim
		if l.next() == '>' {
			token, more = ventoTagStartJavascriptTrim, true
		}
	}
	if !valid[token] {
		return 0, false
	}
	if more {
		l.advance()
	}
	l.markEnd()
	return token, true
}

// ventoCodeBlock reads code up to the end of its tag or a filter.
func ventoCodeBlock(l *lexer, valid []bool) (int, bool) {
	token := ventoRawCode
	if valid[ventoCode] {
		token = ventoCode
	}
	if l.eof() || l.next() == '/' || l.next() == '-' || l.next() == '}' {
		return 0, false
	}
	if isAlnum(l.next()) && valid[ventoCode] && ventoKeyword(l) {
		// A keyword is for the grammar.
		if !valid[ventoRawCode] {
			return 0, false
		}
		l.markEnd()
		token = ventoRawCode
	}

	for depth := 1; depth > 0; {
		if l.eof() {
			return 0, false
		}
		switch c := l.next(); c {
		case '{':
			l.advance()
			depth++
		case '}':
			l.advance()
			if depth > 1 {
				l.markEnd()
			}
			depth--
		case '|':
			l.markEnd()
			l.advance()
			if l.next() == '>' {
				l.advance()
				return token, true
			}
		default:
			l.advance()
			if !isSpace(c) && c != '-' {
				l.markEnd()
			}
		}
	}
	return token, true
}

func (ventoScanner) scan(l *lexer, valid []bool) (int, bool) {
	for isSpace(l.next()) {
		l.skip()
	}

	if (valid[ventoTagStartSimple] || valid[ventoTagStartTrim] ||
		valid[ventoTagStartJavascript] || valid[ventoTagStartJavascriptTrim]) && l.next() == '{' {
		if token, ok := ventoTagStart(l, valid); ok {
			return token, true
		}
	}
	if valid[ventoParameterDefaultValue] {
		if token, ok := ventoDefault(l, valid[ventoCode]); ok {
			return token, true
		}
	}
	if valid[ventoCode] || valid[ventoRawCode] {
		return ventoCodeBlock(l, valid)
	}
	return 0, false
}
