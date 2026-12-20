// The scanner of caddyfile, a port of src/scanner.c of https://github.com/caddyserver/tree-sitter-caddyfile.
// Copyright (c) 2025 Matthew Penner, MIT License.

package scanners

func init() { known["caddyfile"] = func() scanner { return &caddyfileScanner{} } }

const (
	caddyfileHeredocStart = iota
	caddyfileHeredocBody
	caddyfileHeredocEnd
)

// caddyfileMaxDelimiter is how much of a delimiter is read.
const caddyfileMaxDelimiter = 31

// caddyfileScanner finds the parts of heredocs.
type caddyfileScanner struct {
	inHeredoc bool
	delimiter string
}

func (s *caddyfileScanner) scan(l *lexer, valid []bool) (int, bool) {
	// What one of these has read stays read for the next, as in C.
	if valid[caddyfileHeredocEnd] && s.scanEnd(l) {
		return caddyfileHeredocEnd, true
	}
	if valid[caddyfileHeredocBody] && s.scanBody(l) {
		return caddyfileHeredocBody, true
	}
	if valid[caddyfileHeredocStart] && s.scanStart(l) {
		return caddyfileHeredocStart, true
	}
	return 0, false
}

func caddyfileIsMarker(c rune) bool {
	return 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || isDigit(c) || c == '_'
}

func (s *caddyfileScanner) scanStart(l *lexer) bool {
	if !caddyfileIsMarker(l.next()) {
		return false
	}
	var delimiter []byte
	for caddyfileIsMarker(l.next()) && len(delimiter) < caddyfileMaxDelimiter {
		delimiter = append(delimiter, byte(l.next()))
		l.advance()
	}
	s.delimiter = string(delimiter)
	s.inHeredoc = true
	if l.next() != '\n' && l.next() != '\r' {
		return false
	}
	l.markEnd()
	return true
}

func (s *caddyfileScanner) scanBody(l *lexer) bool {
	if !s.inHeredoc {
		return false
	}
	if l.column() == 0 {
		for l.next() == ' ' || l.next() == '\t' {
			l.advance()
		}
		matched := s.matchDelimiter(l)
		if matched == len(s.delimiter) && (l.next() == '\n' || l.next() == '\r' || l.next() == 0) {
			// This is the end, which scanEnd is for.
			l.markEnd()
			return false
		}
		if matched > 0 {
			l.markEnd()
			return true
		}
	}

	hasContent := false
	for l.next() != 0 {
		hasContent = true
		l.advance()
		if l.next() == '\n' {
			l.advance()
			break
		}
	}
	if !hasContent {
		return false
	}
	l.markEnd()
	return true
}

func (s *caddyfileScanner) scanEnd(l *lexer) bool {
	if !s.inHeredoc || l.column() != 0 {
		return false
	}
	for l.next() == ' ' || l.next() == '\t' {
		l.advance()
	}
	if s.matchDelimiter(l) < len(s.delimiter) {
		return false
	}
	// What comes after the delimiter, such as a status, is for the grammar.
	l.markEnd()
	if l.next() == '\n' || l.next() == '\r' {
		l.advance()
	}
	s.inHeredoc = false
	return true
}

// matchDelimiter reads as much of the delimiter as is there, and returns how
// many characters that is.
func (s *caddyfileScanner) matchDelimiter(l *lexer) int {
	for i, c := range s.delimiter {
		if l.next() != c {
			return i
		}
		l.advance()
	}
	return len(s.delimiter)
}

func (s *caddyfileScanner) save(buf []byte) int {
	if !s.inHeredoc {
		buf[0] = 0
		return 1
	}
	buf[0] = 1
	return 1 + copy(buf[1:], s.delimiter)
}

func (s *caddyfileScanner) load(buf []byte) {
	*s = caddyfileScanner{}
	if len(buf) > 0 && buf[0] == 1 {
		s.inHeredoc = true
		s.delimiter = string(buf[1:])
	}
}
