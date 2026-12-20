// The scanner of snakemake, a port of src/scanner.c of https://github.com/osthomas/tree-sitter-snakemake.
// Copyright (c) 2016 Max Brunsfeld, Copyright (c) 2023 Oliver Thomas, MIT License.

package scanners

import "encoding/binary"

func init() { known["snakemake"] = func() scanner { return &snakemakeScanner{} } }

const (
	snakemakeNewline = iota
	snakemakeIndent
	snakemakeDedent
	snakemakeStringStart
	snakemakeStringContent
	snakemakeEscapeInterpolation
	snakemakeStringEnd
	snakemakeComment
	snakemakeCloseParen
	snakemakeCloseBracket
	snakemakeCloseBrace
	snakemakeExcept
	snakemakeAllowWildcardDef
	snakemakeAllowWildcardInterp
	snakemakeDisallowWildcard
	snakemakeWildcardDefOpen
	snakemakeWildcardInterpOpen
	snakemakeInDirectiveParameters // only says where we are
)

// Which wildcards a string can have.
const (
	snakemakeNoWildcard = iota
	snakemakeDefinition
	snakemakeInterpolation
)

// What there is to know about a string.
const (
	snakemakeSingleQuote = 1 << iota
	snakemakeDoubleQuote
	snakemakeBackQuote
	snakemakeRaw
	snakemakeFormat
	snakemakeTriple
	snakemakeBytes
)

// snakemakeDelimiter has the flags of a string.
type snakemakeDelimiter byte

// end returns the quote that ends the string, or 0.
func (d snakemakeDelimiter) end() rune {
	switch {
	case d&snakemakeSingleQuote != 0:
		return '\''
	case d&snakemakeDoubleQuote != 0:
		return '"'
	case d&snakemakeBackQuote != 0:
		return '`'
	}
	return 0
}

type snakemakeScanner struct {
	indents      []uint16             // the first one is always 0
	delimiters   []snakemakeDelimiter // of the strings we are in
	wildcard     byte
	insideFormat bool
}

func (s *snakemakeScanner) save(buf []byte) int {
	buf[0], buf[1] = s.wildcard, 0
	if s.insideFormat {
		buf[1] = 1
	}
	delimiters := s.delimiters[:min(len(s.delimiters), 255)]
	buf[2] = byte(len(delimiters))
	n := 3
	for _, d := range delimiters {
		buf[n] = byte(d)
		n++
	}
	for _, indent := range s.indents[min(1, len(s.indents)):] {
		if n+2 > len(buf) {
			break
		}
		binary.LittleEndian.PutUint16(buf[n:], indent)
		n += 2
	}
	return n
}

func (s *snakemakeScanner) load(buf []byte) {
	*s = snakemakeScanner{indents: append(s.indents[:0], 0), delimiters: s.delimiters[:0]}
	if len(buf) < 3 {
		return
	}
	s.wildcard, s.insideFormat = buf[0], buf[1] != 0
	n := 3 + int(buf[2])
	for _, d := range buf[3:n] {
		s.delimiters = append(s.delimiters, snakemakeDelimiter(d))
	}
	for ; n+2 <= len(buf); n += 2 {
		s.indents = append(s.indents, binary.LittleEndian.Uint16(buf[n:]))
	}
}

func (s *snakemakeScanner) scan(l *lexer, valid []bool) (int, bool) {
	recovery := valid[snakemakeStringContent] && valid[snakemakeIndent]
	// The parameters of a directive are as if they were in brackets.
	withinBrackets := valid[snakemakeCloseBrace] || valid[snakemakeCloseParen] || valid[snakemakeCloseBracket] ||
		valid[snakemakeInDirectiveParameters]

	// These tokens are empty, and say which wildcards the next strings have.
	if valid[snakemakeAllowWildcardDef] {
		s.wildcard = snakemakeDefinition
		if !recovery {
			return snakemakeAllowWildcardDef, true
		}
	}
	if valid[snakemakeAllowWildcardInterp] {
		s.wildcard = snakemakeInterpolation
		if !recovery {
			return snakemakeAllowWildcardInterp, true
		}
	}
	if valid[snakemakeDisallowWildcard] {
		s.wildcard = snakemakeNoWildcard
		if !recovery {
			return snakemakeDisallowWildcard, true
		}
	}

	if len(s.delimiters) > 0 && !recovery {
		d := s.delimiters[len(s.delimiters)-1]
		if c := l.next(); valid[snakemakeEscapeInterpolation] && s.wildcard == snakemakeNoWildcard && (c == '{' || c == '}') && d&snakemakeFormat != 0 {
			l.markEnd()
			l.advance()
			if l.next() != c {
				return 0, false
			}
			l.advance()
			l.markEnd()
			return snakemakeEscapeInterpolation, true
		}
		if valid[snakemakeStringContent] {
			if token, ok, done := s.scanString(l, d); done {
				return token, ok
			}
		}
	}

	l.markEnd()
	foundNewline := false
	indent := uint16(0)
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
		case c == '#' && (valid[snakemakeIndent] || valid[snakemakeDedent] || valid[snakemakeNewline] || valid[snakemakeExcept]):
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
			if valid[snakemakeIndent] && indent > current {
				s.indents = append(s.indents, indent)
				return snakemakeIndent, true
			}
			atString := valid[snakemakeStringStart] && (l.next() == '"' || l.next() == '\'' || l.next() == '`')
			// A dedent waits until the comments that are indented as much as
			// the block are read.
			if (valid[snakemakeDedent] || !valid[snakemakeNewline] && !atString && !withinBrackets) &&
				indent < current && !s.insideFormat && commentIndent < int(current) {
				s.indents = s.indents[:n-1]
				return snakemakeDedent, true
			}
		}
		if valid[snakemakeNewline] && !recovery {
			return snakemakeNewline, true
		}
	}

	if commentIndent == -1 && valid[snakemakeStringStart] {
		return snakemakeStringStart, s.scanStringStart(l)
	}
	return 0, false
}

