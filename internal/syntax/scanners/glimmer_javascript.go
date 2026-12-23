// The scanner of glimmer-javascript, a port of src/scanner.c of
// https://github.com/ember-tooling/tree-sitter-glimmer-javascript.
// Copyright (c) 2024 NullVoxPopuli, MIT License. It includes the scanner of
// https://github.com/tree-sitter/tree-sitter-javascript.
// Copyright (c) 2014 Max Brunsfeld, MIT License.

package scanners

import "unicode"

func init() {
	known["glimmer-javascript"] = func() scanner { return glimmerJavascriptScanner{} }
}

// The externals that JavaScript and TypeScript have in common. Those with the
// name of a token that is never found only say where the parser is.
const (
	glimmerJSSemicolon = iota
	glimmerJSTemplateChars
	glimmerJSTernary
	glimmerJSHTMLComment
	glimmerJSLogicalOr
	glimmerJSEscape
	glimmerJSRegex
	glimmerJSXText
)

const glimmerJavascriptRawText = glimmerJSXText + 1

type glimmerJavascriptScanner struct{ stateless }

func (glimmerJavascriptScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[glimmerJavascriptRawText] && !glimmerJSRecovers(valid) {
		return glimmerJavascriptRawText, glimmerJSTemplateText(l)
	}

	// In JavaScript there is no semicolon before a <, which could be an
	// operator. Here one goes before <template>, which can be in a class.
	if valid[glimmerJSSemicolon] {
		ok, comment := glimmerJavascriptSemicolon(l, !valid[glimmerJSLogicalOr])
		if !ok && !comment {
			if l.next() == '<' {
				l.skip()
				for _, c := range []byte("template>") {
					if byte(l.next()) != c {
						return 0, false
					}
					l.skip()
				}
				return glimmerJSSemicolon, true
			}
			if valid[glimmerJSTernary] && l.next() == '?' {
				return glimmerJSTernary, glimmerJavascriptTernary(l)
			}
		}
		return glimmerJSSemicolon, ok
	}

	if valid[glimmerJSTemplateChars] {
		return glimmerJSTemplateChars, glimmerJSScanTemplateChars(l)
	}
	if valid[glimmerJSTernary] {
		return glimmerJSTernary, glimmerJavascriptTernary(l)
	}
	if valid[glimmerJSHTMLComment] && !valid[glimmerJSLogicalOr] && !valid[glimmerJSEscape] && !valid[glimmerJSRegex] {
		return glimmerJSHTMLComment, glimmerJSScanHTMLComment(l)
	}
	return 0, false
}

// glimmerJSRecovers reports whether the parser looks for a way out of a mistake, where all tokens
// are valid. That is no place for the text of a template, which goes on to the next end tag.
func glimmerJSRecovers(valid []bool) bool {
	return valid[glimmerJSTemplateChars] && valid[glimmerJSSemicolon]
}

// glimmerJSTemplateText reads the content of a template, up to its end tag.
func glimmerJSTemplateText(l *lexer) bool {
	l.markEnd()
	const end = "</TEMPLATE"
	found := false
	for i := 0; l.next() != 0; {
		// Cut to a byte, as in C.
		if byte(unicode.ToUpper(l.next())) == end[i] {
			i++
			if i == len(end) {
				break
			}
			l.advance()
		} else {
			found = true
			if i == 0 {
				l.advance()
			}
			i = 0 // and it can begin here, unlike in C
			l.markEnd()
		}
	}
	return found
}

// glimmerJSScanTemplateChars reads the text of a template string, up to its
// end, an escape or an expression.
func glimmerJSScanTemplateChars(l *lexer) bool {
	for found := false; ; found = true {
		l.markEnd()
		switch l.next() {
		case '`', '\\':
			return found
		case 0:
			return false
		case '$':
			l.advance()
			if l.next() == '{' {
				return found
			}
		default:
			l.advance()
		}
	}
}

