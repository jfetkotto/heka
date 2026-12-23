// The scanner of cython, a port of src/scanner.c of https://github.com/b0o/tree-sitter-cython.
// Copyright (c) 2023 Amaan Qureshi <amaanq12@gmail.com>, MIT License.

package scanners

func init() {
	known["cython"] = func() scanner {
		return &cythonScanner{pythonScanner{prefixes: map[rune]pythonDelimiter{'f': pythonFormat, 'r': pythonRaw, 'b': pythonBytes, 'c': 0, 'u': 0}}}
	}
}

type cythonScanner struct{ pythonScanner }

func (s *cythonScanner) save(buf []byte) int {
	buf[0] = 0
	if s.insideFormat {
		buf[0] = 1
	}
	delimiters := s.delimiters[:min(len(s.delimiters), 255)]
	buf[1] = byte(len(delimiters))
	n := 2
	for _, d := range delimiters {
		buf[n] = byte(d)
		n++
	}
	for _, indent := range s.indents[min(1, len(s.indents)):] {
		if n == len(buf) {
			break
		}
		buf[n] = byte(indent) // cut short in C too
		n++
	}
	return n
}

func (s *cythonScanner) load(buf []byte) {
	s.clear()
	if len(buf) < 2 {
		return
	}
	s.insideFormat = buf[0] != 0
	n := 2 + int(buf[1])
	for _, d := range buf[2:n] {
		s.delimiters = append(s.delimiters, pythonDelimiter(d))
	}
	for _, indent := range buf[n:] {
		s.indents = append(s.indents, uint16(indent))
	}
}

func (s *cythonScanner) scan(l *lexer, valid []bool) (int, bool) {
	return s.scanWith(l, valid, false, nil)
}
