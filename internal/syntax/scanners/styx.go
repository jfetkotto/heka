// The scanner of styx, a port of src/scanner.c of crates/tree-sitter-styx of https://github.com/bearcove/styx.
// Its licence files name no copyright holder, MIT License or Apache License 2.0.

package scanners

func init() { known["styx"] = func() scanner { return &styxScanner{} } }

const (
	styxHeredocStart = iota
	styxHeredocLang
	styxHeredocContent
	styxHeredocEnd
	styxRawStringStart
	styxRawStringContent
	styxRawStringEnd
	styxUnitAt
	styxTagStart
	styxImmediateRawStringStart
	styxImmediateUnitAt
)

const (
	styxMaxDelimiter = 16
	styxMaxHashes    = 255
)

type styxScanner struct {
	delimiter   string // of the heredoc
	inHeredoc   bool
	needsLang   bool // after the start of a heredoc, before the newline
	hashes      byte // of the raw string
	inRawString bool
}

func (s *styxScanner) save(buf []byte) int {
	flags := byte(0)
	if s.inHeredoc {
		flags |= 1
	}
	if s.needsLang {
		flags |= 2
	}
	if s.inRawString {
		flags |= 4
	}
	buf[0], buf[1] = flags, s.hashes
	return 2 + copy(buf[2:], s.delimiter)
}

func (s *styxScanner) load(buf []byte) {
	*s = styxScanner{}
	if len(buf) >= 2 {
		s.inHeredoc, s.needsLang, s.inRawString = buf[0]&1 != 0, buf[0]&2 != 0, buf[0]&4 != 0
		s.hashes, s.delimiter = buf[1], string(buf[2:])
	}
}

func (s *styxScanner) scan(l *lexer, valid []bool) (int, bool) {
	// These come before any space is skipped.
	if s.needsLang && valid[styxHeredocLang] && s.scanHeredocLang(l) {
		return styxHeredocLang, true
	}
	if s.inHeredoc && (valid[styxHeredocContent] || valid[styxHeredocEnd]) {
		return s.scanHeredoc(l)
	}
	if s.inRawString && (valid[styxRawStringContent] || valid[styxRawStringEnd]) {
		return s.scanRawString(l)
	}

	// So do those that must follow a tag at once.
	if valid[styxImmediateUnitAt] && l.next() == '@' {
		l.markEnd()
		l.advance()
		if styxIsTagStart(l.next()) {
			return 0, false // a new tag
		}
		l.markEnd()
		return styxImmediateUnitAt, true
	}
	if valid[styxImmediateRawStringStart] && l.next() == 'r' {
		return styxImmediateRawStringStart, s.scanRawStringStart(l)
	}

	if !s.inHeredoc && !s.inRawString {
		for l.next() == ' ' || l.next() == '\t' {
			l.skip()
		}
	}
	if (valid[styxUnitAt] || valid[styxTagStart]) && l.next() == '@' {
		return styxScanAt(l, valid)
	}
	if valid[styxHeredocStart] && l.next() == '<' {
		return styxHeredocStart, s.scanHeredocStart(l)
	}
	if valid[styxRawStringStart] && l.next() == 'r' {
		return styxRawStringStart, s.scanRawStringStart(l)
	}
	return 0, false
}

// scanHeredocStart reads `<<DELIM`, without a language or the newline.
func (s *styxScanner) scanHeredocStart(l *lexer) bool {
	for range 2 {
		if l.next() != '<' {
			return false
		}
		l.advance()
	}
	if !styxIsUpper(l.next()) {
		return false
	}
	var delimiter []byte
	for (styxIsUpper(l.next()) || isDigit(l.next()) || l.next() == '_') && len(delimiter) < styxMaxDelimiter {
		delimiter = append(delimiter, byte(l.next()))
		l.advance()
	}
	s.delimiter = string(delimiter)
	if l.next() != ',' && l.next() != '\n' && l.next() != '\r' {
		return false
	}
	s.inHeredoc = true
	s.needsLang = true
	return true
}