// scanStringStart reads the letters and quotes that a string starts with.
func (s *snakemakeScanner) scanStringStart(l *lexer) bool {
	var d snakemakeDelimiter
letters:
	for {
		switch l.next() {
		case 'f', 'F', 't', 'T':
			d |= snakemakeFormat
		case 'r', 'R':
			d |= snakemakeRaw
		case 'b', 'B':
			d |= snakemakeBytes
		case 'u', 'U':
		default:
			break letters
		}
		l.advance()
	}

	quote := l.next()
	switch quote {
	case '`':
		d |= snakemakeBackQuote
	case '\'':
		d |= snakemakeSingleQuote
	case '"':
		d |= snakemakeDoubleQuote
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
			d |= snakemakeTriple
		}
	}
	s.delimiters = append(s.delimiters, d)
	s.insideFormat = d&snakemakeFormat != 0
	return true
}

// scanString reads the text of a string, or its end if that is next. It is not
// done if the text of the file ends before that.
func (s *snakemakeScanner) scanString(l *lexer, d snakemakeDelimiter) (token int, ok, done bool) {
	hasContent := false
	for l.next() != 0 {
		switch c := l.next(); {
		case (c == '{' || c == '}') && d&snakemakeFormat != 0:
			// There are no wildcards in a format string.
			l.markEnd()
			return snakemakeStringContent, hasContent, true
		case c == '{' && s.wildcard == snakemakeInterpolation:
			return snakemakeScanInterpolation(l), true, true
		case c == '{' && s.wildcard == snakemakeDefinition:
			return snakemakeScanDefinition(l, hasContent), true, true
		case c == '\\' && d&snakemakeRaw != 0:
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
			if d&snakemakeBytes == 0 {
				return snakemakeStringContent, hasContent, true
			}
			// There is no \N, \u or \U in bytes.
			l.advance()
			if l.next() != 'N' && l.next() != 'u' && l.next() != 'U' {
				return snakemakeStringContent, hasContent, true
			}
			l.advance()
		case c == d.end() && d&snakemakeTriple != 0:
			l.markEnd()
			l.advance()
			if l.next() == c {
				l.advance()
				if l.next() == c {
					if hasContent {
						return snakemakeStringContent, true, true
					}
					l.advance()
					l.markEnd()
					s.endString()
					return snakemakeStringEnd, true, true
				}
			}
			l.markEnd()
			return snakemakeStringContent, true, true
		case c == d.end():
			if hasContent {
				l.markEnd()
				return snakemakeStringContent, true, true
			}
			l.advance()
			l.markEnd()
			s.endString()
			return snakemakeStringEnd, true, true
		case c == '\n' && hasContent && d&snakemakeTriple == 0:
			return 0, false, true
		}
		l.advance()
		hasContent = true
	}
	return 0, false, false
}

func (s *snakemakeScanner) endString() {
	s.delimiters = s.delimiters[:len(s.delimiters)-1]
	s.insideFormat = false
}

// snakemakeScanInterpolation reads the brace before a wildcard that is used, or two
// that stand for one.
func snakemakeScanInterpolation(l *lexer) int {
	l.markEnd()
	l.advance()
	if l.next() != '{' {
		return snakemakeWildcardInterpOpen
	}
	l.advance()
	l.markEnd()
	return snakemakeStringContent
}

// snakemakeScanDefinition reads the brace before a wildcard that is defined. Of many
// braces only the last one is that, and it is none if there is nothing in it.
func snakemakeScanDefinition(l *lexer, hasContent bool) int {
	l.markEnd()
	l.advance()
	for l.next() == '{' {
		l.markEnd()
		l.advance()
		hasContent = true
	}
	if hasContent {
		return snakemakeStringContent
	}
	if l.next() == '}' {
		l.markEnd()
		l.advance()
		return snakemakeStringContent
	}
	l.advance()
	return snakemakeWildcardDefOpen
}
