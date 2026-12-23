// The scanner of koka, a port of src/scanner.c of https://github.com/koka-community/tree-sitter-koka.
// Copyright (c) 2026 Koka-Community authors. MIT License.

package scanners

import "encoding/binary"

func init() { known["koka"] = func() scanner { return &kokaScanner{} } }

const (
	kokaOpenBrace = iota
	kokaCloseBrace
	kokaSemi
	kokaRawString
	kokaEndContinuationSignal
)

// kokaTabWidth is how many columns a tab counts for.
const kokaTabWidth = 8

// kokaScanner has the tokens that are still to be given and the indents of the
// open layouts, outermost first.
type kokaScanner struct {
	closeBraces  int
	semis        int
	openBrace    bool
	noFinalSemi  bool
	eofSemiGiven bool
	// pushAfterBrace says that an explicit brace was read, so the next token
	// sets the indent of its layout.
	pushAfterBrace bool
	stack          []int32
}

func (s *kokaScanner) push(indent int) { s.stack = append(s.stack, int32(indent)) }

func (s *kokaScanner) pop() {
	if len(s.stack) > 0 {
		s.stack = s.stack[:len(s.stack)-1]
	}
}

// top returns the indent of the innermost layout, or 0.
func (s *kokaScanner) top() int {
	if len(s.stack) == 0 {
		return 0
	}
	return int(s.stack[len(s.stack)-1])
}

// closeLayout ends the innermost layout: its tokens are to be given next.
func (s *kokaScanner) closeLayout() {
	s.closeBraces++
	s.semis++
	s.pop()
}

// kokaStartsCont reports whether a token that may continue the line before it
// does. Only the low byte of a character counts, as in C.
func kokaStartsCont(l *lexer) bool {
	switch l.next() {
	case '>': // not >> or >|<
		l.advance()
		switch l.next() {
		case '>':
			return false
		case '|':
			l.advance()
			return l.next() != '<'
		}
		return true
	case '<': // also <-, but not <<
		l.advance()
		return l.next() != '<'
	case 't', 'e': // then, else and elif
	default:
		return false
	}

	var word [4]byte
	for i := range word {
		word[i] = byte(l.next())
		l.advance()
	}
	if w := string(word[:]); w != "then" && w != "else" && w != "elif" {
		return false
	}
	c := byte(l.next())
	return !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || l.next() == '\'')
}

