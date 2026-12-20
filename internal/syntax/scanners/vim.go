// The scanner of vim, a port of src/scanner.c of https://github.com/tree-sitter-grammars/tree-sitter-vim.
// Copyright (c) 2020 Thomas Vigouroux, MIT License.

package scanners

import (
	"strings"
	"unicode"
)

func init() { known["vim"] = func() scanner { return &vimScanner{} } }

const (
	vimNo = iota
	vimInv
	vimCmdSeparator
	vimLineContinuation
	vimScriptHeredocMarker
	vimLetHeredocMarker
	vimHeredocEnd
	vimSepFirst
	vimSep
	vimScopeDict
	vimScope
	vimString
	vimComment
	vimLineContinuationComment
	vimBangFilter
	vimKeywordsBase // the first of vimKeywords
)

const (
	vimMaxMarker  = 32
	vimMaxKeyword = 30
)

// vimKeywords has the commands in the order of their tokens. After these comes
// the token for an unknown command.
var vimKeywords = [...]struct {
	mandatory, optional string
	ignoreComments      bool // from there to the end of the line
}{
	{"fu", "nction", false},
	{"endf", "unction", false},
	{"for", "", false},
	{"endfo", "r", false},
	{"wh", "ile", false},
	{"endw", "hile", false},
	{"if", "", false},
	{"elsei", "f", false},
	{"el", "se", false},
	{"en", "dif", false},
	{"try", "", false},
	{"cat", "ch", false},
	{"cn", "ext", false},
	{"cp", "revious", false},
	{"cN", "ext", false},
	{"fina", "lly", false},
	{"endt", "ry", false},
	{"cons", "t", false},
	{"norm", "al", false},
	{"retu", "rn", false},
	{"perl", "", false},
	{"lua", "", false},
	{"rub", "y", false},
	{"py", "thon", false},
	{"th", "row", false},
	{"exe", "cute", false},
	{"au", "tocmd", false},
	{"sil", "ent", false},
	{"ec", "ho", true},
	{"echon", "", true},
	{"echoh", "l", false},
	{"echom", "sg", true},
	{"echoe", "rr", true},
	{"map", "", true},
	{"nm", "ap", true},
	{"vm", "ap", true},
	{"xm", "ap", true},
	{"smap", "", true},
	{"om", "ap", true},
	{"im", "ap", true},
	{"lm", "ap", true},
	{"cm", "ap", true},
	{"tma", "p", true},
	{"no", "remap", true},
	{"nn", "oremap", true},
	{"vn", "oremap", true},
	{"xn", "oremap", true},
	{"snor", "emap", true},
	{"ono", "remap", true},
	{"ino", "remap", true},
	{"ln", "oremap", true},
	{"cno", "remap", true},
	{"tno", "remap", true},
	{"aug", "roup", true},
	{"hi", "ghlight", false},
	{"def", "ault", false},
	{"sy", "ntax", false},
	{"se", "t", false},
	{"setl", "ocal", false},
	{"setf", "iletype", false},
	{"bro", "wse", false},
	{"opt", "ions", false},
	{"star", "tinsert", false},
	{"stopi", "nsert", false},
	{"scripte", "ncoding", false},
	{"so", "urce", false},
	{"g", "lobal", false},
	{"colo", "rscheme", false},
	{"com", "mand", false},
	{"comc", "lear", false},
	{"delc", "ommand", false},
	{"ru", "ntime", false},
	{"winc", "md", false},
	{"sig", "n", false},
	{"filet", "ype", false},
	{"let", "", false},
	{"unl", "et", false},
	{"cal", "l", false},
	{"brea", "k", false},
	{"con", "tinue", false},
	{"tab", "", false},
	{"vert", "ical", false},
	{"lefta", "bove", false},
	{"abo", "veleft", false},
	{"rightb", "elow", false},
	{"bel", "owright", false},
	{"to", "pleft", false},
	{"bo", "tright", false},
	{"e", "dit", false},
	{"ene", "w", false},
	{"fin", "d", false},
	{"ex", "", false},
	{"vi", "sual", false},
	{"vie", "w", false},
	{"ev", "al", false},
	{"s", "ubstitute", false},
}

