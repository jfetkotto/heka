// The scanner of snakemake, a port of src/scanner.c of https://github.com/osthomas/tree-sitter-snakemake.
// Copyright (c) 2016 Max Brunsfeld, Copyright (c) 2023 Oliver Thomas, MIT License.

package scanners

import "encoding/binary"

func init() {
	known["snakemake"] = func() scanner {
		return &snakemakeScanner{pythonScanner: pythonScanner{prefixes: map[rune]pythonDelimiter{'f': pythonFormat, 't': pythonFormat, 'r': pythonRaw, 'b': pythonBytes, 'u': 0}}}
	}
}

// The tokens that are not in Python.
const (
	snakemakeAllowWildcardDef = pythonExcept + 1 + iota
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

type snakemakeScanner struct {
	pythonScanner
	wildcard byte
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
	s.clear()
	s.wildcard = snakemakeNoWildcard
	if len(buf) < 3 {
		return
	}
	s.wildcard, s.insideFormat = buf[0], buf[1] != 0
	n := 3 + int(buf[2])
	for _, d := range buf[3:n] {
		s.delimiters = append(s.delimiters, pythonDelimiter(d))
	}
	for ; n+2 <= len(buf); n += 2 {
		s.indents = append(s.indents, binary.LittleEndian.Uint16(buf[n:]))
	}
}

func (s *snakemakeScanner) scan(l *lexer, valid []bool) (int, bool) {
	recovery := pythonRecovers(valid)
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

	var brace func(hasContent bool) int
	switch s.wildcard {
	case snakemakeInterpolation:
		brace = func(bool) int { return snakemakeScanInterpolation(l) }
	case snakemakeDefinition:
		brace = func(hasContent bool) int { return snakemakeScanDefinition(l, hasContent) }
	}
	// The parameters of a directive are as if they were in brackets.
	return s.scanWith(l, valid, valid[snakemakeInDirectiveParameters], brace)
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
	return pythonStringContent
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
		return pythonStringContent
	}
	if l.next() == '}' {
		l.markEnd()
		l.advance()
		return pythonStringContent
	}
	l.advance()
	return snakemakeWildcardDefOpen
}
