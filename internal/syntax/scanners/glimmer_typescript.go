// The scanner of glimmer-typescript, a port of src/scanner.c of
// https://github.com/ember-tooling/tree-sitter-glimmer-typescript.
// Copyright (c) 2024 NullVoxPopuli, MIT License. It includes the scanner of
// https://github.com/tree-sitter/tree-sitter-typescript.
// Copyright (c) 2017 Max Brunsfeld, MIT License.

package scanners

func init() {
	known["glimmer-typescript"] = func() scanner { return glimmerTypescriptScanner{} }
}

// The externals after those of JavaScript.
const (
	glimmerTypescriptSignatureSemicolon = iota + glimmerJSXText + 1
	glimmerTypescriptErrorRecovery
	glimmerTypescriptRawText
)

type glimmerTypescriptScanner struct{ stateless }

func (glimmerTypescriptScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[glimmerTypescriptRawText] && !glimmerJSRecovers(valid) {
		return glimmerTypescriptRawText, glimmerJSTemplateText(l)
	}
	if valid[glimmerJSTemplateChars] {
		if valid[glimmerJSSemicolon] {
			return 0, false
		}
		return glimmerJSTemplateChars, glimmerJSScanTemplateChars(l)
	}
	if valid[glimmerJSXText] && glimmerTypescriptJSXText(l) {
		return glimmerJSXText, true
	}
	if valid[glimmerJSSemicolon] || valid[glimmerTypescriptSignatureSemicolon] {
		ok, comment := glimmerTypescriptSemicolon(l, valid)
		if !ok && !comment && valid[glimmerJSTernary] && l.next() == '?' {
			return glimmerJSTernary, glimmerTypescriptTernary(l)
		}
		return glimmerJSSemicolon, ok
	}
	if valid[glimmerJSTernary] {
		return glimmerJSTernary, glimmerTypescriptTernary(l)
	}
	if valid[glimmerJSHTMLComment] && !valid[glimmerJSLogicalOr] && !valid[glimmerJSEscape] && !valid[glimmerJSRegex] {
		return glimmerJSHTMLComment, glimmerJSScanHTMLComment(l)
	}
	return 0, false
}

// glimmerTypescriptSpace reads white space and comments. It fails at a / that
// does not begin a comment, and says if there was a line comment.
func glimmerTypescriptSpace(l *lexer) (ok, comment bool) {
	for {
		for isSpace(l.next()) {
			l.skip()
		}
		if l.next() != '/' {
			return true, comment
		}
		l.skip()
		switch l.next() {
		case '/':
			l.skip()
			for l.next() != 0 && l.next() != '\n' {
				l.skip()
			}
			comment = true
		case '*':
			l.skip()
			for l.next() != 0 {
				c := l.next()
				l.skip()
				if c == '*' && l.next() == '/' {
					l.skip()
					break
				}
			}
		default:
			return false, comment
		}
	}
}

// glimmerTypescriptSemicolon reports whether there can be a semicolon that is
// not written, and whether it read a line comment.
func glimmerTypescriptSemicolon(l *lexer, valid []bool) (ok, comment bool) {
	l.markEnd()
	for l.next() != '\n' {
		if l.next() == 0 {
			return true, false
		}
		if l.next() == '}' {
			// There is none in the pattern of type F = ({a}: {a: number}) => b,
			// but there can be if this is in a ternary.
			l.skip()
			for isSpace(l.next()) {
				l.skip()
			}
			return l.next() != ':' || valid[glimmerJSLogicalOr], false
		}
		if !isSpace(l.next()) {
			return false, false
		}
		l.skip()
	}
	l.skip()

	if ok, comment = glimmerTypescriptSpace(l); !ok {
		return false, comment
	}
	switch l.next() {
	case '`', ',', '.', ';', '*', '%', '>', '<', '=', '?', '^', '|', '&', '/', ':':
		return false, comment
	case '{':
		return !valid[glimmerTypescriptSignatureSemicolon], comment
	case '(', '[':
		// An operator can be here in an expression, but not in a type.
		return !valid[glimmerJSLogicalOr], comment
	}
	return glimmerJSBeforeOperator(l), comment
}

func glimmerTypescriptTernary(l *lexer) bool {
	for isSpace(l.next()) {
		l.skip()
	}
	if l.next() != '?' {
		return false
	}
	l.advance()
	if l.next() == '?' || l.next() == '.' {
		return false
	}
	l.markEnd()
	// Optional arguments have a ? before their colon.
	for isSpace(l.next()) {
		l.advance()
	}
	switch l.next() {
	case ':', ')', ',':
		return false
	case '.':
		l.advance()
		return isDigit(l.next())
	}
	return true
}

// glimmerTypescriptJSXText reads text between tags, and reports whether it has
// more than line ends and the indentation after them.
func glimmerTypescriptJSXText(l *lexer) bool {
	text, newline := false, false
	for {
		switch c := l.next(); c {
		case 0, '<', '>', '{', '}', '&':
			return text
		case '\n':
			newline = true
		default:
			newline = newline && isSpace(c)
			if !newline {
				text = true
			}
		}
		l.advance()
	}
}