func glimmerJSScanHTMLComment(l *lexer) bool {
	for isSpace(l.next()) {
		l.skip()
	}
	var start string
	switch l.next() {
	case '<':
		start = "<!--"
	case '-':
		start = "-->"
	default:
		return false
	}
	for _, c := range start {
		if l.next() != c {
			return false
		}
		l.advance()
	}
	for l.next() != 0 && !glimmerJSLineEnd(l.next()) {
		l.advance()
	}
	l.markEnd()
	return true
}

func glimmerJSLineEnd(c rune) bool { return c == '\n' || c == 0x2028 || c == 0x2029 }

// glimmerJSSpace reads what can be between tokens. It reports that there can
// be no semicolon if it finds a / that does not begin a comment, and else that
// there can be one, or that it does not know, as there was a comment without a
// line end. If all is not set, it stops after a block comment.
func glimmerJSSpace(l *lexer, comment *bool, all bool) (legal, unknown bool) {
	newline := false
	for {
		for isSpace(l.next()) {
			l.skip()
		}
		if l.next() != '/' {
			return true, false
		}
		l.skip()
		switch l.next() {
		case '/':
			l.skip()
			for l.next() != 0 && !glimmerJSLineEnd(l.next()) {
				l.skip()
			}
			*comment = true
		case '*':
			l.skip()
			for l.next() != 0 {
				c := l.next()
				l.skip()
				if glimmerJSLineEnd(c) {
					newline = true
				}
				if c == '*' && l.next() == '/' {
					l.skip()
					*comment = true
					if l.next() != '/' && !all {
						return newline, !newline
					}
					break
				}
			}
		default:
			return false, false
		}
	}
}

// glimmerJavascriptSemicolon reports whether there can be a semicolon that is
// not written, and whether it read a comment. C also finds one where an
// included range begins, but the texts that are parsed here are whole, and
// there cannot be one at the start of those.
func glimmerJavascriptSemicolon(l *lexer, inComment bool) (ok, comment bool) {
	l.markEnd()
	for {
		if l.next() == 0 {
			return true, comment
		}
		if l.next() == '/' {
			legal, unknown := glimmerJSSpace(l, &comment, false)
			if !legal && !unknown {
				return false, comment
			}
			if legal && inComment && l.next() != ',' && l.next() != '=' {
				return true, comment
			}
		}
		if l.next() == '}' {
			return true, comment
		}
		if glimmerJSLineEnd(l.next()) {
			break
		}
		if !isSpace(l.next()) {
			return false, comment
		}
		l.skip()
	}
	l.skip()

	if legal, _ := glimmerJSSpace(l, &comment, true); !legal {
		return false, comment
	}
	switch l.next() {
	case ',', ':', ';', '*', '%', '>', '<', '=', '[', '(', '?', '^', '|', '&', '/':
		return false, comment
	case '.':
		// There is one before .5, but not before .a.
		l.skip()
		return isDigit(l.next()), comment
	}
	return glimmerJSBeforeOperator(l), comment
}

// glimmerJSBeforeOperator reports whether a semicolon can go before what is
// next, which it cannot if that is the operator +, -, !=, in or instanceof.
func glimmerJSBeforeOperator(l *lexer) bool {
	switch c := l.next(); c {
	case '+', '-':
		l.skip()
		return l.next() == c
	case '!':
		l.skip()
		return l.next() != '='
	case 'i':
		l.skip()
		if l.next() != 'n' {
			return true
		}
		l.skip()
		if !isAlpha(l.next()) {
			return false
		}
		for _, c := range "stanceof" {
			if l.next() != c {
				return true
			}
			l.skip()
		}
		return isAlpha(l.next())
	}
	return true
}

func glimmerJavascriptTernary(l *lexer) bool {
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
	if l.next() == '.' {
		l.advance()
		return isDigit(l.next())
	}
	return true
}