type vimScanner struct {
	separator      byte
	ignoreComments bool
	marker         string // that ends the heredoc
}

func (s *vimScanner) save(buf []byte) int {
	buf[0], buf[1] = 0, s.separator
	if s.ignoreComments {
		buf[0] = 1
	}
	return 2 + copy(buf[2:], s.marker)
}

func (s *vimScanner) load(buf []byte) {
	*s = vimScanner{}
	if len(buf) >= 2 {
		s.ignoreComments, s.separator, s.marker = buf[0] != 0, buf[1], string(buf[2:])
	}
}

func (s *vimScanner) scan(l *lexer, valid []bool) (int, bool) {
	vimSkipSpace(l)
	if l.next() == 0 {
		return 0, false
	}

	if valid[vimSepFirst] && vimIsPunct(l.next()) {
		s.separator = byte(l.next())
		l.advance()
		s.ignoreComments = true
		return vimSepFirst, true
	} else if valid[vimSep] && rune(s.separator) == l.next() {
		l.advance()
		s.ignoreComments = false
		return vimSep, true
	}

	if valid[vimBangFilter] && l.next() == '!' {
		l.advance()
		s.ignoreComments = true
		return vimBangFilter, true
	}

	// Options can be inverted with "no" or "inv" before them.
	if valid[vimNo] && l.next() == 'n' {
		return vimNo, vimPrefix(l, "no")
	} else if valid[vimInv] && l.next() == 'i' {
		return vimInv, vimPrefix(l, "inv")
	}

	if vimIsNewline(l.next()) {
		return s.scanNewline(l, valid)
	}

	if valid[vimCmdSeparator] && l.next() == '|' {
		l.advance()
		return vimCmdSeparator, l.next() != '|' // which is an or
	}

	if (valid[vimScopeDict] || valid[vimScope]) && strings.ContainsRune("lbstvwg<", l.next()) {
		return vimScanScope(l)
	}

	if valid[vimScriptHeredocMarker] {
		return vimScriptHeredocMarker, s.scanMarker(l)
	}
	if valid[vimLetHeredocMarker] {
		return vimLetHeredocMarker, s.scanMarker(l)
	}
	if valid[vimHeredocEnd] {
		marker := s.marker
		if marker == "" {
			marker = "."
		}
		if !vimPrefix(l, marker) || l.next() != 0 && !vimIsNewline(l.next()) {
			return 0, false
		}
		s.marker = ""
		return vimHeredocEnd, true
	}

	if valid[vimComment] && !valid[vimString] && l.next() == '"' && !s.ignoreComments {
		vimAdvanceLine(l)
		return vimComment, true
	} else if valid[vimString] {
		return vimScanString(l)
	}

	if unicode.IsLower(l.next()) {
		return s.scanKeyword(l, valid)
	}
	return 0, false
}

// scanNewline reads the end of a line. The next line starts another command,
// unless it has a backslash first, and that is not part of a range (\/, \? or
// \&).
func (s *vimScanner) scanNewline(l *lexer, valid []bool) (int, bool) {
	vimAdvanceNewline(l)
	l.markEnd()
	vimSkipSpace(l)
	if l.next() == '\\' {
		l.advance()
		if l.next() != '/' && l.next() != '?' && l.next() != '&' {
			l.markEnd()
			return vimLineContinuation, true
		}
	} else if s.marker == "" && vimPrefix(l, `"\ `) {
		vimAdvanceLine(l)
		l.markEnd()
		return vimLineContinuationComment, true
	}
	if !valid[vimCmdSeparator] {
		return 0, false
	}
	s.ignoreComments = false
	return vimCmdSeparator, true
}

// scanMarker reads the marker that will end a heredoc.
func (s *vimScanner) scanMarker(l *lexer) bool {
	if unicode.IsLower(l.next()) {
		return false
	}
	var marker []byte
	for c := l.next(); c != ' ' && c != '\t' && c != 0 && !vimIsNewline(c) && len(marker) < vimMaxMarker; c = l.next() {
		marker = append(marker, byte(c))
		l.advance()
	}
	if len(marker) == 0 || len(marker) == vimMaxMarker {
		return false
	}
	s.marker = string(marker)
	return true
}

