// The scanner of vue, a port of src/scanner.cc and src/tree_sitter_html of
// https://github.com/ikatyang/tree-sitter-vue.
// Copyright (c) Ika, MIT License. The latter is from
// https://github.com/tree-sitter/tree-sitter-html.
// Copyright (c) 2014 Max Brunsfeld, MIT License.

package scanners

import (
	"encoding/binary"
	"math"
	"slices"
	"strings"
	"unicode"
)

func init() { known["vue"] = func() scanner { return &vueScanner{} } }

const (
	vueText = iota
	vueInterpolationText
	vueStartTag
	vueTemplateStartTag
	vueScriptStartTag
	vueStyleStartTag
	vueEndTag
	vueErroneousEndTag
	vueSelfClosing
	vueImplicitEndTag
	vueRawText
	vueComment
)

// vueKinds are the elements of HTML, in the order of the numbers that they are
// saved as. Those before the first "unknown" have no content, and the custom
// ones are after the last. Tags are in capitals, so neither is the name of one.
var vueKinds = strings.Fields(`
	AREA BASE BASEFONT BGSOUND BR COL COMMAND EMBED FRAME HR IMAGE IMG INPUT ISINDEX KEYGEN LINK MENUITEM
	META NEXTID PARAM SOURCE TRACK WBR unknown
	A ABBR ADDRESS ARTICLE ASIDE AUDIO B BDI BDO BLOCKQUOTE BODY BUTTON CANVAS CAPTION CITE CODE COLGROUP
	DATA DATALIST DD DEL DETAILS DFN DIALOG DIV DL DT EM FIELDSET FIGCAPTION FIGURE FOOTER FORM H1 H2 H3 H4
	H5 H6 HEAD HEADER HGROUP HTML I IFRAME INS KBD LABEL LEGEND LI MAIN MAP MARK MATH MENU METER NAV
	NOSCRIPT OBJECT OL OPTGROUP OPTION OUTPUT P PICTURE PRE PROGRESS Q RB RP RT RTC RUBY S SAMP SCRIPT
	SECTION SELECT SLOT SMALL SPAN STRONG STYLE SUB SUMMARY SUP SVG TABLE TBODY TD TEMPLATE TEXTAREA TFOOT
	TH THEAD TIME TITLE TR U UL VAR VIDEO`)

var (
	vueNumbers = numbers(vueKinds)
	vueUnknown = vueNumbers["unknown"]
)

// vueNotInParagraph are the elements before which a paragraph ends.
var vueNotInParagraph = strings.Fields(`
	ADDRESS ARTICLE ASIDE BLOCKQUOTE DETAILS DIV DL FIELDSET FIGCAPTION FIGURE FOOTER FORM H1 H2 H3 H4 H5 H6
	HEADER HR MAIN NAV OL P PRE SECTION`)

// vueScanner knows the names of the elements that it is in, in capitals.
type vueScanner struct{ tags []string }

// save writes as many tags as there is room for, after that number and the
// one that there are.
func (s *vueScanner) save(buf []byte) int {
	count := min(len(s.tags), math.MaxUint16)
	n, saved := 4, 0
	for ; saved < count; saved++ {
		name := s.tags[saved]
		if kind, ok := vueNumbers[name]; ok {
			if n+1 >= maxState {
				break
			}
			buf[n] = byte(kind)
			n++
			continue
		}
		name = name[:min(len(name), math.MaxUint8)]
		if n+2+len(name) >= maxState {
			break
		}
		buf[n] = byte(len(vueKinds))
		buf[n+1] = byte(len(name))
		n += 2 + copy(buf[n+2:], name)
	}
	binary.LittleEndian.PutUint16(buf, uint16(saved))
	binary.LittleEndian.PutUint16(buf[2:], uint16(count))
	return n
}

// load makes the tags that were not saved unknown ones, which end at any tag
// that ends.
func (s *vueScanner) load(buf []byte) {
	s.tags = s.tags[:0]
	if len(buf) == 0 {
		return
	}
	saved := int(binary.LittleEndian.Uint16(buf))
	count := int(binary.LittleEndian.Uint16(buf[2:]))
	buf = buf[4:]
	for range saved {
		kind := int(buf[0])
		buf = buf[1:]
		if kind < len(vueKinds) {
			s.tags = append(s.tags, vueKinds[kind])
			continue
		}
		end := 1 + int(buf[0])
		s.tags = append(s.tags, loadName(before(s.tags), buf[1:end]))
		buf = buf[end:]
	}
	for len(s.tags) < count {
		s.tags = append(s.tags, "unknown")
	}
}

func (s *vueScanner) top() string {
	if len(s.tags) == 0 {
		return ""
	}
	return s.tags[len(s.tags)-1]
}

// pop leaves the innermost element, if there is one.
func (s *vueScanner) pop() { s.tags = s.tags[:max(len(s.tags)-1, 0)] }

func (s *vueScanner) scan(l *lexer, valid []bool) (int, bool) {
	recovery := valid[vueStartTag] && valid[vueRawText]
	if !recovery && l.next() != '<' && (valid[vueText] || valid[vueInterpolationText]) {
		if token, ok, done := vueScanText(l, valid); done {
			return token, ok
		}
	}
	return s.html(l, valid)
}

