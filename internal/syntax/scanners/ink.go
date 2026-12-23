// The scanner of ink, a port of src/scanner.c of https://github.com/wldmr/tree-sitter-ink.
// Mozilla Public License 2.0. Its LICENSE names no holder of the copyright; its author is wldmr.

package scanners

func init() { known["ink"] = func() scanner { return &inkScanner{} } }

const (
	inkEndOfLine = iota
	inkKnotBlockStart
	inkKnotBlockEnd
	inkStitchBlockStart
	inkStitchBlockEnd
	inkChoiceBlockStart
	inkChoiceBlockEnd
	inkGatherBlockStart
	inkGatherBlockEnd
	inkChoiceMark
	inkGatherMark
	inkError
)

// inkBlock is a kind of block.
type inkBlock byte

const (
	inkNone inkBlock = iota
	inkContent
	inkChoice
	inkGather
	inkStitch
	inkKnot
)

// The levels of blocks. Those of choices and gathers are inkLevelFlow and how
// many marks they have. Outside of all blocks it is 0.
const (
	inkLevelKnot byte = iota + 1
	inkLevelStitch
	inkLevelFlow
	inkLevelMax byte = 255
)

type inkScanner struct {
	marks  byte     // how many marks of a choice or gather are still to come
	kind   inkBlock // what those marks are of
	blocks []byte   // the levels of the blocks that are open
}

func (s *inkScanner) save(buf []byte) int {
	buf[0] = s.marks
	buf[1] = byte(s.kind)
	return 2 + copy(buf[2:], s.blocks)
}

func (s *inkScanner) load(buf []byte) {
	*s = inkScanner{blocks: s.blocks[:0]}
	if len(buf) >= 2 {
		s.marks = buf[0]
		s.kind = inkBlock(buf[1])
		s.blocks = append(s.blocks, buf[2:]...)
	}
}

// level returns that of the innermost block.
func (s *inkScanner) level() byte {
	if len(s.blocks) == 0 {
		return 0
	}
	return s.blocks[len(s.blocks)-1]
}

// end closes the innermost block with the first of the tokens for it that is
// valid.
func (s *inkScanner) end(valid []bool) (int, bool) {
	for _, token := range []int{inkChoiceBlockEnd, inkGatherBlockEnd, inkStitchBlockEnd, inkKnotBlockEnd} {
		if valid[token] {
			if len(s.blocks) > 0 {
				s.blocks = s.blocks[:len(s.blocks)-1]
			}
			return token, true
		}
	}
	return 0, false
}

// inkSkipChar skips c if it is here.
func inkSkipChar(l *lexer, c rune) bool {
	if l.next() != c {
		return false
	}
	l.skip()
	return true
}

// inkSkipSpace skips blanks and line breaks.
func inkSkipSpace(l *lexer) {
	for l.next() <= ' ' && !l.eof() {
		l.skip()
	}
}

// inkSkipBlanks skips blanks, and reports whether a line break follows.
func inkSkipBlanks(l *lexer) bool {
	for l.next() <= ' ' && l.next() != '\n' && !l.eof() {
		l.skip()
	}
	return l.next() == '\n'
}

// inkComment skips a comment, without the line break after it, and reports
// whether there was one. It can be ended by the end of the text.
func inkComment(l *lexer) bool {
	if !inkSkipChar(l, '/') {
		return false
	}
	line := inkSkipChar(l, '/')
	if !line && !inkSkipChar(l, '*') {
		return false
	}
	for !l.eof() {
		if line && l.next() == '\n' {
			return true
		}
		if !line && inkSkipChar(l, '*') && inkSkipChar(l, '/') {
			return true
		}
		l.skip()
	}
	return true
}

// inkBlockStart looks at what kind of block could start here, and its level.
// It takes a condition in a conditional block for a gather, so whether one can
// be here has to be asked too.
func inkBlockStart(l *lexer) (inkBlock, byte) {
	if l.eof() {
		return inkNone, 0
	}
	if inkSkipChar(l, '=') {
		if inkSkipChar(l, '=') {
			return inkKnot, inkLevelKnot
		}
		return inkStitch, inkLevelStitch
	}

	marks := byte(0)
	c := l.next()
	first := rune(0)
	for (c == '*' || c == '+' || c == '-') && marks < inkLevelMax-inkLevelFlow { // in C it can overflow
		l.skip()
		if c == '-' && l.next() == '>' {
			break // a divert
		}
		if first == 0 {
			first = c
		} else if c != first {
			break
		}
		marks++
		inkSkipBlanks(l) // marks are all in one line
		inkComment(l)
		inkSkipBlanks(l)
		c = l.next()
	}

	// The end of the block that all this is in.
	if c == '}' {
		return inkNone, 0
	}

	level := inkLevelFlow + marks
	switch first {
	case '-':
		return inkGather, level
	case '*', '+':
		return inkChoice, level
	}
	return inkContent, level
}

// mark reads one of the marks that are still to come.
func (s *inkScanner) mark(l *lexer) (int, bool) {
	inkSkipSpace(l)
	c := l.next()
	var token int
	switch {
	case s.kind == inkChoice && (c == '*' || c == '+'):
		token = inkChoiceMark
	case s.kind == inkGather && c == '-':
		token = inkGatherMark
	default:
		return 0, false
	}
	l.advance()
	s.marks--
	return token, true
}

func (s *inkScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[inkError] {
		return 0, false
	}
	if valid[inkEndOfLine] && (inkSkipBlanks(l) || l.eof()) {
		return inkEndOfLine, true
	}
	if s.marks > 0 {
		return s.mark(l)
	}

	boundary := false
	for _, ok := range valid[inkKnotBlockStart : inkGatherBlockEnd+1] {
		boundary = boundary || ok
	}
	if !boundary {
		return 0, false
	}

	inkSkipSpace(l)
	l.markEnd()
	for inkComment(l) {
		inkSkipSpace(l)
	}
	kind, level := inkBlockStart(l)
	if kind == inkContent {
		return 0, false
	}
	if kind == inkNone || level <= s.level() {
		return s.end(valid)
	}

	s.kind = kind
	s.marks = 0
	if level >= inkLevelFlow {
		s.marks = level - inkLevelFlow
	}
	var token int
	switch kind {
	case inkChoice:
		token = inkChoiceBlockStart
	case inkGather:
		token = inkGatherBlockStart
	case inkKnot:
		token = inkKnotBlockStart
	case inkStitch:
		token = inkStitchBlockStart
	}
	if !valid[token] {
		return 0, false
	}
	s.blocks = append(s.blocks, level)
	return token, true
}