func (s *kokaScanner) scan(l *lexer, valid []bool) (int, bool) {
	if s.closeBraces >= s.semis && s.closeBraces > 0 {
		s.closeBraces--
		if s.semis == 1 && s.noFinalSemi {
			s.semis = 0
			s.noFinalSemi = false
		}
		return kokaCloseBrace, true
	}
	if s.semis > 0 {
		s.semis--
		return kokaSemi, true
	}
	if s.openBrace {
		// Where it is not valid, the C gives no token, which means this one.
		s.openBrace = false
		return kokaOpenBrace, true
	}

	l.markEnd()

	foundEOL := false
	indent := 0
space:
	for {
		switch l.next() {
		case ' ':
			indent++
		case '\t':
			indent += kokaTabWidth
		case '\r':
			indent = 0
		case '\n':
			foundEOL = true
			indent = 0
		default:
			break space
		}
		l.skip()
	}

	if s.pushAfterBrace {
		if foundEOL {
			s.push(indent)
		} else {
			s.push(l.column())
		}
		s.pushAfterBrace = false
	}

	startCont, maybeStartCont := false, false
	switch l.next() {
	case '$', '%', '&', '*', '+', '#', '\\', '^', '.', '=', ')', ']', '{', '}', ':', '-', '|':
		startCont = true
	case '>', '<', 't', 'e':
		// More has to be read to know. None of these start a token that is
		// looked for at the end, so nothing is lost by that.
		maybeStartCont = true
	}

	if foundEOL {
		prev := s.top()
		if prev < indent && valid[kokaOpenBrace] && !valid[kokaEndContinuationSignal] &&
			!startCont && (!maybeStartCont || !kokaStartsCont(l)) {
			s.push(indent)
			return kokaOpenBrace, true
		} else if prev == indent && valid[kokaSemi] && !valid[kokaEndContinuationSignal] && !startCont {
			l.markEnd()
			return kokaSemi, !maybeStartCont || !kokaStartsCont(l)
		} else if prev > indent && valid[kokaSemi] && l.next() != '}' {
			l.markEnd()
			for len(s.stack) > 0 && s.top() > indent {
				s.closeLayout()
			}
			if startCont || maybeStartCont && kokaStartsCont(l) {
				s.noFinalSemi = true
			}
			if s.top() < indent {
				s.openBrace = true
				s.push(indent)
				s.noFinalSemi = true
			}
			return kokaSemi, true
		}
	}

	for l.eof() && len(s.stack) > 0 {
		s.closeLayout()
	}
	if l.eof() && !s.eofSemiGiven {
		s.eofSemiGiven = true
		return kokaSemi, true
	}

	if maybeStartCont {
		return 0, false
	}
	switch l.next() {
	case '{':
		if !valid[kokaOpenBrace] {
			break
		}
		l.advance()
		l.markEnd()
		s.pushAfterBrace = true
		return kokaOpenBrace, true

	case '}':
		if !valid[kokaCloseBrace] {
			break
		}
		l.advance()
		l.markEnd()
		if !foundEOL {
			indent = l.column()
		}
		s.closeLayout()
		for len(s.stack) > 0 && s.top() > indent {
			s.closeLayout()
		}
		s.noFinalSemi = true
		return kokaSemi, true

	case ';':
		if !valid[kokaSemi] {
			break
		}
		l.advance()
		l.markEnd()
		return kokaSemi, true

	case 'r':
		if valid[kokaRawString] {
			return kokaRawString, kokaScanRawString(l)
		}
	}

	return 0, false
}

// kokaScanRawString reads a string such as r#"..."#.
func kokaScanRawString(l *lexer) bool {
	l.advance()

	pounds := 0
	for l.next() == '#' {
		pounds++
		l.advance()
	}
	if l.next() != '"' {
		return false
	}

	l.advance()

	for !l.eof() {
		quote := l.next() == '"'
		l.advance()
		if !quote {
			continue
		}
		// Unlike in C, what ends this can be another quote, which is looked at again.
		n := 0
		for ; n < pounds && l.next() == '#'; n++ {
			l.advance()
		}
		if n == pounds {
			l.markEnd()
			return true
		}
	}
	return false
}

func (s *kokaScanner) save(buf []byte) int {
	flags := byte(0)
	for i, f := range []bool{s.openBrace, s.noFinalSemi, s.eofSemiGiven, s.pushAfterBrace} {
		if f {
			flags |= 1 << i
		}
	}
	buf[0] = flags
	binary.LittleEndian.PutUint32(buf[1:], uint32(s.closeBraces))
	binary.LittleEndian.PutUint32(buf[5:], uint32(s.semis))
	size := 9
	for _, indent := range s.stack {
		if size+4 > len(buf) {
			break
		}
		binary.LittleEndian.PutUint32(buf[size:], uint32(indent))
		size += 4
	}
	return size
}

func (s *kokaScanner) load(buf []byte) {
	*s = kokaScanner{stack: s.stack[:0]}
	if len(buf) < 9 {
		return
	}
	s.openBrace = buf[0]&1 != 0
	s.noFinalSemi = buf[0]&2 != 0
	s.eofSemiGiven = buf[0]&4 != 0
	s.pushAfterBrace = buf[0]&8 != 0
	s.closeBraces = int(binary.LittleEndian.Uint32(buf[1:]))
	s.semis = int(binary.LittleEndian.Uint32(buf[5:]))
	for buf = buf[9:]; len(buf) >= 4; buf = buf[4:] {
		s.push(int(binary.LittleEndian.Uint32(buf)))
	}
}
