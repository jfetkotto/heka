// The scanner of esdl, a port of src/scanner.c of https://github.com/hongquan/tree-sitter-esdl.
// Copyright (c) 2022 Jaden Giordano, Copyright (c) 2022 Matouš Dzivjak, MIT License.

package scanners

func init() { known["esdl"] = func() scanner { return &esdlScanner{} } }

const esdlEdgeqlChars = 0

// esdlScanner finds the text of a query up to the parenthesis that closes it.
type esdlScanner struct {
	stateless
	// C reads on to the end of the text after each := that is in no parentheses, which takes the
	// square of its length. The first time it is read here, this keeps how many characters there are
	// at most from a parenthesis to the one that closes it, as nothing after that place has to look
	// further. It is about the text and not a state, and there is a scanner for each time it is parsed.
	read    bool
	longest int
	open    []int // where those are that are not closed, only for scan
}

func (s *esdlScanner) scan(l *lexer, valid []bool) (int, bool) {
	if !valid[esdlEdgeqlChars] {
		return 0, false
	}
	longest := 0
	s.open = s.open[:0]
	// Whether there is any content has no value at first in C, which can only be meant as false.
	for at := 0; !s.read || at < s.longest; at++ {
		l.markEnd()
		switch l.next() {
		case '(':
			s.open = append(s.open, at)
			l.advance()
		case ')':
			last := len(s.open) - 1
			if last < 0 {
				return esdlEdgeqlChars, at > 0
			}
			longest = max(longest, at-s.open[last])
			s.open = s.open[:last]
			l.advance()
		case '\\':
			return esdlEdgeqlChars, at > 0
		case 0:
			if l.eof() && !s.read {
				s.read, s.longest = true, longest
			}
			return 0, false
		default:
			l.advance()
		}
	}
	return 0, false
}