// scanKeyword reads a command.
func (s *vimScanner) scanKeyword(l *lexer, valid []bool) (int, bool) {
	word := []byte{byte(l.next())}
	l.advance()
	for len(word) < vimMaxKeyword && isAlpha(l.next()) {
		word = append(word, byte(l.next()))
		l.advance()
	}
	if len(word) == vimMaxKeyword {
		return 0, false
	}
	for i, k := range vimKeywords {
		if valid[vimKeywordsBase+i] && strings.HasPrefix(string(word), k.mandatory) &&
			strings.HasPrefix(k.mandatory+k.optional, string(word)) {
			s.ignoreComments = k.ignoreComments
			return vimKeywordsBase + i, true
		}
	}
	unknown := vimKeywordsBase + len(vimKeywords)
	return unknown, valid[unknown]
}

// vimScanScope reads a scope such as `g:` or `<SID>`.
func vimScanScope(l *lexer) (int, bool) {
	if l.next() == '<' {
		l.advance()
		for _, c := range "SID>" {
			if l.next() == 0 {
				break
			}
			if l.next() != c {
				return 0, false
			}
			l.advance()
		}
		return vimScope, true
	}
	l.advance()
	if l.next() != ':' {
		return 0, false
	}
	l.advance()
	if isAlnum(l.next()) || l.next() == '{' || l.next() == '_' {
		return vimScope, true
	}
	return vimScopeDict, true
}

func vimScanString(l *lexer) (int, bool) {
	switch byte(l.next()) { // cut short in C too
	case '"':
		l.advance()
		return vimScanEscapable(l)
	case '\'':
		l.advance()
		return vimString, vimScanLiteral(l)
	}
	return 0, false
}

// vimScanLiteral reads the rest of a string in single quotes.
func vimScanLiteral(l *lexer) bool {
	for {
		switch l.next() {
		case '\'':
			l.advance()
			if l.next() != '\'' {
				l.markEnd()
				return true
			}
			l.advance()
		case '\n', '\r':
			// It goes on if the next line starts with a backslash.
			l.markEnd()
			if l.next() == '\r' {
				l.skip()
				if l.next() == '\n' {
					l.skip()
				}
			} else {
				l.skip()
			}
			vimSkipSpace(l)
			if l.next() != '\\' {
				return false
			}
		case 0:
			return false
		default:
			l.advance()
		}
	}
}

// vimScanEscapable reads the rest of a string in double quotes, or of a
// comment if it has no end.
func vimScanEscapable(l *lexer) (int, bool) {
	for {
		switch l.next() {
		case '\\':
			l.advance()
			l.advance()
		case '"':
			l.advance()
			l.markEnd()
			return vimString, true
		case '\n', '\r':
			// It goes on if the next line starts with a backslash.
			l.markEnd()
			vimAdvanceNewline(l)
			vimSkipSpace(l)
			if l.next() != '\\' {
				l.markEnd()
				return vimComment, true
			}
		case 0:
			return 0, false
		default:
			l.advance()
		}
	}
}

// vimPrefix reads as much of prefix as is there, and reports whether that is
// all of it.
func vimPrefix(l *lexer, prefix string) bool {
	for i := range len(prefix) {
		if l.next() != rune(prefix[i]) {
			return false
		}
		l.advance()
	}
	return true
}

func vimSkipSpace(l *lexer) {
	for l.next() == ' ' || l.next() == '\t' {
		l.skip()
	}
}

func vimAdvanceNewline(l *lexer) {
	if l.next() == '\r' {
		l.advance()
		if l.next() != '\n' {
			return
		}
	}
	l.advance()
}

// vimAdvanceLine reads the rest of a line without the newline.
func vimAdvanceLine(l *lexer) {
	for l.next() != 0 && !vimIsNewline(l.next()) {
		l.advance()
	}
}

func vimIsNewline(c rune) bool { return c == '\n' || c == '\r' }

// vimIsPunct is iswpunct for ASCII.
func vimIsPunct(c rune) bool {
	return 33 <= c && c <= 47 || 58 <= c && c <= 64 || 91 <= c && c <= 96 || 123 <= c && c <= 126
}
