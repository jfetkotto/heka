// The scanner of cython, a port of src/scanner.c of https://github.com/b0o/tree-sitter-cython.
// Copyright (c) 2023 Amaan Qureshi <amaanq12@gmail.com>, MIT License.

package scanners

func init() { known["cython"] = func() scanner { return &cythonScanner{} } }

const (
	cythonNewline = iota
	cythonIndent
	cythonDedent
	cythonStringStart
	cythonStringContent
	cythonEscapeInterpolation
	cythonStringEnd
	cythonComment
	cythonCloseParen
	cythonCloseBracket
	cythonCloseBrace
	cythonExcept
)

// What there is to know about a string.
const (
	cythonSingleQuote = 1 << iota
	cythonDoubleQuote
	cythonBackQuote
	cythonRaw
	cythonFormat
	cythonTriple
	cythonBytes
)

// cythonDelimiter has the flags of a string.
type cythonDelimiter byte

// end returns the quote that ends the string, or 0.
func (d cythonDelimiter) end() rune {
	switch {
	case d&cythonSingleQuote != 0:
		return '\''
	case d&cythonDoubleQuote != 0:
		return '"'
	case d&cythonBackQuote != 0:
		return '`'
	}
	return 0
}

type cythonScanner struct {
	indents      []uint16          // the first one is always 0
	delimiters   []cythonDelimiter // of the strings we are in
	insideFormat bool
}

func (s *cythonScanner) save(buf []byte) int {
	buf[0] = 0
	if s.insideFormat {
		buf[0] = 1
	}
	delimiters := s.delimiters[:min(len(s.delimiters), 255)]
	buf[1] = byte(len(delimiters))
	n := 2
	for _, d := range delimiters {
		buf[n] = byte(d)
		n++
	}
	for _, indent := range s.indents[min(1, len(s.indents)):] {
		if n == len(buf) {
			break
		}
		buf[n] = byte(indent) // cut short in C too
		n++
	}
	return n
}

func (s *cythonScanner) load(buf []byte) {
	*s = cythonScanner{indents: append(s.indents[:0], 0), delimiters: s.delimiters[:0]}
	if len(buf) < 2 {
		return
	}
	s.insideFormat = buf[0] != 0
	n := 2 + int(buf[1])
	for _, d := range buf[2:n] {
		s.delimiters = append(s.delimiters, cythonDelimiter(d))
	}
	for _, indent := range buf[n:] {
		s.indents = append(s.indents, uint16(indent))
	}
}

func (s *cythonScanner) scan(l *lexer, valid []bool) (int, bool) {
	recovery := valid[cythonStringContent] && valid[cythonIndent]
	withinBrackets := valid[cythonCloseBrace] || valid[cythonCloseParen] || valid[cythonCloseBracket]

	if len(s.delimiters) > 0 && !recovery {
		d := s.delimiters[len(s.delimiters)-1]
		if c := l.next(); valid[cythonEscapeInterpolation] && (c == '{' || c == '}') && d&cythonFormat != 0 {
			l.markEnd()
			l.advance()
			if l.next() != c {
				return 0, false
			}
			l.advance()
			l.markEnd()
			return cythonEscapeInterpolation, true
		}
		if valid[cythonStringContent] {
			if token, ok, done := s.scanString(l, d); done {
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
		case c == '#' && (valid[cythonIndent] || valid[cythonDedent] || valid[cythonNewline] || valid[cythonExcept]):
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
			if valid[cythonIndent] && indent > uint32(current) {
				s.indents = append(s.indents, uint16(indent))
				return cythonIndent, true
			}
			atString := valid[cythonStringStart] && (l.next() == '"' || l.next() == '\'' || l.next() == '`')
			// A dedent waits until the comments that are indented as much as
			// the block are read.
			if (valid[cythonDedent] || !valid[cythonNewline] && !atString && !withinBrackets) &&
				indent < uint32(current) && !s.insideFormat && commentIndent < int(current) {
				s.indents = s.indents[:n-1]
				return cythonDedent, true
			}
		}
		if valid[cythonNewline] && !recovery {
			return cythonNewline, true
		}
	}

	if commentIndent == -1 && valid[cythonStringStart] {
		return cythonStringStart, s.scanStringStart(l)
	}
	return 0, false
}

// scanStringStart reads the letters and quotes that a string starts with.
func (s *cythonScanner) scanStringStart(l *lexer) bool {
	var d cythonDelimiter
letters:
	for {
		switch l.next() {
		case 'f', 'F':
			d |= cythonFormat
		case 'r', 'R':
			d |= cythonRaw
		case 'b', 'B':
			d |= cythonBytes
		case 'c', 'u', 'U':
		default:
			break letters
		}
		l.advance()
	}

	quote := l.next()
	switch quote {
	case '`':
		d |= cythonBackQuote
	case '\'':
		d |= cythonSingleQuote
	case '"':
		d |= cythonDoubleQuote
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
			d |= cythonTriple
		}
	}
	s.delimiters = append(s.delimiters, d)
	s.insideFormat = d&cythonFormat != 0
	return true
}

// scanString reads the text of a string, or its end if that is next. It is not
// done if the text of the file ends before that.
func (s *cythonScanner) scanString(l *lexer, d cythonDelimiter) (token int, ok, done bool) {
	hasContent := false
	for l.next() != 0 {
		switch c := l.next(); {
		case (c == '{' || c == '}') && d&cythonFormat != 0:
			l.markEnd()
			return cythonStringContent, hasContent, true
		case c == '\\' && d&cythonRaw != 0:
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
			if d&cythonBytes == 0 {
				return cythonStringContent, hasContent, true
			}
			// There is no \N, \u or \U in bytes.
			l.advance()
			if l.next() != 'N' && l.next() != 'u' && l.next() != 'U' {
				return cythonStringContent, hasContent, true
			}
			l.advance()
		case c == d.end() && d&cythonTriple != 0:
			l.markEnd()
			l.advance()
			if l.next() == c {
				l.advance()
				if l.next() == c {
					if hasContent {
						return cythonStringContent, true, true
					}
					l.advance()
					l.markEnd()
					s.endString()
					return cythonStringEnd, true, true
				}
			}
			l.markEnd()
			return cythonStringContent, true, true
		case c == d.end():
			if hasContent {
				l.markEnd()
				return cythonStringContent, true, true
			}
			l.advance()
			l.markEnd()
			s.endString()
			return cythonStringEnd, true, true
		case c == '\n' && hasContent && d&cythonTriple == 0:
			return 0, false, true
		}
		l.advance()
		hasContent = true
	}
	return 0, false, false
}

func (s *cythonScanner) endString() {
	s.delimiters = s.delimiters[:len(s.delimiters)-1]
	s.insideFormat = false
}
