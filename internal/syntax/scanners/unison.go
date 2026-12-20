// The scanner of unison, a port of src/scanner.c, and the files it includes, of https://github.com/kylegoetz/tree-sitter-unison.
// Copyright (c) 2023 kylegoetz. MIT License.

package scanners

import (
	"encoding/binary"
	"slices"
)

func init() { known["unison"] = func() scanner { return &unisonScanner{} } }

const (
	unisonSemicolon = iota
	unisonStart
	unisonEnd
	unisonCommaEnd
	unisonDot
	unisonWhere
	_ // varsym
	unisonComment
	unisonFold
	_ // comma
	unisonIn
	_ // indent
	unisonEmpty
	unisonSymop
	_ // prefix symop
	unisonWatch
	_ // start before arrow
	unisonOctothorpe
	unisonDocBlock
	unisonGuardLayoutStart
	_ // destructure start
	unisonTextLiteral
	unisonFail
)

// unisonScanner has the indents of the open layouts, outermost first.
type unisonScanner struct{ indents []uint16 }

// unisonResult is what a step of a scan comes to. The steps after it are only
// for when it is not finished.
type unisonResult struct {
	sym      int
	finished bool
}

var (
	unisonCont   = unisonResult{unisonFail, false}
	unisonFailed = unisonResult{unisonFail, true}
)

func unisonFinish(sym int) unisonResult { return unisonResult{sym, true} }

func unisonIsNewline(c rune) bool { return c == '\n' || c == '\r' || c == '\f' }

func unisonIsSpace(c rune) bool { return c == ' ' || '\t' <= c && c <= '\r' }

