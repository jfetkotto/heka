// The scanner of roc, a port of src/scanner.c of https://github.com/faldor20/tree-sitter-roc.
// Copyright (c) 2024 Eli Dowling. MIT License.

package scanners

func init() { known["roc"] = func() scanner { return &rocScanner{[]uint16{0}} } }

const (
	rocNewline = iota
	rocEndNewline
	rocIndent
	rocDedent
	_ // comment
	_ // close bracket
	_ // close paren
	_ // close brace
	rocExcept
	rocElseIfStart
	rocRecordFunctionParamComma
	rocTightBinaryMinus
)

// rocScanner has the indents of the open blocks, outermost first. The C also
// has a state for strings, which nothing sets.
type rocScanner struct{ indents []uint16 }

// rocIdent reports whether c can continue a name.
func rocIdent(c rune) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || isDigit(c) || c == '_'
}

// rocWord reads a word, and reports whether it is there and ends there.
func rocWord(l *lexer, word string) bool {
	for _, c := range word {
		if l.next() != c {
			return false
		}
		l.advance()
	}
	return !rocIdent(l.next())
}

func (s *rocScanner) scan(l *lexer, valid []bool) (int, bool) {
	errorRecovery := valid[rocIndent]

	l.markEnd()

	if valid[rocElseIfStart] && l.next() == 'e' {
		if !rocWord(l, "else") {
			return 0, false
		}
		separated := false
		for l.next() == ' ' || l.next() == '\t' || l.next() == '\r' || l.next() == '\n' {
			separated = true
			l.skip()
		}
		if !separated || !rocWord(l, "if") {
			return 0, false
		}
		l.markEnd()
		return rocElseIfStart, true
	}

	// Both the fields of records and the parameters of functions have commas
	// between them. This one is for a function if an arrow comes after it.
	if valid[rocRecordFunctionParamComma] && l.next() == ',' {
		l.advance()
		l.markEnd()
		return rocRecordFunctionParamComma, rocArrowFollows(l)
	}

	// A minus between a value and a digit, as in value-1, subtracts.
	if !errorRecovery && valid[rocTightBinaryMinus] && l.next() == '-' {
		l.advance()
		if isDigit(l.next()) {
			l.markEnd()
			return rocTightBinaryMinus, true
		}
		return 0, false
	}

	if (valid[rocTightBinaryMinus] || valid[rocElseIfStart] || valid[rocRecordFunctionParamComma]) &&
		!valid[rocNewline] && !valid[rocEndNewline] && !valid[rocIndent] &&
		!valid[rocDedent] && !valid[rocExcept] {
		return 0, false
	}

	foundEndOfLine := false
	indent := uint32(0)
	firstCommentIndent := int32(-1)
space:
	for {
		if valid[rocDedent] && l.next() == ')' {
			l.skip()
		}
		switch {
		case l.next() == '\n':
			foundEndOfLine = true
			indent = 0
			l.skip()
		case l.next() == ' ':
			indent++
			l.skip()
		case l.next() == '\r' || l.next() == '\f':
			indent = 0
			l.skip()
		case l.next() == '\t':
			indent += 8
			l.skip()
		case l.next() == '#' && (valid[rocIndent] || valid[rocDedent] || valid[rocNewline] || valid[rocExcept]):
			// A comment after an expression neither indents nor dedents.
			if !foundEndOfLine {
				return 0, false
			}
			if firstCommentIndent == -1 {
				firstCommentIndent = int32(indent)
			}
			for l.next() != 0 && l.next() != '\n' {
				l.skip()
			}
			l.skip()
			indent = 0
		case l.eof():
			indent = 0
			foundEndOfLine = true
			break space
		default:
			break space
		}
	}

	if foundEndOfLine {
		if len(s.indents) > 0 {
			current := uint32(s.indents[len(s.indents)-1])
			if valid[rocIndent] && indent > current {
				s.indents = append(s.indents, uint16(indent))
				return rocIndent, true
			}
			// Comments with the indent of the block are still in it.
			if (valid[rocDedent] || !valid[rocNewline]) && indent < current &&
				firstCommentIndent < int32(current) {
				s.indents = s.indents[:len(s.indents)-1]
				return rocDedent, true
			}
			// Without an indent after it, this ends a declaration.
			if valid[rocEndNewline] && indent <= current {
				return rocEndNewline, true
			}
		}
		if valid[rocNewline] && !errorRecovery {
			return rocNewline, true
		}
	}

	return 0, false
}

// rocArrowFollows reports whether there is an arrow before the end of the
// brackets that this is in, and no colon before that.
func rocArrowFollows(l *lexer) bool {
	depth := 0
	for !l.eof() {
		switch c := l.next(); {
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			if depth == 0 {
				return false
			}
			depth--
		case depth == 0 && c == ':':
			return false
		case depth == 0 && (c == '-' || c == '='):
			l.skip()
			if l.next() == '>' {
				return true
			}
			continue
		case c == '#':
			for l.next() != 0 && l.next() != '\n' {
				l.skip()
			}
			continue
		}
		l.skip()
	}
	return false
}

func (s *rocScanner) save(buf []byte) int {
	size := 0
	for i := 1; i < len(s.indents) && size < len(buf); i++ {
		buf[size] = byte(s.indents[i])
		size++
	}
	return size
}

func (s *rocScanner) load(buf []byte) {
	s.indents = append(s.indents[:0], 0)
	for _, b := range buf {
		s.indents = append(s.indents, uint16(b))
	}
}
