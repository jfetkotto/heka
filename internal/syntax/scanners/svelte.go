// The scanner of svelte, a port of crates/tree-sitter-svelte/src/scanner.c, and
// of src/htmlx that it includes, of https://github.com/themixednuts/tree-sitter-htmlx.
// Copyright (c) 2025 mixednuts, MIT License.

package scanners

import (
	"encoding/binary"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

func init() { known["svelte"] = func() scanner { return &svelteScanner{} } }

const (
	// Those of HTML.
	svelteStartTag = iota
	svelteRawStartTag
	svelteEndTag
	svelteErroneousEndTag
	svelteSelfClosing
	svelteImplicitEndTag
	svelteRawText
	svelteComment
	svelteText
	// Those of HTMLX.
	svelteTagNamespace
	svelteTagLocalName
	svelteTSLang
	svelteExpressionJS
	svelteExpressionTS
	svelteAttributeExpressionJS
	svelteAttributeExpressionTS
	svelteDirective
	svelteMemberObject
	svelteMemberProperty
	svelteAttributeValue
	sveltePipeAttribute
	svelteLineComment
	svelteBlockComment
	svelteUnterminated
	svelteTextareaEnd
	svelteUnterminatedOpen // as svelteUnterminated, but the element goes on
	// Those of Svelte.
	svelteIteratorJS
	svelteIteratorTS
	svelteBindingJS
	svelteBindingTS
	svelteKeyJS
	svelteKeyTS
	svelteTagExpressionJS
	svelteTagExpressionTS
	svelteDeclarationOpen
	svelteDeclarationJS
	svelteDeclarationTS
	svelteParameterJS
	svelteParameterTS
	svelteTypeParams
	svelteBlockEndOpen
	svelteSnippetName
	svelteSnippetNameNoParams
	svelteSnippetNameMissing
	svelteBlockStartEOF
	svelteBlockEOF
	svelteSnippetTrailing
	svelteIncompleteAttribute
)

// svelteKinds are the elements of HTML, in the order of the numbers that they
// are saved as. Those before the first "-" have no content. Each "-" only holds
// the place of a number that C has for something else, and the custom ones are
// after the last.
var svelteKinds = strings.Fields(`
	AREA BASE BR COL EMBED HR IMG INPUT KEYGEN LINK META PARAM SOURCE TRACK WBR - SCRIPT STYLE - TEXTAREA
	TITLE - TEMPLATE A ABBR ADDRESS ARTICLE ASIDE AUDIO B BDI BDO BLOCKQUOTE BODY BUTTON CANVAS CAPTION CITE
	CODE COLGROUP DATA DATALIST DD DEL DETAILS DFN DIALOG DIV DL DT EM FIELDSET FIGCAPTION FIGURE FOOTER FORM
	H1 H2 H3 H4 H5 H6 HEAD HEADER HGROUP HTML I IFRAME INS KBD LABEL LEGEND LI MAIN MAP MARK MATH MENU METER
	NAV NOSCRIPT OBJECT OL OPTGROUP OPTION OUTPUT P PICTURE PRE PROGRESS Q RB RP RT RTC RUBY S SAMP SEARCH
	SECTION SELECT SLOT SMALL SPAN STRONG SUB SUMMARY SUP SVG TABLE TBODY TD TFOOT TH THEAD TIME TR U UL VAR
	VIDEO`)

var (
	svelteNumbers = numbers(svelteKinds)
	svelteVoids   = svelteKinds[:svelteNumbers["-"]]
)

// svelteNotInParagraph are the elements before which a paragraph ends.
var svelteNotInParagraph = strings.Fields(`
	ADDRESS ARTICLE ASIDE BLOCKQUOTE DETAILS DIV DL FIELDSET FIGCAPTION FIGURE FOOTER FORM H1 H2 H3 H4 H5 H6
	HEADER HGROUP HR MAIN MENU NAV OL P PRE SEARCH SECTION TABLE UL`)

// svelteTag is an element. It has the name of one of HTML, in capitals, or
// custom is the name of another one. One that is not known has the name "-".
type svelteTag struct{ name, custom string }

// svelteTagFor returns the element of a name. One with a capital is never one
// of HTML, but a component.
func svelteTagFor(name string) svelteTag {
	if strings.ContainsFunc(name, svelteCapital) {
		return svelteTag{custom: name}
	}
	upper := strings.Map(func(c rune) rune {
		if 'a' <= c && c <= 'z' {
			return c - 'a' + 'A'
		}
		return c
	}, name)
	if upper != "-" {
		if _, ok := svelteNumbers[upper]; ok {
			return svelteTag{name: upper}
		}
	}
	return svelteTag{custom: upper}
}

func svelteCapital(c rune) bool { return 'A' <= c && c <= 'Z' }

// svelteScanner knows the elements that it is in.
type svelteScanner struct {
	tags       []svelteTag
	local      bool // the name of a tag goes on after a namespace
	typescript bool
	namespaced bool // the start tag has a namespace, so is not in tags
}

// save writes as many tags as there is room for, after that number and the
// one that there are.
func (s *svelteScanner) save(buf []byte) int {
	buf[0] = 0
	for i, f := range []bool{s.local, s.typescript, s.namespaced} {
		if f {
			buf[0] |= 1 << i
		}
	}
	buf = buf[1:]
	count := min(len(s.tags), math.MaxUint16)
	n, saved := 4, 0
	for ; saved < count; saved++ {
		tag := s.tags[saved]
		if tag.name != "" {
			if n+1 >= maxState {
				break
			}
			buf[n] = byte(svelteNumbers[tag.name])
			n++
			continue
		}
		name := tag.custom[:min(len(tag.custom), math.MaxUint8)]
		if n+2+len(name) >= maxState {
			break
		}
		buf[n] = byte(len(svelteKinds))
		buf[n+1] = byte(len(name))
		n += 2 + copy(buf[n+2:], name)
	}
	binary.LittleEndian.PutUint16(buf, uint16(saved))
	binary.LittleEndian.PutUint16(buf[2:], uint16(count))
	return 1 + n
}

// load makes the tags that were not saved unknown ones, which end at any tag
// that ends.
func (s *svelteScanner) load(buf []byte) {
	*s = svelteScanner{tags: s.tags[:0]}
	if len(buf) == 0 {
		return
	}
	s.local = buf[0]&1 != 0
	s.typescript = buf[0]&2 != 0
	s.namespaced = buf[0]&4 != 0
	saved := int(binary.LittleEndian.Uint16(buf[1:]))
	count := int(binary.LittleEndian.Uint16(buf[3:]))
	buf = buf[5:]
	for range saved {
		var tag svelteTag
		kind := int(buf[0])
		buf = buf[1:]
		if kind < len(svelteKinds) {
			tag.name = svelteKinds[kind]
		} else {
			end := 1 + int(buf[0])
			tag.custom = loadName(before(s.tags).custom, buf[1:end])
			buf = buf[end:]
		}
		s.tags = append(s.tags, tag)
	}
	for len(s.tags) < count {
		s.tags = append(s.tags, svelteTag{name: "-"})
	}
}

// top returns the innermost element, or one with no name if there is none.
func (s *svelteScanner) top() svelteTag {
	if len(s.tags) == 0 {
		return svelteTag{}
	}
	return s.tags[len(s.tags)-1]
}

// pop leaves the innermost element, if there is one.
func (s *svelteScanner) pop() { s.tags = s.tags[:max(len(s.tags)-1, 0)] }

// dialect returns the token for the language of the scripts. The one for
// TypeScript is always after that for JavaScript.
func (s *svelteScanner) dialect(js int) int {
	if s.typescript {
		return js + 1
	}
	return js
}

// What follows is of src/scanner.c.

func (s *svelteScanner) scan(l *lexer, valid []bool) (int, bool) {
	if s.voidEnd(l, valid) {
		return svelteImplicitEndTag, true
	}
	if (valid[svelteDeclarationOpen] || valid[svelteBlockEndOpen]) && l.next() == '{' {
		return s.braceOpen(l, valid)
	}
	if l.next() == 0 && (valid[svelteBlockStartEOF] || valid[svelteBlockEOF]) {
		l.markEnd()
		if valid[svelteBlockStartEOF] {
			return svelteBlockStartEOF, true
		}
		return svelteBlockEOF, true
	}

	// The name is before the parameters, as all can be valid at once.
	if valid[svelteSnippetName] || valid[svelteSnippetNameNoParams] || valid[svelteSnippetNameMissing] {
		if svelteScanSnippetName(l, "(<", false) {
			return svelteSnippetName, true
		}
		if valid[svelteSnippetNameNoParams] && svelteScanSnippetName(l, "}", true) {
			return svelteSnippetNameNoParams, true
		}
		if valid[svelteSnippetNameMissing] && svelteNoSnippetName(l) {
			return svelteSnippetNameMissing, true
		}
		if valid[svelteSnippetName] {
			return 0, false
		}
	}
	if valid[svelteSnippetTrailing] {
		return svelteSnippetTrailing, svelteScanSnippetTrailing(l)
	}
	if valid[svelteTypeParams] {
		return svelteTypeParams, svelteScanTypeParams(l)
	}
	if valid[svelteParameterJS] || valid[svelteParameterTS] {
		svelteSkipSpace(l)
		return s.dialect(svelteParameterJS), svelteBalanced(l, "),", true)
	}
	if valid[svelteIteratorJS] || valid[svelteIteratorTS] {
		return s.dialect(svelteIteratorJS), svelteScanIterator(l)
	}
	if valid[svelteBindingJS] || valid[svelteBindingTS] {
		svelteSkipSpace(l)
		return s.dialect(svelteBindingJS), svelteBalanced(l, "(,", true)
	}
	if valid[svelteKeyJS] || valid[svelteKeyTS] {
		svelteSkipSpace(l)
		return s.dialect(svelteKeyJS), svelteBalanced(l, ")", true)
	}
	if valid[svelteTagExpressionJS] || valid[svelteTagExpressionTS] {
		return s.dialect(svelteTagExpressionJS), svelteAfterKeyword(l, "")
	}
	if valid[svelteDeclarationJS] || valid[svelteDeclarationTS] {
		return s.dialect(svelteDeclarationJS), svelteAfterKeyword(l, ";")
	}
	if valid[svelteIncompleteAttribute] && l.next() == '{' {
		return svelteIncompleteAttribute, svelteScanIncompleteAttribute(l)
	}
	return s.htmlx(l, valid)
}

func svelteSkipSpace(l *lexer) {
	for svelteSpace(l.next()) {
		l.skip()
	}
}

func svelteReadSpace(l *lexer) {
	for svelteSpace(l.next()) {
		l.advance()
	}
}

// svelteIsTag reads a <, and reports whether it begins a tag. If not, it is an
// operator.
func svelteIsTag(l *lexer) bool {
	l.advance()
	if l.next() == '/' || l.next() == '!' {
		return true
	}
	if !svelteAlpha(l.next()) {
		return false
	}
	for c := l.next(); svelteIdentChar(c) || c == '-' || c == ':' || c == '.'; c = l.next() {
		l.advance()
	}
	switch {
	case l.next() == '>':
		l.advance()
		return l.next() != '('
	case l.next() == '/':
		l.advance()
		return l.next() == '>'
	case !svelteSpace(l.next()):
		return false
	}
	svelteReadSpace(l)
	switch c := l.next(); c {
	case '>', '/', '{', '"', '\'', '|':
		return true
	default:
		return svelteIdentStart(c)
	}
}

// svelteReadSlash reads a / and the comment that it may begin.
func svelteReadSlash(l *lexer) {
	l.advance()
	switch l.next() {
	case '/':
		svelteReadLine(l)
	case '*':
		l.advance()
		svelteReadBlockComment(l)
	}
}

func svelteReadLine(l *lexer) {
	for l.next() != 0 && l.next() != '\n' && l.next() != '\r' {
		l.advance()
	}
}

// svelteReadBlockComment reads a comment after its /*, and reports whether it
// has an end.
func svelteReadBlockComment(l *lexer) bool {
	for l.next() != 0 {
		star := l.next() == '*'
		l.advance()
		if star && l.next() == '/' {
			l.advance()
			return true
		}
	}
	return false
}

// svelteBalanced reads an expression up to a } or one of the characters of
// stop that is not in brackets, or up to a tag or block. The token ends before
// the space that is there. An end of the text will also do if eof is set.
func svelteBalanced(l *lexer, stop string, eof bool) bool {
	depth := 0
	content, unmarked, ended := false, false, false
	mark := func() {
		if unmarked {
			l.markEnd()
			unmarked = false
		}
	}
loop:
	for l.next() != 0 {
		c := l.next()
		if depth == 0 {
			if c == '}' || strings.ContainsRune(stop, c) {
				ended = true
				break
			}
			if c == '<' {
				mark()
				if svelteIsTag(l) {
					ended = true
					break
				}
				content, unmarked = true, true
				continue
			}
		}
		if svelteReadString(l) {
			content, unmarked = true, true
			continue
		}
		if c == '/' {
			svelteReadSlash(l)
			content, unmarked = true, true
			continue
		}
		if depth == 0 && svelteSpace(c) {
			mark()
			svelteReadSpace(l)
			continue
		}
		if depth == 0 && c == '{' {
			mark()
			l.advance()
			switch l.next() {
			case '#', ':', '/', '@':
				ended = true
				break loop
			}
			depth++
			content, unmarked = true, true
			continue
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth < 0 {
				break loop
			}
		}
		l.advance()
		content, unmarked = true, true
	}
	mark()
	return content && (ended || eof && l.next() == 0)
}

// svelteKeyword reads the rest of a keyword before a block or its content.
func svelteKeyword(l *lexer, word string) bool {
	for _, c := range word {
		if l.next() != c {
			return false
		}
		l.advance()
	}
	return svelteSpace(l.next()) || l.next() == '{' || l.next() == '}'
}

// svelteScanIterator reads what {#each} or {#await} is of.
func svelteScanIterator(l *lexer) bool {
	depth := 0
	content, ended := false, false
	svelteSkipSpace(l)
	// An empty token says where the expression would be.
	if l.next() == '}' {
		l.markEnd()
		return true
	}

	for l.next() != 0 {
		c := l.next()
		if depth == 0 && (c == '}' || c == ',') {
			ended = true
			break
		}
		if depth == 0 && c == '<' {
			l.advance()
			if l.next() == '/' || l.next() == '!' {
				ended = true
				break
			}
			content = true
			continue
		}
		if depth == 0 && svelteSpace(c) {
			l.markEnd()
			svelteReadSpace(l)
			found := false
			switch l.next() {
			case '<':
				found = svelteIsTag(l)
			case 'a':
				found = svelteKeyword(l, "as")
			case 't':
				found = svelteKeyword(l, "then")
			case 'c':
				found = svelteKeyword(l, "catch")
			case '(', 0:
				found = true
			}
			if found {
				return content
			}
			content = true
			continue
		}
		if svelteReadString(l) {
			content = true
			continue
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		}
		l.advance()
		content = true
	}
	if !content || !ended && l.next() != 0 {
		return false
	}
	l.markEnd()
	return true
}

// svelteAfterKeyword reads an expression after a keyword and space. It is an
// empty token if there is none.
func svelteAfterKeyword(l *lexer, stop string) bool {
	if !svelteSpace(l.next()) {
		return false
	}
	svelteSkipSpace(l)
	if l.next() == '}' {
		l.markEnd()
		return true
	}
	return svelteBalanced(l, stop, false)
}

// svelteScanIncompleteAttribute reads a { with nothing but comments after it
// before the end of the tag.
func svelteScanIncompleteAttribute(l *lexer) bool {
	l.markEnd()
	l.advance()
	for {
		for svelteSpace(l.next()) {
			l.advance()
			l.markEnd()
		}
		if l.next() != '/' {
			return l.next() == '>'
		}
		l.advance()
		switch l.next() {
		case '/':
			svelteReadLine(l)
		case '*':
			l.advance()
			svelteReadBlockComment(l)
		default:
			return l.next() == '>'
		}
		l.markEnd()
	}
}

func svelteScanSnippetTrailing(l *lexer) bool {
	svelteReadSpace(l)
	switch l.next() {
	case 0, '<', '{', '}', '(':
		return false
	}
	for c := l.next(); c != 0 && c != '<' && c != '{' && c != '}'; c = l.next() {
		l.advance()
	}
	l.markEnd()
	return true
}

func svelteScanTypeParams(l *lexer) bool {
	if l.next() != '<' {
		return false
	}
	depth := 0
	for l.next() != 0 {
		if svelteReadString(l) {
			continue
		}
		c := l.next()
		l.advance()
		if c == '<' {
			depth++
		} else if c == '>' {
			depth--
			if depth == 0 {
				l.markEnd()
				return true
			}
		}
	}
	return false
}

// svelteScanSnippetName reads a name that has one of the characters of end
// after it, or the end of the text if eof is set.
func svelteScanSnippetName(l *lexer, end string, eof bool) bool {
	svelteSkipSpace(l)
	if !svelteIdentStart(l.next()) {
		return false
	}
	l.advance()
	for svelteIdentChar(l.next()) {
		l.advance()
	}
	l.markEnd()
	svelteReadSpace(l)
	if l.next() == 0 {
		return eof
	}
	return strings.ContainsRune(end, l.next())
}

// svelteNoSnippetName finds an empty token where a name should be.
func svelteNoSnippetName(l *lexer) bool {
	svelteSkipSpace(l)
	if l.next() != '}' && l.next() != 0 {
		return false
	}
	l.markEnd()
	return true
}

// braceOpen finds the { of a declaration, of which the keyword is not a part,
// and the {/ of the end of a block.
func (s *svelteScanner) braceOpen(l *lexer, valid []bool) (int, bool) {
	l.markEnd()
	l.advance()
	if valid[svelteBlockEndOpen] && l.next() == '/' {
		l.advance()
		if !svelteIdentStart(l.next()) {
			return 0, false
		}
		l.markEnd()
		return svelteBlockEndOpen, true
	}
	if valid[svelteUnterminated] && len(s.tags) > 0 && s.blockBoundary(l) {
		return svelteUnterminated, true
	}
	if !valid[svelteDeclarationOpen] {
		return 0, false
	}
	l.markEnd()
	svelteReadSpace(l)
	word := ""
	switch l.next() {
	case 'l':
		word = "let"
	case 'c':
		word = "const"
	default:
		return 0, false
	}
	for _, c := range word {
		if l.next() != c {
			return 0, false
		}
		l.advance()
	}
	return svelteDeclarationOpen, !svelteIdentChar(l.next())
}

// What follows is of src/htmlx/scanner.c.

func svelteAlpha(c rune) bool { return 'a' <= c && c <= 'z' || svelteCapital(c) }

func svelteLineBreak(c rune) bool {
	return c == '\n' || c == '\r' || c == 0x85 || c == 0x2028 || c == 0x2029
}

// svelteBlank is for space other than that which ends a line.
func svelteBlank(c rune) bool {
	switch c {
	case ' ', '\t', '\f', '\v', 0xa0, 0x1680, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return 0x2000 <= c && c <= 0x200b
}

func svelteSpace(c rune) bool { return svelteLineBreak(c) || svelteBlank(c) }

func svelteNameStart(c rune) bool { return svelteAlpha(c) || c > 0x7f }

func svelteNameChar(c rune) bool {
	return c != 0 && !svelteSpace(c) && c != '/' && c != '>' && c != ':' && c != '.'
}

func svelteIdentStart(c rune) bool { return svelteNameStart(c) || c == '_' || c == '$' }
func svelteIdentChar(c rune) bool  { return svelteIdentStart(c) || isDigit(c) }

func svelteLower(c rune) rune {
	if svelteCapital(c) {
		return c - 'A' + 'a'
	}
	return c
}

func (s *svelteScanner) htmlx(l *lexer, valid []bool) (int, bool) {
	if (valid[svelteText] || valid[svelteTextareaEnd]) && s.top().name == "TEXTAREA" {
		if token, ok := svelteScanTextarea(l, valid); ok {
			return token, true
		}
		if l.next() == '{' {
			return 0, false
		}
	}
	if s.voidEnd(l, valid) {
		return svelteImplicitEndTag, true
	}

	// Before white space is skipped, as that is a part of text.
	if valid[svelteText] {
		if svelteReadText(l, '{') {
			return svelteText, true
		}
		if l.next() == '{' {
			return svelteUnterminated, valid[svelteUnterminated] && s.elementBoundary(l)
		}
	}
	if valid[svelteUnterminated] && s.elementBoundary(l) {
		return svelteUnterminated, true
	}
	if valid[svelteUnterminated] || valid[svelteUnterminatedOpen] {
		if token, ok := s.unterminated(l, valid); ok {
			return token, true
		}
	}
	svelteSkipSpace(l)

	if valid[svelteTSLang] {
		l.markEnd()
		if svelteIsTSLang(l) {
			s.typescript = true
			return svelteTSLang, true
		}
	}
	if valid[svelteDirective] && svelteIdentStart(l.next()) {
		for svelteIdentChar(l.next()) {
			l.advance()
		}
		if l.next() != ':' {
			return 0, false
		}
		l.markEnd()
		return svelteDirective, true
	}
	if (valid[svelteExpressionJS] || valid[svelteExpressionTS]) && svelteScanExpression(l) {
		return s.dialect(svelteExpressionJS), true
	}
	if (valid[svelteAttributeExpressionJS] || valid[svelteAttributeExpressionTS]) && svelteScanExpression(l) {
		return s.dialect(svelteAttributeExpressionJS), true
	}
	if valid[svelteRawText] && !valid[svelteStartTag] && !valid[svelteEndTag] {
		return s.html(l, valid)
	}
	if s.local && valid[svelteTagLocalName] {
		return svelteTagLocalName, s.localName(l)
	}

	c := l.next()
	if c == '/' && (valid[svelteSelfClosing] || valid[svelteLineComment] || valid[svelteBlockComment]) {
		// A value is first, so that the one of href=/foo is /foo.
		if valid[svelteAttributeValue] && svelteScanValue(l, valid[svelteSelfClosing]) {
			return svelteAttributeValue, true
		}
		if token, ok := s.slash(l, valid); ok {
			return token, true
		}
	}
	if valid[svelteMemberProperty] && svelteScanMember(l) {
		return svelteMemberProperty, true
	}
	if valid[sveltePipeAttribute] && c == '|' && svelteScanPipe(l) {
		return sveltePipeAttribute, true
	}
	if valid[svelteAttributeValue] && svelteScanValue(l, valid[svelteSelfClosing]) {
		return svelteAttributeValue, true
	}
	if svelteNameStart(c) {
		if valid[svelteTagNamespace] || valid[svelteStartTag] || valid[svelteRawStartTag] || valid[svelteMemberObject] {
			if token, ok := s.startTag(l, valid); ok {
				return token, true
			}
		}
		if valid[svelteTagNamespace] || valid[svelteEndTag] || valid[svelteErroneousEndTag] || valid[svelteMemberObject] {
			if token, ok := s.endTag(l, valid); ok {
				return token, true
			}
		}
	}
	return s.html(l, valid)
}

// svelteReadText reads up to a tag or stop, and reports whether there is any
// text.
func svelteReadText(l *lexer, stop rune) bool {
	if c := l.next(); c == 0 || c == '<' || c == stop {
		return false
	}
	for c := l.next(); c != 0 && c != '<' && c != stop; c = l.next() {
		l.advance()
	}
	l.markEnd()
	return true
}

// svelteScanTextarea reads up to an expression or the end tag of a textarea.
func svelteScanTextarea(l *lexer, valid []bool) (int, bool) {
	l.markEnd()
	const end = "</TEXTAREA"
	i := 0
	content := false
	for l.next() != 0 {
		if l.next() == '{' {
			if i > 0 {
				l.markEnd()
				content = true
			}
			break
		}
		if svelteUpperByte(l.next()) != end[i] {
			if i == 0 {
				l.advance()
			}
			i = 0 // and it can begin here, unlike in C
			content = true
			l.markEnd()
			continue
		}
		i++
		l.advance()
		if i < len(end) {
			continue
		}
		// It is only the end tag if the name ends here.
		closed := l.next() == 0
		if svelteSpace(l.next()) {
			svelteReadSpace(l)
		}
		if closed || l.next() == '>' || l.next() == '/' {
			if !content && valid[svelteTextareaEnd] {
				return svelteTextareaEnd, true
			}
			break
		}
		content = true
		l.markEnd()
		i = 0
	}
	if i > 0 && l.next() == 0 {
		content = true
		l.markEnd()
	}
	return svelteText, content
}

// svelteUpperByte returns a character in capitals, cut to a byte as in C.
func svelteUpperByte(c rune) byte {
	if 'a' <= c && c <= 'z' {
		c -= 'a' - 'A'
	}
	return byte(c)
}

// voidEnd ends an element that has no content.
func (s *svelteScanner) voidEnd(l *lexer, valid []bool) bool {
	if !valid[svelteImplicitEndTag] || !slices.Contains(svelteVoids, s.top().name) {
		return false
	}
	l.markEnd()
	s.pop()
	return true
}

func svelteReadName(l *lexer) string {
	var name []byte
	for svelteNameChar(l.next()) {
		name = utf8.AppendRune(name, l.next())
		l.advance()
	}
	return string(name)
}

// prefix finds the part of a name before a colon or dot. If there is none,
// marked says that the end of the token is already set.
func (s *svelteScanner) prefix(l *lexer, valid []bool) (token int, ok, marked bool) {
	if l.next() == ':' && valid[svelteTagNamespace] {
		l.markEnd()
		s.local = true
		return svelteTagNamespace, true, true
	}
	if l.next() != '.' {
		return 0, false, false
	}
	// A dot with no name after it is left out of the token.
	l.markEnd()
	l.advance()
	return svelteMemberObject, svelteIdentStart(l.next()) && valid[svelteMemberObject], true
}

func (s *svelteScanner) startTag(l *lexer, valid []bool) (int, bool) {
	if !svelteNameStart(l.next()) {
		return 0, false
	}
	name := svelteReadName(l)
	token, ok, marked := s.prefix(l, valid)
	if ok {
		if token == svelteTagNamespace {
			s.namespaced = true
		}
		return token, true
	}
	if !valid[svelteStartTag] && !valid[svelteRawStartTag] {
		return 0, false
	}
	if !marked {
		l.markEnd()
	}
	tag := svelteTagFor(name)
	s.tags = append(s.tags, tag)
	s.namespaced = false
	if tag.name == "SCRIPT" || tag.name == "STYLE" {
		return svelteRawStartTag, true
	}
	return svelteStartTag, true
}

func (s *svelteScanner) localName(l *lexer) bool {
	if !svelteNameStart(l.next()) {
		return false
	}
	for svelteNameChar(l.next()) {
		l.advance()
	}
	l.markEnd()
	s.local = false
	return true
}

func (s *svelteScanner) endTag(l *lexer, valid []bool) (int, bool) {
	if !svelteNameStart(l.next()) {
		return 0, false
	}
	name := svelteReadName(l)
	token, ok, marked := s.prefix(l, valid)
	if ok {
		return token, true
	}
	if !marked {
		l.markEnd()
	}
	if len(s.tags) == 0 || s.top() != svelteTagFor(name) {
		return svelteErroneousEndTag, valid[svelteErroneousEndTag]
	}
	if !valid[svelteEndTag] {
		return 0, false
	}
	s.pop()
	return svelteEndTag, true
}

// slash finds the /> of a tag, and the comments that can be in one.
func (s *svelteScanner) slash(l *lexer, valid []bool) (int, bool) {
	l.advance()
	if l.next() == '>' && valid[svelteSelfClosing] {
		l.advance()
		l.markEnd()
		if s.namespaced {
			s.namespaced = false
		} else {
			s.pop()
		}
		return svelteSelfClosing, true
	}
	if l.next() == '/' && !valid[svelteAttributeValue] && valid[svelteLineComment] {
		for c := l.next(); c != 0 && c != '\n' && c != '\r' && c != '>'; c = l.next() {
			l.advance()
		}
		l.markEnd()
		return svelteLineComment, true
	}
	if l.next() == '*' && !valid[svelteAttributeValue] && valid[svelteBlockComment] {
		l.advance()
		if svelteReadBlockComment(l) {
			l.markEnd()
			return svelteBlockComment, true
		}
	}
	return 0, false
}

// svelteReadString reads a string, if there is one here, with the expressions
// in it if it is a template.
func svelteReadString(l *lexer) bool { return svelteReadNested(l, 0) }

// svelteMaxNesting is how many templates can be in each other. The rest is then only the text
// of the innermost, or each would be looked through again for all that it is in.
const svelteMaxNesting = 64

func svelteReadNested(l *lexer, nesting int) bool {
	quote := l.next()
	if quote != '"' && quote != '\'' && quote != '`' {
		return false
	}
	l.advance()
	for l.next() != 0 && l.next() != quote {
		c := l.next()
		l.advance()
		if c == '\\' && l.next() != 0 {
			l.advance()
		}
		if quote != '`' || c != '$' || l.next() != '{' || nesting == svelteMaxNesting {
			continue
		}
		l.advance()
		for depth := 1; l.next() != 0 && depth > 0; {
			if svelteReadNested(l, nesting+1) {
				continue
			}
			switch l.next() {
			case '{':
				depth++
			case '}':
				depth--
			}
			l.advance()
		}
	}
	if l.next() == quote {
		l.advance()
	}
	return true
}

// svelteScanExpression reads an expression in braces, up to the end or a tag.
// It is not one if it begins as a block or tag of Svelte does.
func svelteScanExpression(l *lexer) bool {
	svelteSkipSpace(l)
	if c := l.next(); c == '#' || c == ':' || c == '@' {
		return false
	}
	depth := 0
	content, unmarked, ended := false, false, false
	mark := func() {
		if unmarked {
			l.markEnd()
			unmarked = false
		}
	}
loop:
	for l.next() != 0 {
		c := l.next()
		if depth == 0 && c == '}' {
			ended = true
			break
		}
		if depth == 0 && c == '<' {
			mark()
			l.advance()
			if l.next() == '/' || l.next() == '!' {
				ended = true
				break
			}
			content, unmarked = true, true
			continue
		}
		if svelteReadString(l) {
			content, unmarked = true, true
			continue
		}
		if c == '/' {
			svelteReadSlash(l)
			content, unmarked = true, true
			continue
		}
		if depth == 0 && svelteSpace(c) {
			mark()
			svelteReadSpace(l)
			continue
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth < 0 {
				break loop
			}
		}
		l.advance()
		content, unmarked = true, true
	}
	mark()
	return content && ended
}

// svelteIsTSLang reports whether there is an attribute that says that a script
// is TypeScript. It reads nothing but space if the first character is not that
// of lang.
func svelteIsTSLang(l *lexer) bool {
	for svelteBlank(l.next()) {
		l.skip()
	}
	word := func(w string) bool {
		for _, c := range w {
			if svelteLower(l.next()) != c {
				return false
			}
			l.advance()
		}
		return true
	}
	if !word("lang") {
		return false
	}
	svelteReadSpace(l)
	if !word("=") {
		return false
	}
	svelteReadSpace(l)
	quote := l.next()
	if quote != '"' && quote != '\'' {
		return false
	}
	l.advance()
	return word("ts") && (l.next() == quote || word("cript") && l.next() == quote)
}

// svelteScanMember reads the part of the name of a component after a dot.
func svelteScanMember(l *lexer) bool {
	svelteSkipSpace(l)
	if !svelteIdentStart(l.next()) {
		return false
	}
	for svelteIdentChar(l.next()) {
		l.advance()
	}
	l.markEnd()
	return true
}

// svelteScanValue reads the value of an attribute that has no quotes, up to a
// /> if that can be here.
func svelteScanValue(l *lexer, closing bool) bool {
	content := false
loop:
	for {
		c := l.next()
		switch c {
		case 0, '<', '>', '{', '}', '"', '\'', '=':
			break loop
		}
		if svelteSpace(c) {
			break
		}
		if c == '/' {
			l.markEnd()
		}
		l.advance()
		if c == '/' && l.next() == '>' && closing {
			return content
		}
		content = true
	}
	if content {
		l.markEnd()
	}
	return content
}

// unterminated finds the place where a start tag with no > ends, which is at
// the end of a line if what is after it cannot be in a tag.
func (s *svelteScanner) unterminated(l *lexer, valid []bool) (int, bool) {
	if l.eof() {
		l.markEnd()
		if !valid[svelteUnterminated] {
			return 0, false
		}
		s.pop()
		return svelteUnterminated, true
	}
	if !svelteLineBreak(l.next()) {
		return 0, false
	}
	svelteSkipSpace(l)
	l.markEnd()

	next := l.next()
	if next == '{' {
		if !valid[svelteUnterminated] {
			return 0, false
		}
		l.advance()
		for svelteBlank(l.next()) {
			l.advance()
		}
		// Other braces are attributes, which can be on a line of their own.
		switch l.next() {
		case '#', ':', '/':
			s.pop()
			return svelteUnterminated, true
		}
		return 0, false
	}
	switch next {
	case '>', '/', '|', '"', '\'', '-':
		return 0, false
	}
	if svelteIdentStart(next) {
		return 0, false
	}

	// The end tag of this element means that it goes on up to there.
	if next == '<' && len(s.tags) > 0 && valid[svelteUnterminatedOpen] {
		l.advance()
		if l.next() == '/' {
			l.advance()
			if s.top() == svelteTagFor(svelteReadName(l)) {
				return svelteUnterminatedOpen, true
			}
		}
	}
	if !valid[svelteUnterminated] {
		return 0, false
	}
	s.pop()
	return svelteUnterminated, true
}

// blockBoundary reads what comes after a { that ends a block or begins another
// branch of it, and ends the innermost element before that.
func (s *svelteScanner) blockBoundary(l *lexer) bool {
	// word returns a name in lower case, cut to 8 bytes as in C.
	word := func() string {
		var name []byte
		for svelteIdentChar(l.next()) {
			if len(name) < 8 {
				name = append(name, byte(svelteLower(l.next())))
			}
			l.advance()
		}
		return string(name)
	}
	switch l.next() {
	case '/':
		l.advance()
		if !svelteAlpha(l.next()) && l.next() != '_' {
			return false
		}
		switch word() {
		case "if", "key", "each", "await", "snippet":
		default:
			return false
		}
		for svelteBlank(l.next()) {
			l.advance()
		}
	case ':':
		l.advance()
		if !svelteAlpha(l.next()) {
			return false
		}
		switch word() {
		case "else", "then", "catch":
		default:
			return false
		}
		for l.next() != 0 && l.next() != '}' {
			l.advance()
		}
	default:
		return false
	}
	if l.next() != '}' {
		return false
	}
	s.pop()
	return true
}

// elementBoundary finds an empty token before the end of a block.
func (s *svelteScanner) elementBoundary(l *lexer) bool {
	if len(s.tags) == 0 || l.next() != '{' {
		return false
	}
	l.markEnd()
	l.advance()
	return s.blockBoundary(l)
}

// svelteScanPipe reads the name of an attribute that begins with a |. If there
// is a name after that, it is the modifier of a directive.
func svelteScanPipe(l *lexer) bool {
	l.advance()
	if svelteIdentStart(l.next()) {
		return false
	}
	content := false
	for c := l.next(); c != 0 && !strings.ContainsRune(`<>{}"':\/=|.()`, c) && !svelteSpace(c); c = l.next() {
		l.advance()
		content = true
	}
	if content {
		l.markEnd()
	}
	return content
}

// What follows is of src/htmlx/html/scanner.c.

func (s *svelteScanner) html(l *lexer, valid []bool) (int, bool) {
	if valid[svelteRawText] && !valid[svelteStartTag] && !valid[svelteEndTag] {
		return svelteRawText, s.rawText(l)
	}
	if s.voidEnd(l, valid) {
		return svelteImplicitEndTag, true
	}
	if valid[svelteText] && svelteReadText(l, '&') {
		return svelteText, true
	}
	svelteSkipSpace(l)

	switch l.next() {
	case '<':
		l.markEnd()
		l.advance()
		if l.next() == '!' {
			l.advance()
			return svelteComment, svelteScanComment(l)
		}
		return svelteImplicitEndTag, valid[svelteImplicitEndTag] && s.implicitEndTag(l)
	case 0:
		return svelteImplicitEndTag, valid[svelteImplicitEndTag] && s.implicitEndTag(l)
	case '/':
		if valid[svelteSelfClosing] {
			return s.selfClosing(l)
		}
	}
	if valid[svelteRawText] {
		return 0, false
	}
	if valid[svelteStartTag] {
		return s.htmlStartTag(l)
	}
	if valid[svelteEndTag] {
		return s.htmlEndTag(l)
	}
	return 0, false
}

// svelteTagName reads all up to the end of a name in HTML, where that can have
// any character.
func svelteTagName(l *lexer) string {
	var name []byte
	for c := l.next(); c != 0 && !svelteSpace(c) && c != '/' && c != '>'; c = l.next() {
		name = utf8.AppendRune(name, c)
		l.advance()
	}
	return string(name)
}

func svelteScanComment(l *lexer) bool {
	for range 2 {
		if l.next() != '-' {
			return false
		}
		l.advance()
	}
	dashes := 0
	for l.next() != 0 {
		c := l.next()
		l.advance()
		if c == '-' {
			dashes++
		} else if c == '>' && dashes >= 2 {
			l.markEnd()
			return true
		} else {
			dashes = 0
		}
	}
	return false
}

// rawText reads up to the end tag of an element that has no others in it.
func (s *svelteScanner) rawText(l *lexer) bool {
	name := s.top().name
	switch name {
	case "SCRIPT", "STYLE", "TEXTAREA", "TITLE":
	default:
		return false
	}
	end := "</" + name
	l.markEnd()
	for i := 0; l.next() != 0; {
		if svelteUpperByte(l.next()) == end[i] {
			i++
			if i == len(end) {
				break
			}
			l.advance()
		} else if i > 0 {
			// Unlike in C, what ends the match can begin another, as in <</script>.
			i = 0
			l.markEnd()
		} else {
			l.advance()
			l.markEnd()
		}
	}
	return true
}

func (s *svelteScanner) implicitEndTag(l *lexer) bool {
	parent := s.top()
	closing := l.next() == '/'
	if closing {
		l.advance()
	} else if slices.Contains(svelteVoids, parent.name) {
		s.pop()
		return true
	}
	name := svelteTagName(l)
	if name == "" && !l.eof() {
		return false
	}
	next := svelteTagFor(name)
	if len(s.tags) == 0 {
		return false
	}
	if closing {
		// The end of an outer element also ends those that are in it.
		if parent == next || !slices.Contains(s.tags, next) {
			return false
		}
	} else if svelteCanContain(parent.name, next.name) {
		atEnd := l.eof() && (parent.name == "HTML" || parent.name == "HEAD" || parent.name == "BODY")
		if !atEnd {
			return false
		}
	}
	s.pop()
	return true
}

func svelteCanContain(parent, child string) bool {
	var not []string
	switch parent {
	case "LI", "OPTGROUP", "TR":
		return child != parent
	case "DT", "DD":
		not = []string{"DT", "DD"}
	case "P":
		not = svelteNotInParagraph
	case "COLGROUP":
		return child == "COL" || child == "TEMPLATE"
	case "RB", "RT", "RP", "RTC":
		not = []string{"RB", "RT", "RP", "RTC"}
	case "OPTION":
		not = []string{"OPTION", "OPTGROUP"}
	case "TD", "TH":
		not = []string{"TD", "TH", "TR"}
	case "THEAD", "TBODY", "TFOOT":
		not = []string{"THEAD", "TBODY", "TFOOT"}
	case "CAPTION":
		not = []string{"THEAD", "TBODY", "TFOOT", "TR", "COLGROUP", "COL"}
	case "HEAD":
		not = []string{"BODY"}
	}
	return !slices.Contains(not, child)
}

func (s *svelteScanner) htmlStartTag(l *lexer) (int, bool) {
	name := svelteTagName(l)
	if name == "" {
		return 0, false
	}
	tag := svelteTagFor(name)
	s.tags = append(s.tags, tag)
	switch tag.name {
	case "SCRIPT", "STYLE", "TEXTAREA", "TITLE":
		return svelteRawStartTag, true
	}
	return svelteStartTag, true
}

func (s *svelteScanner) htmlEndTag(l *lexer) (int, bool) {
	name := svelteTagName(l)
	if name == "" {
		return 0, false
	}
	if len(s.tags) > 0 && s.top() == svelteTagFor(name) {
		s.pop()
		return svelteEndTag, true
	}
	return svelteErroneousEndTag, true
}

func (s *svelteScanner) selfClosing(l *lexer) (int, bool) {
	l.advance()
	if l.next() != '>' {
		return 0, false
	}
	l.advance()
	if len(s.tags) == 0 {
		return 0, true // C does not set the token here, which leaves the first
	}
	s.pop()
	return svelteSelfClosing, true
}
