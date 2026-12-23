// The scanner of spicedb, a port of src/scanner.c of
// https://github.com/jzelinskie/tree-sitter-spicedb.
// Copyright (c) 2023 Jimmy Zelinskie, Copyright (c) 2014 Max Brunsfeld, MIT License.

package scanners

import "slices"

func init() { known["spicedb"] = func() scanner { return &spicedbScanner{} } }

const (
	spicedbIdent = iota
	spicedbUseSelf
	spicedbUseExpiration
	spicedbUsePartial
	spicedbUseImport
	spicedbUseTypechecking
	spicedbDefinition
	spicedbCaveat
	spicedbSelf
	spicedbExpiration
	spicedbAnd
	spicedbNil
	spicedbPartial
	spicedbImport
	spicedbEllipsis
	spicedbPipe
	spicedbSemicolon
	spicedbNewline
	spicedbErrorSentinel
)

// spicedbScanner knows which words the text has made keywords with "use", and
// where it is.
type spicedbScanner struct {
	self, expiration, partial, imports bool
	defined                            bool // a definition or caveat was seen
	typechecking                       bool
	ellipsis                           bool // the last token was an ellipsis
}

// flags are the parts of the state, in the order in which they are saved.
func (s *spicedbScanner) flags() [7]*bool {
	return [...]*bool{&s.self, &s.expiration, &s.partial, &s.imports, &s.defined, &s.typechecking, &s.ellipsis}
}

func (s *spicedbScanner) save(buf []byte) int {
	buf[0] = 0
	for i, f := range s.flags() {
		if *f {
			buf[0] |= 1 << i
		}
	}
	return 1
}

func (s *spicedbScanner) load(buf []byte) {
	for i, f := range s.flags() {
		*f = len(buf) > 0 && buf[0]&(1<<i) != 0
	}
}

// spicedbWord reads a word, the characters of which are those that Go has in
// names. It returns "" for one that is no keyword, as it is not ASCII or has
// size characters or more.
func spicedbWord(l *lexer, size int) (word string, ok bool) {
	var text []byte
	ascii := true
	for c := l.next(); c == '_' || isAlnum(c); c = l.next() {
		ok = true
		if c >= 0x80 || len(text)+1 >= size {
			ascii = false
		} else if ascii {
			text = append(text, byte(c))
		}
		l.advance()
	}
	if ok {
		l.markEnd()
	}
	if !ascii {
		return "", ok
	}
	return string(text), ok
}

func (s *spicedbScanner) scan(l *lexer, valid []bool) (int, bool) {
	for l.next() == ' ' || l.next() == '\t' {
		l.skip()
	}
	if valid[spicedbErrorSentinel] {
		// With these the parser finds its way again.
		word, _ := spicedbWord(l, 16)
		switch word {
		case "definition":
			s.defined = true
			return spicedbDefinition, true
		case "caveat":
			s.defined = true
			return spicedbCaveat, true
		}
		return spicedbAnd, s.expiration && word == "and"
	}

	if c := l.next(); c == '\r' || c == '\n' {
		if !valid[spicedbNewline] || s.ellipsis {
			return 0, false
		}
		l.advance()
		if c == '\r' && l.next() == '\n' {
			l.advance()
		}
		return spicedbNewline, true
	}
	if valid[spicedbPipe] && l.next() == '|' {
		l.advance()
		s.ellipsis = false
		return spicedbPipe, true
	}
	if valid[spicedbSemicolon] && l.next() == ';' {
		l.advance()
		s.ellipsis = false
		return spicedbSemicolon, true
	}
	if valid[spicedbEllipsis] && l.next() == '.' {
		for range 3 {
			if l.next() != '.' {
				return 0, false
			}
			l.advance()
		}
		s.ellipsis = true
		return spicedbEllipsis, true
	}
	if !slices.Contains(valid[spicedbIdent:spicedbEllipsis], true) {
		return 0, false
	}

	word, ok := spicedbWord(l, 16)
	if !ok {
		return 0, false
	}
	s.ellipsis = false
	// flagged is for words that are keywords once there was a "use" of them.
	flagged := func(on *bool, use, keyword int) (int, bool) {
		if valid[use] {
			if s.defined {
				return 0, false
			}
			*on = true
			return use, true
		}
		if *on {
			return keyword, valid[keyword]
		}
		return spicedbIdent, valid[spicedbIdent]
	}
	switch word {
	case "definition", "caveat":
		token := spicedbDefinition
		if word == "caveat" {
			token = spicedbCaveat
		}
		if !valid[token] {
			return 0, false
		}
		s.defined = true
		return token, true
	case "self":
		return flagged(&s.self, spicedbUseSelf, spicedbSelf)
	case "expiration":
		return flagged(&s.expiration, spicedbUseExpiration, spicedbExpiration)
	case "partial":
		return flagged(&s.partial, spicedbUsePartial, spicedbPartial)
	case "import":
		return flagged(&s.imports, spicedbUseImport, spicedbImport)
	case "and":
		if s.expiration {
			return spicedbAnd, valid[spicedbAnd]
		}
	case "nil":
		return spicedbNil, valid[spicedbNil]
	case "typechecking":
		if valid[spicedbUseTypechecking] {
			if s.defined {
				return 0, false
			}
			s.typechecking = true
			return spicedbUseTypechecking, true
		}
		if s.typechecking {
			return 0, false
		}
	case "relation", "permission", "with":
		return 0, false
	}
	return spicedbIdent, valid[spicedbIdent]
}
