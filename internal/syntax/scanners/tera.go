// The scanner of tera, a port of src/scanner.c of https://github.com/uncenter/tree-sitter-tera.
// Copyright (c) 2024 uncenter, MIT License.

package scanners

func init() { known["tera"] = func() scanner { return &teraScanner{} } }

const (
	teraFrontmatterDelimiter = iota
	teraContent
	teraRawContent
)

type teraScanner struct{ started, ended bool } // the frontmatter

func (s *teraScanner) save(buf []byte) int {
	buf[0], buf[1] = 0, 0
	if s.started {
		buf[0] = 1
	}
	if s.ended {
		buf[1] = 1
	}
	return 2
}

func (s *teraScanner) load(buf []byte) {
	*s = teraScanner{}
	if len(buf) >= 2 {
		s.started, s.ended = buf[0] != 0, buf[1] != 0
	}
}

func (s *teraScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[teraFrontmatterDelimiter] && l.column() == 0 {
		if !s.started && teraScanDelimiter(l) {
			s.started = true
			return teraFrontmatterDelimiter, true
		}
		if !s.ended && teraScanDelimiter(l) {
			s.ended = true
			return teraFrontmatterDelimiter, true
		}
	}

	// Inside `{% raw %}`, content is not valid. Both are valid in error
	// recovery, where the rest of the file should not be taken as raw text.
	if valid[teraRawContent] && !valid[teraContent] {
		return teraRawContent, teraScanRaw(l)
	}
	return teraContent, valid[teraContent] && s.scanContent(l)
}

// scanContent reads up to the next tag or the end of the frontmatter. An empty
// token would make the parser loop, so there has to be something before that.
func (s *teraScanner) scanContent(l *lexer) bool {
	marked, hasContent := false, false
loop:
	for l.next() != 0 {
		marked = false
		switch c := l.next(); {
		case c == '-' && s.started && !s.ended:
			l.markEnd()
			dashes := 0
			for l.next() == '-' && dashes < 3 {
				l.advance()
				dashes++
			}
			if dashes == 3 {
				marked = true
				break loop
			}
		case c == '{':
			l.markEnd()
			l.advance()
			if c := l.next(); c == '{' || c == '#' || c == '%' {
				marked = true
				break loop
			}
		default:
			l.advance()
		}
		hasContent = true
	}
	if !marked {
		l.markEnd()
	}
	return hasContent
}

// teraScanDelimiter reads the `---` before or after the frontmatter.
func teraScanDelimiter(l *lexer) bool {
	for range 3 {
		if l.next() != '-' {
			return false
		}
		l.advance()
	}
	if !isSpace(l.next()) {
		return false
	}
	l.markEnd()
	for isSpace(l.next()) && l.next() != '\n' {
		l.advance()
	}
	if l.next() != '\n' {
		return false
	}
	l.advance()
	return true
}

// teraScanEndraw reads `{% endraw %}` up to the last brace, if it is next.
func teraScanEndraw(l *lexer) bool {
	if l.next() != '{' {
		return false
	}
	l.advance()
	if l.next() != '%' {
		return false
	}
	l.advance()
	if l.next() == '-' {
		l.advance()
	}
	for isSpace(l.next()) {
		l.advance()
	}
	for _, c := range "endraw" {
		if l.next() != c {
			return false
		}
		l.advance()
	}
	for isSpace(l.next()) {
		l.advance()
	}
	if l.next() == '-' {
		l.advance()
	}
	if l.next() != '%' {
		return false
	}
	l.advance()
	return l.next() == '}'
}

// teraScanRaw reads up to the next `{% endraw %}`.
func teraScanRaw(l *lexer) bool {
	hasContent := false
	for l.next() != 0 {
		if l.next() == '{' {
			l.markEnd()
			if teraScanEndraw(l) {
				break
			}
		} else {
			l.advance()
		}
		hasContent = true
	}
	if l.next() == 0 {
		l.markEnd()
	}
	return hasContent
}
