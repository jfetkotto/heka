// What the scanners of cython and snakemake have in common, which both have from that of Python:
// ports of src/scanner.c of https://github.com/b0o/tree-sitter-cython and of
// https://github.com/osthomas/tree-sitter-snakemake.
// Copyright (c) 2023 Amaan Qureshi <amaanq12@gmail.com>, MIT License.
// Copyright (c) 2016 Max Brunsfeld, Copyright (c) 2023 Oliver Thomas, MIT License.

package scanners

import "unicode"

// What both grammars have as their first tokens, in this order.
const (
	pythonNewline = iota
	pythonIndent
	pythonDedent
	pythonStringStart
	pythonStringContent
	pythonEscapeInterpolation
	pythonStringEnd
	pythonComment
	pythonCloseParen
	pythonCloseBracket
	pythonCloseBrace
	pythonExcept
)

// What there is to know about a string.
const (
	pythonSingleQuote = 1 << iota
	pythonDoubleQuote
	pythonBackQuote
	pythonRaw
	pythonFormat
	pythonTriple
	pythonBytes
)

// pythonDelimiter has the flags of a string.
type pythonDelimiter byte

// end returns the quote that ends the string, or 0.
func (d pythonDelimiter) end() rune {
	switch {
	case d&pythonSingleQuote != 0:
		return '\''
	case d&pythonDoubleQuote != 0:
		return '"'
	case d&pythonBackQuote != 0:
		return '`'
	}
	return 0
}

// pythonScanner has the indentation and the strings of Python, for the grammars of languages
// that are made of it.
type pythonScanner struct {
	indents      []uint16          // the first one is always 0
	delimiters   []pythonDelimiter // of the strings we are in
	insideFormat bool

	// prefixes are the letters that can be before a string, in small ones, with what each says
	// of it.
	prefixes map[rune]pythonDelimiter
}

// clear puts the scanner at the start of a text.
func (s *pythonScanner) clear() {
	s.indents, s.delimiters, s.insideFormat = append(s.indents[:0], 0), s.delimiters[:0], false
}

// pythonRecovers reports whether the parser takes anything, as after a mistake.
func pythonRecovers(valid []bool) bool { return valid[pythonStringContent] && valid[pythonIndent] }

// scanWith finds a token. brace is what to do with a { in a string that is no format string, or
// nil if it is like any other character there: it reads that, and returns the token.
func (s *pythonScanner) scanWith(l *lexer, valid []bool, withinBrackets bool, brace func(hasContent bool) int) (int, bool) {
	recovery := pythonRecovers(valid)
	withinBrackets = withinBrackets || valid[pythonCloseBrace] || valid[pythonCloseParen] || valid[pythonCloseBracket]

	if len(s.delimiters) > 0 && !recovery {
		d := s.delimiters[len(s.delimiters)-1]
		if c := l.next(); valid[pythonEscapeInterpolation] && brace == nil && (c == '{' || c == '}') && d&pythonFormat != 0 {
			l.markEnd()
			l.advance()
			if l.next() != c {
				return 0, false
			}
			l.advance()
			l.markEnd()
			return pythonEscapeInterpolation, true
		}
		if valid[pythonStringContent] {
			if token, ok, done := s.scanString(l, d, brace); done {
				return token, ok
			}
		}
	}

	l.markEnd()
	foundNewline := false
	indent := uint32(0)
	commentIndent := -1 // of the first comment
loop:
	for {
		switch c := l.next(); {
		case c == '\n':
			foundNewline = true
			indent = 0
			l.skip()
		case c == ' ':
			indent++
			l.skip()
		case c == '\r' || c == '\f':
			indent = 0
			l.skip()
		case c == '\t':
			indent += 8
			l.skip()
		case c == '#' && (valid[pythonIndent] || valid[pythonDedent] || valid[pythonNewline] || valid[pythonExcept]):
			// A comment after an expression does not change the indentation.
			if !foundNewline {
				return 0, false
			}
			if commentIndent == -1 {
				commentIndent = int(indent)
			}
			for l.next() != 0 && l.next() != '\n' {
				l.skip()
			}
			l.skip()
			indent = 0
		case c == '\\':
			l.skip()
			if l.next() == '\r' {
				l.skip()
			}
			if l.next() != '\n' && !l.eof() {
				return 0, false
			}
			l.skip()
		case l.eof():
			indent = 0
			foundNewline = true
			break loop
		default:
			break loop
		}
	}

	if foundNewline {
		if n := len(s.indents); n > 0 {
			current := s.indents[n-1]
			if valid[pythonIndent] && indent > uint32(current) {
				s.indents = append(s.indents, uint16(indent))
				return pythonIndent, true
			}
			atString := valid[pythonStringStart] && (l.next() == '"' || l.next() == '\'' || l.next() == '`')
			// A dedent waits until the comments that are indented as much as
			// the block are read.
			if (valid[pythonDedent] || !valid[pythonNewline] && !atString && !withinBrackets) &&
				indent < uint32(current) && !s.insideFormat && commentIndent < int(current) {
				s.indents = s.indents[:n-1]
				return pythonDedent, true
			}
		}
		if valid[pythonNewline] && !recovery {
			return pythonNewline, true
		}
	}

	if commentIndent == -1 && valid[pythonStringStart] {
		return pythonStringStart, s.scanStringStart(l)
	}
	return 0, false
}

