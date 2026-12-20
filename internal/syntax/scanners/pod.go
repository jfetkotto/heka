// The scanner of pod, a port of src/scanner.c of https://github.com/tree-sitter-perl/tree-sitter-pod.
// Artistic License 2.0. Its LICENSE names no holder of the copyright; its author is leonerd.

package scanners

func init() { known["pod"] = func() scanner { return &podScanner{} } }

const (
	podEOL = iota
	podStartCommand
	podStartPlain
	podStartVerbatim
	podContentPlain
	podIntseqLetter
	podIntseqStart
	podIntseqEnd
	podDataSection
	podIntseqEscapeLetter
)

const podMaxNested = 8

type podScanner struct {
	// counts has how many chevrons opened each sequence that is open.
	counts [podMaxNested]byte
	// nested is how many are open. Those past podMaxNested have one chevron.
	nested byte
	// emptyData is whether a data section without content was found, so that
	// another is not found at the same place for ever.
	emptyData bool
}

func (s *podScanner) save(buf []byte) int {
	n := copy(buf, s.counts[:])
	buf[n] = s.nested
	buf[n+1] = 0
	if s.emptyData {
		buf[n+1] = 1
	}
	return n + 2
}

func (s *podScanner) load(buf []byte) {
	*s = podScanner{}
	if len(buf) >= podMaxNested+2 {
		copy(s.counts[:], buf)
		s.nested = buf[podMaxNested]
		s.emptyData = buf[podMaxNested+1] != 0
	}
}

func (s *podScanner) push(count int) {
	if s.nested < podMaxNested {
		s.counts[s.nested] = byte(count)
	}
	s.nested++
}

// top returns how many chevrons end the innermost sequence. With none open C
// reads outside of the array; here it is one.
func (s *podScanner) top() int {
	if s.nested >= podMaxNested || s.nested == 0 {
		return 1
	}
	return int(s.counts[s.nested-1])
}

func (s *podScanner) pop() {
	if s.nested > 0 {
		s.nested--
	}
}

// podAtEnd reads =end, and reports whether it was there as a whole word.
func podAtEnd(l *lexer) bool {
	for _, c := range "=end" {
		if l.next() != c {
			return false
		}
		l.advance()
	}
	switch l.next() {
	case ' ', '\t', '\n', '\r':
		return true
	}
	return l.eof()
}

// data reads all up to =end at the start of a line.
func (s *podScanner) data(l *lexer) bool {
	if s.emptyData {
		s.emptyData = false
		return false
	}
	l.markEnd()
	lineStart := true
	gotContent := false
	for !l.eof() {
		c := l.next()
		if lineStart && c == '=' {
			l.markEnd()
			if podAtEnd(l) {
				s.emptyData = !gotContent
				return true
			}
			lineStart = false
			gotContent = true
			continue
		}
		l.advance()
		if c == '\r' && l.next() == '\n' {
			l.advance()
		}
		lineStart = c == '\n' || c == '\r'
		gotContent = true
	}
	l.markEnd()
	return true
}

// content reads text, or the letter before a sequence or the chevrons at its
// end if there is one here.
func (s *podScanner) content(l *lexer, valid []bool) (int, bool) {
	wantEnd := valid[podIntseqEnd]
	gotPlain := false

	if wantEnd && l.next() == '>' {
		count := s.top()
		for count != 0 && l.next() == '>' {
			l.advance()
			count--
		}
		if count == 0 {
			s.pop()
			return podIntseqEnd, true
		}
	}

	if c := l.next(); c >= 'A' && c <= 'Z' {
		l.advance()
		gotPlain = true
		// A verbatim paragraph has no sequences.
		if l.next() == '<' && valid[podIntseqLetter] {
			// What E<...> has is the name or number of an entity.
			if c == 'E' && valid[podIntseqEscapeLetter] {
				return podIntseqEscapeLetter, true
			}
			return podIntseqLetter, true
		}
	}

	atLinefeed := false
	for !l.eof() {
		c := l.next()
		if c == '\r' {
			l.advance()
			continue
		}
		if c == '\n' {
			if atLinefeed {
				// Stop at an empty line.
				return podContentPlain, gotPlain
			}
			atLinefeed = true
			l.markEnd()
			l.advance()
			continue
		}
		if c == '=' && atLinefeed {
			// There should be an empty line before a command, but many leave
			// it out.
			return podContentPlain, gotPlain
		}
		atLinefeed = false

		if c >= 'A' && c <= 'Z' && valid[podIntseqLetter] {
			l.markEnd()
			l.advance()
			if l.next() == '<' {
				return podContentPlain, true
			}
		} else if c == '>' && wantEnd {
			l.markEnd()
			for count := s.top(); count > 1 && l.next() == '>'; count-- {
				l.advance()
			}
			if l.next() == '>' {
				return podContentPlain, true
			}
		} else {
			l.advance()
		}
		gotPlain = true
	}
	l.markEnd()
	return podContentPlain, true
}

func (s *podScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[podEOL] {
		if l.eof() {
			return podEOL, true
		}
		if l.next() == '\r' {
			l.skip()
		}
		if l.next() == '\n' {
			l.skip()
			return podEOL, true
		}
	}
	if l.eof() {
		return 0, false
	}

	// This comes before the commands, as the parser wants it first after
	// =begin.
	if valid[podDataSection] {
		return podDataSection, s.data(l)
	}

	if valid[podStartCommand] || valid[podStartPlain] || valid[podStartVerbatim] {
		if l.column() > 0 {
			return 0, false
		}
		switch l.next() {
		case 0, '\n', '\r':
			return 0, false
		case '=':
			return podStartCommand, true
		case ' ', '\t':
			return podStartVerbatim, true
		}
		return podStartPlain, true
	}

	if valid[podIntseqStart] && l.next() == '<' {
		count := 0
		for l.next() == '<' {
			count++
			l.advance()
		}
		s.push(count)
		return podIntseqStart, true
	}

	if valid[podContentPlain] {
		return s.content(l, valid)
	}
	return 0, false
}
