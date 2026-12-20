// The scanner of koto, a port of src/scanner.c of https://github.com/koto-lang/tree-sitter-koto.
// Copyright (c) 2023 koto-lang, MIT License.

package scanners

import "encoding/binary"

func init() { known["koto"] = func() scanner { return &kotoScanner{} } }

const (
	kotoNewline = iota
	kotoIndent
	kotoDedent
	kotoComment
	kotoStringStart
	kotoStringEnd
	kotoRawStringStart
	kotoRawStringEnd
	kotoInterpolationStart
	kotoInterpolationEnd
	kotoContinuationAdd
	kotoContinuationMultiply
	kotoContinuationPower
	kotoContinuationComparison
)

// kotoMaxQuotes is how many of the open strings are saved. The C saves them
// all, with no regard to the size of the buffer.
const kotoMaxQuotes = 255

type kotoScanner struct {
	indents []uint16
	quotes  []byte // of the strings we are in
	// inString is set in the text of a string, where there are no comments,
	// and not in an expression inside it.
	inString bool
	hashes   byte // of the raw string
}

func (s *kotoScanner) save(buf []byte) int {
	buf[0], buf[1] = 0, s.hashes
	if s.inString {
		buf[0] = 1
	}
	quotes := s.quotes[:min(len(s.quotes), kotoMaxQuotes)]
	buf[2] = byte(len(quotes))
	n := 3 + copy(buf[3:], quotes)
	for _, indent := range s.indents {
		if n+2 > len(buf) {
			break
		}
		binary.LittleEndian.PutUint16(buf[n:], indent)
		n += 2
	}
	return n
}

func (s *kotoScanner) load(buf []byte) {
	*s = kotoScanner{indents: s.indents[:0], quotes: s.quotes[:0]}
	if len(buf) < 3 {
		return
	}
	s.inString, s.hashes = buf[0] != 0, buf[1]
	n := 3 + int(buf[2])
	s.quotes = append(s.quotes, buf[3:n]...)
	for ; n+2 <= len(buf); n += 2 {
		s.indents = append(s.indents, binary.LittleEndian.Uint16(buf[n:]))
	}
}

func (s *kotoScanner) scan(l *lexer, valid []bool) (int, bool) {
	l.markEnd()
	kotoSkipSpace(l)
	next := byte(l.next()) // cut short in C too
	atEnd := s.inString && len(s.quotes) > 0 && next == s.quotes[len(s.quotes)-1]

	switch {
	case valid[kotoRawStringStart] && !s.inString && next == 'r':
		l.advance()
		hashes := byte(0)
		for l.next() == '#' {
			if hashes == 255 {
				return 0, false
			}
			hashes++
			l.advance()
		}
		next = byte(l.next())
		if next != '"' && next != '\'' {
			return 0, false
		}
		l.advance()
		s.quotes = append(s.quotes, next)
		s.inString = true
		s.hashes = hashes
		l.markEnd()
		return kotoRawStringStart, true
	case valid[kotoRawStringEnd] && atEnd:
		l.advance()
		hashes := byte(0)
		for l.next() == '#' && hashes < 255 {
			hashes++
			l.advance()
		}
		if hashes != s.hashes {
			return 0, false
		}
		s.quotes = s.quotes[:len(s.quotes)-1]
		s.inString = false
		s.hashes = 0
		l.markEnd()
		return kotoRawStringEnd, true
	case valid[kotoStringStart] && !s.inString && (next == '"' || next == '\''):
		l.advance()
		l.markEnd()
		s.inString = true
		s.quotes = append(s.quotes, next)
		return kotoStringStart, true
	case valid[kotoStringEnd] && atEnd:
		l.advance()
		l.markEnd()
		s.quotes = s.quotes[:len(s.quotes)-1]
		s.inString = false
		return kotoStringEnd, true
	case valid[kotoInterpolationStart]:
		s.inString = false
		return kotoInterpolationStart, true
	case valid[kotoInterpolationEnd] && next == '}':
		s.inString = true
		return kotoInterpolationEnd, true
	}

	if valid[kotoComment] && !s.inString && next == '#' {
		kotoAdvanceComment(l)
		l.markEnd()
		return kotoComment, true
	}

	hasNewline := false
	for l.next() == '\r' {
		l.skip()
	}
	if l.next() == '\n' {
		hasNewline = true
		for l.next() == '\n' || l.next() == '\r' {
			l.skip()
		}
		kotoSkipSpace(l)
	}
	column, indent, eof := uint16(l.column()), uint16(0), l.eof()
	if n := len(s.indents); n > 0 {
		indent = s.indents[n-1]
	}
	l.markEnd()

	// An expression goes on if the next line is indented and starts with an
	// operator. Which token it is tells the precedence of that.
	if hasNewline && column > indent {
		if token := kotoContinuation(l.next()); token >= 0 && valid[token] {
			return token, true
		}
	}
	if valid[kotoIndent] && hasNewline && column > indent {
		s.indents = append(s.indents, column)
		return kotoIndent, true
	}
	if valid[kotoDedent] && len(s.indents) > 0 && (eof || column < indent) {
		s.indents = s.indents[:len(s.indents)-1]
		return kotoDedent, true
	}
	return kotoNewline, valid[kotoNewline] && hasNewline
}

// kotoContinuation returns the token for a line that starts with c, or -1.
func kotoContinuation(c rune) int {
	switch c {
	case '-', '+':
		return kotoContinuationAdd
	case '*', '/', '%':
		return kotoContinuationMultiply
	case '^':
		return kotoContinuationPower
	case '!', '=', '>', '<':
		return kotoContinuationComparison
	}
	return -1
}

func kotoSkipSpace(l *lexer) {
	for l.next() == ' ' || l.next() == '\t' {
		l.skip()
	}
}

// kotoAdvanceComment reads a comment, from # to the end of the line or from #-
// to -#.
func kotoAdvanceComment(l *lexer) {
	l.advance()
	if l.next() != '-' {
		for !l.eof() && l.next() != '\n' {
			l.advance()
		}
		return
	}
	l.advance()
	for l.next() != 0 {
		dash := l.next() == '-'
		l.advance()
		if dash && l.next() == '#' {
			l.advance()
			return
		}
	}
}