func unisonIsAlnum(c rune) bool {
	return isDigit(c) || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// unisonSymbolic reports whether c can be in an operator.
func unisonSymbolic(c rune) bool {
	switch c {
	case '$', '%', '^', '&', '*', '-', '=', '+', '<', '>', '.', '~', '\\', '/', ':', '!', '|':
		return true
	}
	return false
}

func (s *unisonScanner) scan(l *lexer, valid []bool) (int, bool) {
	if !slices.Contains(valid, false) { // recovering from an error
		return 0, false
	}
	u := &unisonScan{l, valid, s}
	res := u.init()
	if !res.finished {
		res = u.main()
	}
	return res.sym, res.finished && res.sym != unisonFail
}

func (s *unisonScanner) save(buf []byte) int {
	if 4*len(s.indents) > len(buf) {
		return 0
	}
	for i, indent := range s.indents {
		binary.LittleEndian.PutUint32(buf[4*i:], uint32(indent))
	}
	return 4 * len(s.indents)
}

func (s *unisonScanner) load(buf []byte) {
	s.indents = s.indents[:0]
	for ; len(buf) >= 4; buf = buf[4:] {
		s.indents = append(s.indents, uint16(binary.LittleEndian.Uint32(buf)))
	}
}

// unisonScan is one scan.
type unisonScan struct {
	*lexer
	valid []bool
	state *unisonScanner
}

// countIndent skips space, and returns the indent of the line that it ends in.
func (u *unisonScan) countIndent() uint32 {
	indent := uint32(0)
	for {
		switch u.next() {
		case '\n', '\r', '\f':
			indent = 0
		case ' ':
			indent++
		case '\t':
			indent += 8
		default:
			return indent
		}
		u.skip()
	}
}

// seq reads text, as much of it as is there, and reports whether all is.
func (u *unisonScan) seq(text string) bool {
	for _, c := range text {
		if u.next() != c {
			return false
		}
		u.advance()
	}
	return true
}

// token is seq for a word that has to end there.
func (u *unisonScan) token(word string) bool {
	if !u.seq(word) {
		return false
	}
	switch u.next() {
	case 0, ' ', '\n', '(', ')', '[', ']':
		return true
	}
	return false
}

// toLineEnd reads the rest of the line.
func (u *unisonScan) toLineEnd() {
	for !u.eof() && !unisonIsNewline(u.next()) {
		u.advance()
	}
}

// back returns the indent of the innermost layout, if there is one.
func (u *unisonScan) back() (indent uint32, ok bool) {
	if n := len(u.state.indents); n > 0 {
		return uint32(u.state.indents[n-1]), true
	}
	return 0, false
}

func (u *unisonScan) sameIndent(indent uint32) bool {
	back, _ := u.back()
	return indent == back
}

func (u *unisonScan) smallerIndent(indent uint32) bool {
	back, ok := u.back()
	return ok && indent < back
}

func (u *unisonScan) indentLessEq(indent uint32) bool {
	back, ok := u.back()
	return ok && indent <= back
}

func (u *unisonScan) push(indent int) {
	u.state.indents = append(u.state.indents, uint16(indent))
}

func (u *unisonScan) pop() {
	if n := len(u.state.indents); n > 0 {
		u.state.indents = u.state.indents[:n-1]
	}
}

func (u *unisonScan) finishIfValid(sym int) unisonResult {
	if u.valid[sym] {
		return unisonFinish(sym)
	}
	return unisonCont
}

func (u *unisonScan) layoutEnd() unisonResult {
	if u.valid[unisonEnd] {
		u.pop()
		return unisonFinish(unisonEnd)
	}
	return unisonCont
}

// layoutEndOrFail is layoutEnd for where nothing else can be.
func (u *unisonScan) layoutEndOrFail() unisonResult {
	if res := u.layoutEnd(); res.finished {
		return res
	}
	return unisonFailed
}

// atEOF is for the end of the text, which ends every layout.
func (u *unisonScan) atEOF() unisonResult {
	if !u.eof() {
		return unisonCont
	}
	if u.valid[unisonEmpty] {
		return unisonFinish(unisonEmpty)
	}
	if res := u.layoutEnd(); res.finished {
		return res
	}
	if u.valid[unisonSemicolon] {
		return unisonFinish(unisonSemicolon)
	}
	return unisonFailed
}

// hash finds the cyclic part of a hash and its cid, as in #prefix.cyclic#cid.
func (u *unisonScan) hash() unisonResult {
	for _, part := range []struct {
		sym   int
		start rune
	}{{unisonOctothorpe, '#'}, {unisonDot, '.'}} {
		if u.valid[part.sym] && u.next() == part.start {
			u.advance()
			found := false
			for unisonIsAlnum(u.next()) {
				found = true
				u.advance()
			}
			if !found {
				return unisonFailed
			}
			u.markEnd()
			return unisonFinish(part.sym)
		}
	}
	return unisonCont
}

// fold finds a fold, which is all from --- on, or a line comment.
func (u *unisonScan) fold() unisonResult {
	if !u.seq("--") {
		return unisonCont
	}
	if u.next() == '-' {
		for !u.eof() {
			u.advance()
		}
		u.markEnd()
		return unisonFinish(unisonFold)
	}
	u.toLineEnd()
	u.markEnd()
	return unisonFinish(unisonComment)
}

// whereOrWith finds a where, or a with that ends a layout.
func (u *unisonScan) whereOrWith() unisonResult {
	if u.next() == 'w' {
		u.advance()
		if u.token("here") {
			if u.valid[unisonWhere] {
				u.markEnd()
				return unisonFinish(unisonWhere)
			}
		} else if u.valid[unisonEnd] && u.token("ith") {
			return u.layoutEnd()
		}
	}
	return unisonCont
}

// in finds an in, which ends the layout of a let.
func (u *unisonScan) in() unisonResult {
	if u.valid[unisonIn] && u.token("in") {
		u.markEnd()
		u.pop()
		return unisonFinish(unisonIn)
	}
	return unisonCont
}

// inlineComment reads the rest of a line comment.
func (u *unisonScan) inlineComment() unisonResult {
	for u.next() != 0 && !unisonIsNewline(u.next()) {
		u.advance()
	}
	u.markEnd()
	return unisonFinish(unisonComment)
}

// operator finds an operator, or a > that starts a watch. The tables see to
// those that are part of the language, such as =, | and &&, so it fails there.
func (u *unisonScan) operator() unisonResult {
	if u.eof() {
		return unisonCont
	}

	if u.column() == 0 && u.next() == '>' {
		u.advance()
		if !unisonSymbolic(u.next()) {
			u.markEnd()
			return u.finishIfValid(unisonWatch)
		}
	}

	if !unisonSymbolic(u.next()) {
		return unisonFailed
	}
	if u.next() == '=' {
		u.advance()
		if !unisonSymbolic(u.next()) {
			return unisonFailed
		}
	}
	if u.next() == '!' {
		u.advance()
		if !unisonSymbolic(u.next()) {
			return unisonFailed
		}
	}

	// How many & or | there are, or other if there is anything else.
	const other = 255
	ands, ors := 0, 0
	reserved := func() bool { return ors == 1 || ors == 2 || ands == 2 }
	previousWasColon := false
	first := true
	arrowHasBegun := false
	for !u.eof() {
		if arrowHasBegun && u.next() == '>' {
			return unisonFailed
		}
		if u.next() == '-' {
			if first {
				arrowHasBegun = true
			} else if arrowHasBegun {
				u.toLineEnd()
				u.markEnd()
				return unisonFinish(unisonComment)
			}
		}

		if !unisonSymbolic(u.next()) {
			// A colon alone is for a type.
			if previousWasColon || reserved() {
				return unisonFailed
			}
			if unisonIsSpace(u.next()) || u.next() == '#' {
				return u.finishIfValid(unisonSymop)
			}
			return unisonFailed
		}
		previousWasColon = false
		switch u.next() {
		case '|':
			if ors < 2 {
				ors++
			}
		case '&':
			if ands < 2 {
				ands++
			}
		default:
			previousWasColon = u.next() == ':'
			ors, ands = other, other
		}
		u.advance()
		u.markEnd()
		first = false
	}
	if reserved() {
		return unisonFailed
	}
	u.advance()
	u.markEnd()
	return u.finishIfValid(unisonSymop)
}

// postSign is for what comes after a plus or a minus.
func (u *unisonScan) postSign(minus bool) unisonResult {
	if unisonIsSpace(u.next()) || u.eof() || u.next() == ')' {
		u.markEnd()
		return u.finishIfValid(unisonSymop)
	}
	if u.next() == '-' && minus {
		u.toLineEnd()
		u.markEnd()
		return unisonFinish(unisonComment)
	}
	switch c := u.next(); {
	case c == '>':
		u.advance()
		if !unisonSymbolic(u.next()) {
			return unisonFailed
		}
		return u.operator()
	case c == '.':
		u.advance()
		if isDigit(u.next()) {
			return unisonFailed
		}
		return u.operator()
	case isDigit(c):
		return unisonFailed
	}
	if res := u.operator(); res.finished {
		return res
	}
	return unisonFailed
}

// minus finds a comment or a fold, where two minuses cannot be an operator.
func (u *unisonScan) minus() unisonResult {
	if u.next() != '-' {
		return unisonCont
	}
	u.advance()
	switch c := u.next(); {
	case isDigit(c):
		return unisonFailed
	case c == '.':
		return u.postSign(true)
	case c == '-':
		u.advance()
		if u.next() == '-' {
			for !u.eof() {
				u.advance()
			}
			u.markEnd()
			return u.finishIfValid(unisonFold)
		}
		return u.inlineComment()
	}
	return unisonCont
}

// docBlock reads the rest of a doc block, after its {{.
func (u *unisonScan) docBlock() unisonResult {
	if !u.valid[unisonDocBlock] {
		return unisonFailed
	}
	level := uint16(1)
	for !u.eof() && level > 0 {
		switch u.next() {
		case '{':
			u.advance()
			if u.next() == '{' {
				level++
			}
		case '}':
			u.advance()
			if u.next() == '}' {
				level--
			}
		}
		u.advance()
	}
	if level == 0 {
		u.markEnd()
		return unisonFinish(unisonDocBlock)
	}
	return unisonFailed
}

// multilineComment reads the rest of a comment, after its first brace, and
// those in it.
func (u *unisonScan) multilineComment() unisonResult {
	level := uint16(0)
	for {
		switch u.next() {
		case '{':
			u.advance()
			if u.next() == '-' {
				u.advance()
				level++
			}
		case '-':
			u.advance()
			if u.next() == '}' {
				u.advance()
				if level == 0 {
					u.markEnd()
					return unisonFinish(unisonComment)
				}
				level--
			}
		case 0:
			if res := u.atEOF(); res.finished {
				return res
			}
			return unisonFailed
		default:
			u.advance()
		}
	}
}

// comment finds a comment of any kind, a fold or a doc block.
func (u *unisonScan) comment() unisonResult {
	switch u.next() {
	case '-':
		if res := u.minus(); res.finished {
			return res
		}
		return unisonFailed
	case '{':
		u.advance()
		switch u.next() {
		case '{':
			u.advance()
			return u.docBlock()
		case '-':
			return u.multilineComment()
		}
		return unisonFailed
	}
	return unisonCont
}

func (u *unisonScan) closeLayoutInList() unisonResult {
	switch u.next() {
	case ']':
		return u.layoutEnd()
	case ',':
		return u.layoutEndOrFail()
	}
	return unisonCont
}

// textLiteral finds a string in any number of quotes.
func (u *unisonScan) textLiteral() unisonResult {
	if !u.valid[unisonTextLiteral] {
		return unisonCont
	}
	u.advance()
	quotes := 1
	for u.next() == '"' {
		quotes++
		u.advance()
	}
	switch quotes {
	case 1:
		return u.singleLineText()
	case 2: // an empty one
		u.markEnd()
		return unisonFinish(unisonTextLiteral)
	}
	closing := 0
	for !u.eof() && closing < quotes {
		if u.next() == '"' {
			closing++
		} else {
			closing = 0
		}
		u.advance()
	}
	if closing < quotes {
		return unisonFailed
	}
	u.markEnd()
	return unisonFinish(unisonTextLiteral)
}

// singleLineText reads the rest of a string in single quotes.
func (u *unisonScan) singleLineText() unisonResult {
	for !u.eof() && !unisonIsNewline(u.next()) {
		switch u.next() {
		case '\\':
			u.advance()
		case '"':
			u.advance()
			u.markEnd()
			return unisonFinish(unisonTextLiteral)
		}
		u.advance()
	}
	return unisonFailed
}

// inlineTokens finds the tokens that can be inside a line.
func (u *unisonScan) inlineTokens() unisonResult {
	res := unisonCont
	switch c := u.next(); {
	case c == '"':
		res = u.textLiteral()
	case c == 'w':
		res = u.whereOrWith()
	case c == 'i':
		res = u.in()
	case c == 'e':
		if u.token("else") {
			res = u.layoutEnd()
		}
	case c == 't':
		if u.token("then") {
			res = u.layoutEnd()
		}
	case c == '}' || c == ')' || c == ']':
		res = u.layoutEnd()
	case unisonSymbolic(c):
		res = u.operator()
	case c == ',':
		if u.valid[unisonCommaEnd] {
			return unisonFinish(unisonCommaEnd)
		}
		res = u.layoutEnd()
	case c == '{':
		return u.comment()
	default:
		return unisonCont
	}
	if res.finished {
		return res
	}
	return unisonFailed
}

// layoutStart starts a layout where one can be, which takes no text, unless
// there is a comment before it.
func (u *unisonScan) layoutStart() unisonResult {
	if u.valid[unisonGuardLayoutStart] && u.next() == '|' {
		u.markEnd()
		u.push(u.column())
		return unisonFinish(unisonGuardLayoutStart)
	}
	if !u.valid[unisonStart] {
		return unisonCont
	}
	offset := 0
	switch u.next() {
	case '-':
		u.markEnd()
		u.advance()
		if u.next() == '-' {
			return u.inlineComment()
		}
		if u.next() == '>' {
			return unisonFailed
		}
		offset = 1
	case '{':
		u.markEnd()
		u.advance()
		if u.next() == '-' {
			return u.multilineComment()
		}
		offset = 1
	}
	u.push(u.column() - offset)
	return unisonFinish(unisonStart)
}

// newlineIndent is for what follows from the indent of a new line.
func (u *unisonScan) newlineIndent(indent uint32) unisonResult {
	// A line that starts with || or && goes on with the one before.
	if c := u.next(); c == '|' || c == '&' {
		u.advance()
		if u.next() == c {
			return unisonCont
		}
	}
	if u.smallerIndent(indent) {
		if res := u.layoutEnd(); res.finished {
			return res
		}
	}
	if res := u.closeLayoutInList(); res.finished {
		return res
	}
	if u.valid[unisonSemicolon] && u.sameIndent(indent) {
		return unisonFinish(unisonSemicolon)
	}
	return unisonCont
}

// newlineToken is for what follows from the first token of a new line.
func (u *unisonScan) newlineToken() unisonResult {
	switch c := u.next(); {
	case c == '-':
		return u.minus()
	case c == '+':
		u.advance()
		if res := u.postSign(u.next() == '-'); res.finished {
			return res
		}
		return unisonFailed
	case c == '>':
		u.advance()
		if !unisonSymbolic(u.next()) {
			u.markEnd()
			return u.finishIfValid(unisonWatch)
		}
		return unisonFailed
	case c == '`' || unisonSymbolic(c):
		return unisonFailed
	case c == 'w' || c == '"':
		// In C too, any other word with a w goes on to the string.
		if res := u.whereOrWith(); res.finished {
			return res
		}
		if res := u.textLiteral(); res.finished {
			return res
		}
	}
	if u.next() == 'i' {
		return u.in()
	}
	return unisonCont
}

// newline is for what comes after a newline.
func (u *unisonScan) newline(indent uint32) unisonResult {
	if res := u.atEOF(); res.finished {
		return res
	}
	if res := u.layoutStart(); res.finished {
		return res
	}
	if res := u.newlineIndent(indent); res.finished {
		return res
	}
	if res := u.comment(); res.finished {
		return res
	}
	return u.newlineToken()
}

// immediate is for what comes in the same line.
func (u *unisonScan) immediate(column uint32) unisonResult {
	if res := u.layoutStart(); res.finished {
		return res
	}
	// A layout that has ended may be in one that wants a semicolon.
	switch u.next() {
	case ',', ')', ']', '}':
	default:
		if u.valid[unisonSemicolon] && u.indentLessEq(column) {
			return unisonFinish(unisonSemicolon)
		}
	}
	if u.valid[unisonEnd] && u.smallerIndent(column) {
		return u.layoutEnd()
	}
	return u.inlineTokens()
}

// init is for what has to be done before space is skipped.
func (u *unisonScan) init() unisonResult {
	if res := u.atEOF(); res.finished {
		return res
	}
	if u.valid[unisonStart] {
		u.countIndent()
		if res := u.layoutStart(); res.finished {
			return res
		}
	}
	if res := u.hash(); res.finished {
		return res
	}
	if u.next() == '-' {
		if u.valid[unisonFold] {
			return u.fold()
		}
		if u.valid[unisonComment] {
			return u.comment()
		}
	}
	return unisonCont
}

// main is the rest of a scan.
func (u *unisonScan) main() unisonResult {
	for u.next() == ' ' || u.next() == '\t' {
		u.skip()
	}
	if res := u.atEOF(); res.finished {
		return res
	}
	u.markEnd()
	if unisonIsNewline(u.next()) {
		u.skip()
		return u.newline(u.countIndent())
	}
	return u.immediate(uint32(u.column()))
}