// scanHeredocLang reads the language after `<<DELIM,`. The comma is not in the
// token.
func (s *styxScanner) scanHeredocLang(l *lexer) bool {
	if l.next() != ',' {
		return false
	}
	l.skip()
	if !styxIsLower(l.next()) {
		return false
	}
	for c := l.next(); styxIsLower(c) || isDigit(c) || c == '_' || c == '.' || c == '-'; c = l.next() {
		l.advance()
	}
	l.markEnd()
	if l.next() != '\n' && l.next() != '\r' {
		return false
	}
	styxAdvanceNewline(l)
	s.needsLang = false
	return true
}

// scanHeredoc reads the lines up to the delimiter, or that if it is next.
func (s *styxScanner) scanHeredoc(l *lexer) (int, bool) {
	// With no language, the newline after the start is still there.
	if s.needsLang {
		styxAdvanceNewline(l)
		s.needsLang = false
	}
	hasContent := false
	for {
		l.markEnd()
		for l.next() == ' ' || l.next() == '\t' {
			l.advance()
		}
		if s.atDelimiter(l) && (l.next() == '\n' || l.next() == '\r' || l.eof()) {
			if hasContent {
				return styxHeredocContent, true
			}
			s.inHeredoc = false
			l.markEnd()
			return styxHeredocEnd, true
		}

		hasContent = true
		for l.next() != '\n' && l.next() != '\r' && !l.eof() {
			l.advance()
		}
		styxAdvanceNewline(l)
		if l.eof() {
			l.markEnd()
			return styxHeredocContent, true
		}
	}
}

// atDelimiter reads as much of the delimiter as is there, and reports whether
// that is all of it.
func (s *styxScanner) atDelimiter(l *lexer) bool {
	for _, c := range s.delimiter {
		if l.next() != c {
			return false
		}
		l.advance()
	}
	return true
}

// scanRawStringStart reads the `r#"`, with any number of hashes.
func (s *styxScanner) scanRawStringStart(l *lexer) bool {
	if l.next() != 'r' {
		return false
	}
	l.advance()
	s.hashes = 0
	for l.next() == '#' && s.hashes < styxMaxHashes {
		s.hashes++
		l.advance()
	}
	if l.next() != '"' {
		return false
	}
	l.advance()
	s.inRawString = true
	return true
}

// scanRawString reads up to the end of a raw string, or that if it is next.
func (s *styxScanner) scanRawString(l *lexer) (int, bool) {
	hasContent := false
	for !l.eof() {
		if l.next() == '"' {
			l.markEnd()
			l.advance()
			hashes := byte(0)
			for l.next() == '#' && hashes < s.hashes {
				hashes++
				l.advance()
			}
			if hashes == s.hashes {
				if hasContent {
					return styxRawStringContent, true
				}
				s.inRawString = false
				l.markEnd()
				return styxRawStringEnd, true
			}
		} else {
			l.advance()
		}
		hasContent = true
	}
	if hasContent {
		l.markEnd()
	}
	return styxRawStringContent, hasContent
}

// styxScanAt reads `@name`, or `@` alone.
func styxScanAt(l *lexer, valid []bool) (int, bool) {
	l.advance()
	if !styxIsTagStart(l.next()) {
		return styxUnitAt, valid[styxUnitAt]
	}
	if !valid[styxTagStart] {
		return 0, false
	}
	for c := l.next(); styxIsTagStart(c) || isDigit(c) || c == '.' || c == '-'; c = l.next() {
		l.advance()
	}
	return styxTagStart, true
}

func styxAdvanceNewline(l *lexer) {
	if l.next() == '\r' {
		l.advance()
	}
	if l.next() == '\n' {
		l.advance()
	}
}

func styxIsUpper(c rune) bool    { return 'A' <= c && c <= 'Z' }
func styxIsLower(c rune) bool    { return 'a' <= c && c <= 'z' }
func styxIsTagStart(c rune) bool { return styxIsUpper(c) || styxIsLower(c) || c == '_' }