// scanStringStart reads the letters and quotes that a string starts with.
func (s *pythonScanner) scanStringStart(l *lexer) bool {
	var d pythonDelimiter
	for {
		is, ok := s.prefixes[unicode.ToLower(l.next())]
		if !ok {
			break
		}
		d |= is
		l.advance()
	}

	quote := l.next()
	switch quote {
	case '`':
		d |= pythonBackQuote
	case '\'':
		d |= pythonSingleQuote
	case '"':
		d |= pythonDoubleQuote
	default:
		return false
	}
	l.advance()
	l.markEnd()
	if quote != '`' && l.next() == quote {
		l.advance()
		if l.next() == quote {
			l.advance()
			l.markEnd()
			d |= pythonTriple
		}
	}
	s.delimiters = append(s.delimiters, d)
	s.insideFormat = d&pythonFormat != 0
	return true
}

// scanString reads the text of a string, or its end if that is next. It is not
// done if the text of the file ends before that.
func (s *pythonScanner) scanString(l *lexer, d pythonDelimiter, brace func(hasContent bool) int) (token int, ok, done bool) {
	hasContent := false
	for l.next() != 0 {
		switch c := l.next(); {
		case (c == '{' || c == '}') && d&pythonFormat != 0:
			l.markEnd()
			return pythonStringContent, hasContent, true
		case c == '{' && brace != nil:
			return brace(hasContent), true, true
		case c == '\\' && d&pythonRaw != 0:
			l.advance()
			if l.next() == d.end() || l.next() == '\\' {
				l.advance()
			}
			if l.next() == '\r' {
				l.advance()
			}
			if l.next() == '\n' {
				l.advance()
			}
			continue
		case c == '\\':
			l.markEnd()
			if d&pythonBytes == 0 {
				return pythonStringContent, hasContent, true
			}
			// There is no \N, \u or \U in bytes.
			l.advance()
			if l.next() != 'N' && l.next() != 'u' && l.next() != 'U' {
				return pythonStringContent, hasContent, true
			}
			l.advance()
		case c == d.end() && d&pythonTriple != 0:
			l.markEnd()
			l.advance()
			if l.next() == c {
				l.advance()
				if l.next() == c {
					if hasContent {
						return pythonStringContent, true, true
					}
					l.advance()
					l.markEnd()
					s.endString()
					return pythonStringEnd, true, true
				}
			}
			l.markEnd()
			return pythonStringContent, true, true
		case c == d.end():
			if hasContent {
				l.markEnd()
				return pythonStringContent, true, true
			}
			l.advance()
			l.markEnd()
			s.endString()
			return pythonStringEnd, true, true
		case c == '\n' && hasContent && d&pythonTriple == 0:
			return 0, false, true
		}
		l.advance()
		hasContent = true
	}
	return 0, false, false
}

func (s *pythonScanner) endString() {
	s.delimiters = s.delimiters[:len(s.delimiters)-1]
	s.insideFormat = false
}
