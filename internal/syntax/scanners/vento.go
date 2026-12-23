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

// ventoMaxNesting is how many brackets can be open when looking ahead. In C each is a call, which
// Go would run out of stack for. What is open after so many is looked through again at each of them.
const ventoMaxNesting = 256

// ventoBrackets reads what is in brackets if an opening one is here, and
// returns false if nothing closes it.
func ventoBrackets(l *lexer) bool {
	type pair struct {
		open, end rune
		depth     int // of those of its own kind
	}
	pairOf := func(c rune) (pair, bool) {
		switch c {
		case '{':
			return pair{c, '}', 0}, true
		case '[':
			return pair{c, ']', 0}, true
		case '(':
			return pair{c, ')', 0}, true
		}
		return pair{}, false
	}
	first, ok := pairOf(l.next())
	if !ok {
		return true
	}
	stack := []pair{first}
	// after is set right after an inner pair: what comes there is only looked at
	// for the end of the outer one.
	for after, open := false, 0; !l.eof(); {
		p, c := &stack[len(stack)-1], l.next()
		if inner, ok := pairOf(c); ok && c != p.open && !after {
			stack = append(stack, inner)
			continue
		}
		after = false
		switch c {
		case p.open:
			p.depth++
			if open++; open > ventoMaxNesting {
				return false
			}
		case p.end:
			p.depth--
			open--
			if p.depth == 0 {
				l.advance()
				if stack = stack[:len(stack)-1]; len(stack) == 0 {
					return true
				}
				after = true
				continue
			}
		}
		l.advance()
	}
	return false
}

// ventoDefault reads the default value of a parameter, up to a comma or the
// closing parenthesis. If there is neither before the end of the tag, it is
// code where that can be.
func ventoDefault(l *lexer, codeAllowed bool) (int, bool) {
	for !l.eof() {
		if !ventoBrackets(l) {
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
