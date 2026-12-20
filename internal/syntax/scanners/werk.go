// The scanner of werk, a port of src/scanner.c of https://github.com/little-bonsai/tree-sitter-werk.
// Copyright (c) 2025 little bonsai, MIT License.

package scanners

func init() { known["werk"] = func() scanner { return werkScanner{} } }

// werkTerminator is the only external: the end of a statement.
const werkTerminator = 0

// werkScanner has no state: the one that C saves has nothing in it.
type werkScanner struct{ stateless }

func (werkScanner) scan(l *lexer, valid []bool) (int, bool) {
	for l.next() == ' ' || l.next() == '\t' || l.next() == '\r' {
		l.skip()
	}
	if !valid[werkTerminator] {
		return 0, false
	}
	if l.next() == '\n' {
		l.advance()
		l.markEnd()
		for !l.eof() {
			switch l.next() {
			case '\n', ' ', '\r', '\t':
				l.advance()
				continue
			case '|':
				return 0, false
			}
			return werkTerminator, true
		}
	}
	if l.next() == ';' {
		l.advance()
		l.markEnd()
		return werkTerminator, true
	}
	return werkTerminator, l.eof()
}
