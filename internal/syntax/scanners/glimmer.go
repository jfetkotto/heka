// The scanner of glimmer, a port of src/scanner.c of
// https://github.com/ember-tooling/tree-sitter-glimmer.
// By NullVoxPopuli, MIT License (its LICENSE.md has no copyright line).

package scanners

import "unicode"

func init() { known["glimmer"] = func() scanner { return glimmerScanner{} } }

const (
	glimmerComment = iota
	glimmerRawText
)

type glimmerScanner struct{ stateless }

func (glimmerScanner) scan(l *lexer, valid []bool) (int, bool) {
	// Space is a part of raw text, but not of comments. Both are only valid while the parser looks
	// for a way out of a mistake, and raw text would then take all up to the next end tag.
	if valid[glimmerRawText] && !valid[glimmerComment] {
		glimmerScanRawText(l)
		return glimmerRawText, true
	}
	for isSpace(l.next()) {
		l.skip()
	}
	if valid[glimmerComment] {
		switch l.next() {
		case '<':
			l.markEnd()
			l.advance()
			return glimmerComment, glimmerHTMLComment(l)
		case '{':
			l.markEnd()
			l.advance()
			return glimmerComment, glimmerHandlebarsComment(l)
		}
	}
	return 0, false
}

// glimmerScanRawText reads up to the first end tag of a style or script.
func glimmerScanRawText(l *lexer) {
	l.markEnd()
	const style, script = "</STYLE", "</SCRIPT"
	inStyle, inScript := 0, 0
	// match returns how much of end is read once c is.
	match := func(end string, n int, c rune) int {
		if c == rune(end[n]) {
			return n + 1
		}
		if c == rune(end[0]) {
			return 1
		}
		return 0
	}
	for l.next() != 0 {
		c := unicode.ToUpper(l.next())
		inStyle = match(style, inStyle, c)
		inScript = match(script, inScript, c)
		if inStyle == len(style) || inScript == len(script) {
			break
		}
		l.advance()
		if inStyle == 0 && inScript == 0 {
			l.markEnd()
		}
	}
}

func glimmerHTMLComment(l *lexer) bool {
	for _, c := range "!--" {
		if l.next() != c {
			return false
		}
		l.advance()
	}
	dashes := 0
	for l.next() != 0 {
		switch {
		case l.next() == '-':
			dashes++
		case l.next() == '>' && dashes >= 2:
			l.advance()
			l.markEnd()
			return true
		default:
			dashes = 0
		}
		l.advance()
	}
	return false
}

func glimmerHandlebarsComment(l *lexer) bool {
	for _, c := range "{!" {
		if l.next() != c {
			return false
		}
		l.advance()
	}
	if l.next() == '-' {
		l.advance()
		return glimmerLongComment(l)
	}
	l.advance()
	return glimmerShortComment(l)
}

// glimmerLongComment reads a comment up to --}}.
func glimmerLongComment(l *lexer) bool {
	if l.next() != '-' {
		return false
	}
	dashes, brackets := 0, 0
	for l.next() != 0 {
		switch l.next() {
		case '-':
			dashes++
		case '}':
			brackets++
			if dashes >= 2 && brackets == 2 {
				l.advance()
				l.markEnd()
				return true
			}
		default:
			dashes, brackets = 0, 0
		}
		l.advance()
	}
	return false
}

// glimmerShortComment reads a comment up to }}.
func glimmerShortComment(l *lexer) bool {
	brackets := 0
	for l.next() != 0 {
		if l.next() == '}' {
			brackets++
			if brackets == 2 {
				l.advance()
				l.markEnd()
				return true
			}
		} else {
			brackets = 0
		}
		l.advance()
	}
	return false
}
