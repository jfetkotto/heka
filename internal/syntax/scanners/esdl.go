// The scanner of esdl, a port of src/scanner.c of https://github.com/hongquan/tree-sitter-esdl.
// Copyright (c) 2022 Jaden Giordano, Copyright (c) 2022 Matouš Dzivjak, MIT License.

package scanners

func init() { known["esdl"] = func() scanner { return &esdlScanner{} } }

const esdlEdgeqlChars = 0

// esdlScanner finds the text of a query up to the parenthesis that closes it.
type esdlScanner struct{ stateless }

func (*esdlScanner) scan(l *lexer, valid []bool) (int, bool) {
	if !valid[esdlEdgeqlChars] {
		return 0, false
	}
	nested := 0
	// In C hasContent has no value at first, which can only be meant as false.
	for hasContent := false; ; hasContent = true {
		l.markEnd()
		switch l.next() {
		case '(':
			nested++
			l.advance()
		case ')':
			if nested == 0 {
				return esdlEdgeqlChars, hasContent
			}
			nested--
			l.advance()
		case '\\':
			return esdlEdgeqlChars, hasContent
		case 0:
			return 0, false
		default:
			l.advance()
		}
	}
}
