// The scanner of sql, a port of src/scanner.c of https://github.com/DerekStride/tree-sitter-sql.
// Copyright (c) 2021 Derek Stride, MIT License.

package scanners

import "strings"

func init() { known["sql"] = func() scanner { return &sqlScanner{} } }

const (
	sqlStartTag = iota
	sqlEndTag
	sqlString
)

// sqlScanner knows the tag, such as $body$, of the string that it is in.
type sqlScanner struct{ tag string }

// save adds the byte with which a string ends in C.
func (s *sqlScanner) save(buf []byte) int {
	if s.tag == "" || len(s.tag)+1 >= maxState {
		return 0
	}
	n := copy(buf, s.tag)
	buf[n] = 0
	return n + 1
}

func (s *sqlScanner) load(buf []byte) {
	s.tag = ""
	if len(buf) > 1 {
		s.tag = string(buf[:len(buf)-1])
	}
}

// sqlScanTag reads a tag, and returns "" if there is none. Characters are cut
// to a byte, as in C, where a tag also ends at the first 0.
func sqlScanTag(l *lexer) string {
	if l.next() != '$' {
		return ""
	}
	tag := []byte{'$'}
	l.advance()
	for l.next() != '$' {
		// It is a name or nothing. With anything else in it $1,$ would be one, as in ($1,$2).
		if c := l.next(); c < 0x80 && c != '_' && !isAlpha(c) && (!isDigit(c) || len(tag) == 1) {
			return ""
		}
		tag = append(tag, byte(l.next()))
		l.advance()
	}
	l.advance()
	cut, _, _ := strings.Cut(string(tag)+"$", "\x00")
	return cut
}

func (s *sqlScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[sqlStartTag] && s.tag == "" {
		for isSpace(l.next()) {
			l.skip()
		}
		tag := sqlScanTag(l)
		if tag == "" {
			return 0, false
		}
		s.tag = tag
		return sqlStartTag, true
	}

	if valid[sqlEndTag] && s.tag != "" {
		for isSpace(l.next()) {
			l.skip()
		}
		if sqlScanTag(l) != s.tag {
			return 0, false
		}
		s.tag = ""
		return sqlEndTag, true
	}

	if valid[sqlString] {
		l.markEnd()
		for isSpace(l.next()) {
			l.skip()
		}
		start := sqlScanTag(l)
		if start == "" || s.tag == start {
			return 0, false
		}
		for !l.eof() {
			switch sqlScanTag(l) {
			case "":
				l.advance()
			case start:
				l.markEnd()
				return sqlString, true
			}
		}
	}
	return 0, false
}
