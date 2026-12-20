// The scanner of picat, a port of src/scanner.c of https://github.com/dlr-ft/tree-sitter-picat.
// Copyright (c) 2026 DLR Institute of Flight Systems, MIT License.

package scanners

func init() { known["picat"] = func() scanner { return &picatScanner{} } }

const (
	picatEOR = iota
	picatErrorSentinel
)

// picatScanner finds the full stop that ends a rule.
type picatScanner struct{ stateless }

func (*picatScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[picatErrorSentinel] {
		return 0, false
	}
	if valid[picatEOR] && l.next() == '.' {
		l.advance()
		if l.eof() {
			return picatEOR, true
		}
		if l.next() == ' ' || l.next() == '\n' || l.next() == '\r' {
			l.skip()
			return picatEOR, true
		}
	}
	return 0, false
}