// vueScanText reads up to a tag or either end of an interpolation. It is not
// done if there is no text.
func vueScanText(l *lexer, valid []bool) (token int, ok, done bool) {
	for text := false; ; text = true {
		switch c := l.next(); {
		case c == 0:
			l.markEnd()
			return vueText, text, text
		case c == '<':
			l.markEnd()
			l.advance()
			if c := l.next(); isAlpha(c) || c == '!' || c == '?' || c == '/' {
				return vueText, text, text
			}
		case c == '{':
			l.markEnd()
			l.advance()
			if l.next() == '{' {
				return vueText, text, text
			}
		case c == '}' && valid[vueInterpolationText]:
			l.markEnd()
			l.advance()
			if l.next() == '}' {
				return vueInterpolationText, text, true
			}
		default:
			l.advance()
		}
	}
}

// html finds the tokens that are those of HTML.
func (s *vueScanner) html(l *lexer, valid []bool) (int, bool) {
	for isSpace(l.next()) {
		l.skip()
	}
	if valid[vueRawText] && !valid[vueStartTag] && !valid[vueEndTag] {
		return vueRawText, s.rawText(l)
	}
	switch l.next() {
	case '<':
		l.markEnd()
		l.advance()
		if l.next() == '!' {
			l.advance()
			return vueComment, vueScanComment(l)
		}
		if valid[vueImplicitEndTag] {
			return vueImplicitEndTag, s.implicitEndTag(l)
		}
	case 0:
		if valid[vueImplicitEndTag] {
			return vueImplicitEndTag, s.implicitEndTag(l)
		}
	case '/':
		if valid[vueSelfClosing] {
			return s.selfClosing(l)
		}
	default:
		if valid[vueRawText] {
			return 0, false
		}
		if valid[vueStartTag] {
			return s.startTag(l)
		}
		if valid[vueEndTag] {
			return s.endTag(l)
		}
	}
	return 0, false
}

// vueTagName reads the name of a tag. Characters are cut to a byte, as in C.
func vueTagName(l *lexer) string {
	var name []byte
	for c := l.next(); isAlnum(c) || c == '-' || c == ':'; c = l.next() {
		name = append(name, byte(unicode.ToUpper(c)))
		l.advance()
	}
	return string(name)
}

func vueScanComment(l *lexer) bool {
	for range 2 {
		if l.next() != '-' {
			return false
		}
		l.advance()
	}
	dashes := 0
	for l.next() != 0 {
		switch {
		case l.next() == '-':
			dashes++
		case l.next() == '>' && dashes >= 2:
			l.advance()
			l.markEnd()
			return true
		default:
			dashes = 0
		}
		l.advance()
	}
	return false
}

// rawText reads up to the end tag of a script or style.
func (s *vueScanner) rawText(l *lexer) bool {
	if len(s.tags) == 0 {
		return false
	}
	l.markEnd()
	end := "</STYLE"
	if s.top() == "SCRIPT" {
		end = "</SCRIPT"
	}
	for i := 0; l.next() != 0; {
		if unicode.ToUpper(l.next()) == rune(end[i]) {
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

func (s *vueScanner) implicitEndTag(l *lexer) bool {
	closing := l.next() == '/'
	if closing {
		l.advance()
	} else if kind, ok := vueNumbers[s.top()]; ok && kind < vueUnknown {
		s.pop()
		return true
	}
	name := vueTagName(l)
	if name == "" {
		return false
	}
	if closing {
		// The end of an outer element also ends those that are in it.
		if s.top() == name || !slices.Contains(s.tags, name) {
			return false
		}
	} else if vueCanContain(s.top(), name) {
		return false
	}
	s.pop()
	return true
}

func vueCanContain(parent, child string) bool {
	switch parent {
	case "LI", "OPTGROUP", "TR":
		return child != parent
	case "DT", "DD":
		return child != "DT" && child != "DD"
	case "P":
		return !slices.Contains(vueNotInParagraph, child)
	case "COLGROUP":
		return child == "COL"
	case "RB", "RT", "RP":
		return child != "RB" && child != "RT" && child != "RP"
	case "TD", "TH":
		return child != "TD" && child != "TH" && child != "TR"
	}
	return true
}

func (s *vueScanner) startTag(l *lexer) (int, bool) {
	name := vueTagName(l)
	if name == "" {
		return 0, false
	}
	s.tags = append(s.tags, name)
	switch name {
	case "TEMPLATE":
		return vueTemplateStartTag, true
	case "SCRIPT":
		return vueScriptStartTag, true
	case "STYLE":
		return vueStyleStartTag, true
	}
	return vueStartTag, true
}

func (s *vueScanner) endTag(l *lexer) (int, bool) {
	name := vueTagName(l)
	if name == "" {
		return 0, false
	}
	if s.top() == name {
		s.pop()
		return vueEndTag, true
	}
	return vueErroneousEndTag, true
}

func (s *vueScanner) selfClosing(l *lexer) (int, bool) {
	l.advance()
	if l.next() != '>' {
		return 0, false
	}
	l.advance()
	if len(s.tags) == 0 {
		return 0, true // C does not set the token here, which leaves the first
	}
	s.pop()
	return vueSelfClosing, true
}
