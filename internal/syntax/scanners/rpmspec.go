// The scanner of rpmspec, a port of rpmspec/src/scanner.c of https://gitlab.com/cryptomilk/tree-sitter-rpmspec.
// Copyright (c) 2024 Andreas Schneider, MIT License.

package scanners

import (
	"slices"
	"strings"
)

func init() { known["rpmspec"] = func() scanner { return &rpmspecScanner{} } }

// The conditionals come in four groups, for the places they can be in, each
// with the words of rpmspecConditionals in that order.
const (
	rpmspecSimpleMacro = iota
	rpmspecParametricMacroName
	rpmspecNegatedMacro
	rpmspecSpecialMacro
	rpmspecEscapedPercent
	rpmspecTopLevelIf
	rpmspecSubsectionIf = iota + 4
	rpmspecScriptletIf  = iota + 8
	rpmspecFilesIf      = iota + 12
	rpmspecExpandCode   = iota + 16
	rpmspecScriptCode
	rpmspecSectionPrep // and the rest of rpmspecSections
	rpmspecNewline     = iota + 22
)

// rpmspecMaxLines is how many lines to look ahead for the name of a section.
const rpmspecMaxLines = 2000

var rpmspecConditionals = []string{"if", "ifarch", "ifnarch", "ifos", "ifnos"}

// rpmspecSections are the sections that have tokens of their own, in order.
var rpmspecSections = []string{"prep", "generate_buildrequires", "conf", "build", "install", "check", "clean"}

// rpmspecKeywords are names that are not those of simple macros, besides those
// of sections.
var rpmspecKeywords = []string{
	// Conditionals.
	"if", "elif", "else", "endif", "ifarch", "ifnarch", "elifarch", "ifos", "ifnos", "elifos",
	// Definitions.
	"define", "global", "undefine",
	// Macros that the grammar knows.
	"setup", "autosetup", "patch", "autopatch",
	// Those for strings.
	"echo", "error", "expand", "getenv", "getncpus", "len", "lower", "macrobody", "quote", "reverse",
	"shescape", "shrink", "upper", "verbose", "warn",
	// Those for paths.
	"basename", "dirname", "exists", "load", "suffix", "uncompress",
	// Those for addresses.
	"url2path", "u2p",
	// Those with several arguments.
	"gsub", "sub", "rep",
	// Those that stand alone.
	"dnl", "dump", "rpmversion", "trace",
	// Others.
	"expr", "lua",
}

// rpmspecSubsectionKeywords are sections that have no shell code.
var rpmspecSubsectionKeywords = []string{"package", "description", "sourcelist", "patchlist", "changelog"}

// rpmspecScriptletKeywords are sections that have shell code.
var rpmspecScriptletKeywords = []string{
	"prep", "generate_buildrequires", "conf", "build", "install", "check", "clean",
	"pre", "post", "preun", "postun", "pretrans", "posttrans", "preuntrans", "postuntrans",
	"triggerin", "triggerun", "triggerpostun", "triggerprein",
	"filetriggerin", "filetriggerun", "filetriggerpostun",
	"transfiletriggerin", "transfiletriggerun", "transfiletriggerpostun",
}

// rpmspecFilesKeywords are names that mean something in the files section.
var rpmspecFilesKeywords = []string{
	"defattr", "attr", "config", "doc", "docdir", "dir", "license", "verify", "ghost", "exclude",
	"artifact", "missingok", "readme",
}

// rpmspecScanner finds macros, and the words after a '%' that are none.
type rpmspecScanner struct {
	// cached says that hasSection is what looking ahead from here has found.
	cached, hasSection bool
}

func (s *rpmspecScanner) scan(l *lexer, valid []bool) (int, bool) {
	// White space is part of the text of these two.
	if !valid[rpmspecExpandCode] && !valid[rpmspecScriptCode] {
		for rpmspecIsSpace(l.next()) {
			if valid[rpmspecNewline] && (l.next() == '\n' || l.next() == '\r') {
				c := l.next()
				l.advance()
				if c == '\r' && l.next() == '\n' {
					l.advance()
				}
				l.markEnd()
				return rpmspecNewline, true
			}
			l.skip()
		}
	}

	conditionals := slices.Contains(valid[rpmspecTopLevelIf:rpmspecExpandCode], true)
	parametric := valid[rpmspecParametricMacroName]
	sections := slices.Contains(valid[rpmspecSectionPrep:rpmspecNewline], true)
	if conditionals || parametric || sections {
		// In shell code what follows a macro is for the shell.
		inScriptlet := slices.Contains(valid[rpmspecScriptletIf:rpmspecFilesIf], true)

		for l.next() == ' ' || l.next() == '\t' {
			l.skip()
		}
		if l.next() == '%' {
			l.markEnd()
			l.advance()
			if rpmspecIsNameStart(l.next()) {
				name := rpmspecReadName(l)
				if token, ok := s.scanConditional(l, valid, name); ok {
					return token, true
				}
				if i := slices.Index(rpmspecSections, name); i >= 0 && valid[rpmspecSectionPrep+i] {
					l.markEnd()
					return rpmspecSectionPrep + i, true
				}
				if parametric && !inScriptlet && rpmspecIsParametric(name) && (l.next() == ' ' || l.next() == '\t') {
					l.markEnd()
					return rpmspecParametricMacroName, true
				}
			}
		}
	}

	if valid[rpmspecSimpleMacro] || valid[rpmspecNegatedMacro] || valid[rpmspecSpecialMacro] || valid[rpmspecEscapedPercent] {
		return rpmspecScanMacro(l, valid)
	}

	// These come last as they take all they can get.
	if valid[rpmspecExpandCode] && rpmspecScanExpand(l) {
		return rpmspecExpandCode, true
	}
	if valid[rpmspecScriptCode] && rpmspecScanShell(l) {
		return rpmspecScriptCode, true
	}
	return 0, false
}

// scanConditional finds the token of a conditional of which the name was read.
func (s *rpmspecScanner) scanConditional(l *lexer, valid []bool, name string) (int, bool) {
	i := slices.Index(rpmspecConditionals, name)
	if i < 0 {
		return 0, false
	}
	top, subsection := valid[rpmspecTopLevelIf+i], valid[rpmspecSubsectionIf+i]
	scriptlet, files := valid[rpmspecScriptletIf+i], valid[rpmspecFilesIf+i]
	if !top && !subsection && !scriptlet && !files {
		return 0, false
	}
	l.markEnd()
	return s.conditionalGroup(l, top, subsection, scriptlet, files) + i, true
}

// conditionalGroup returns the first token of the group that a conditional
// belongs to, given which can be at this place.
func (s *rpmspecScanner) conditionalGroup(l *lexer, top, subsection, scriptlet, files bool) int {
	switch {
	case files && top:
		// There can be other files sections in it, but no shell code.
		if rpmspecBodyHas(l, rpmspecIsScriptlet) {
			return rpmspecTopLevelIf
		}
		return rpmspecFilesIf
	case files:
		return rpmspecFilesIf
	case subsection && !top && !scriptlet:
		return rpmspecSubsectionIf
	case scriptlet && !top && !subsection:
		s.cached = false
		return rpmspecScriptletIf
	case top && !subsection && !scriptlet:
		s.cached = false
		return rpmspecTopLevelIf
	case top:
		if !s.cached {
			s.hasSection = rpmspecBodyHas(l, rpmspecIsSection)
		}
		s.cached = false
		if s.hasSection {
			return rpmspecTopLevelIf
		}
	}
	if subsection {
		return rpmspecSubsectionIf
	}
	return rpmspecScriptletIf
}

// rpmspecBodyHas reads on to the end of a conditional, and reports whether
// there is a line in it that starts with '%' and a name that is matches.
func rpmspecBodyHas(l *lexer, is func(name string) bool) bool {
	nesting, lines, atLineStart := 1, 0, true
	for !l.eof() && lines < rpmspecMaxLines {
		c := l.next()
		switch {
		case c == '\r' || c == '\n':
			l.advance()
			if c == '\r' && l.next() == '\n' {
				l.advance()
			}
			atLineStart = true
			lines++
		case c == ' ' || c == '\t':
			l.advance()
		case c == '%' && atLineStart:
			l.advance()
			name := rpmspecReadName(l)
			if name == "endif" {
				nesting--
				if nesting == 0 {
					return false
				}
			} else if slices.Contains(rpmspecConditionals, name) {
				nesting++
			} else if is(name) {
				return true
			}
			atLineStart = false
		default:
			atLineStart = false
			l.advance()
		}
	}
	return false
}

// rpmspecScanMacro finds what can come after the '%' of a macro.
func rpmspecScanMacro(l *lexer, valid []bool) (int, bool) {
	l.markEnd()
	c := l.next()
	switch {
	case c == '%':
		if !valid[rpmspecEscapedPercent] {
			return 0, false
		}
		l.advance()
		l.markEnd()
		return rpmspecEscapedPercent, true

	case c == '!':
		if !valid[rpmspecNegatedMacro] {
			return 0, false
		}
		l.advance()
		if !rpmspecIsNameStart(l.next()) {
			return 0, false
		}
		rpmspecReadName(l)
		l.markEnd()
		return rpmspecNegatedMacro, true

	case c == '*' || c == '#' || isDigit(c):
		if !valid[rpmspecSpecialMacro] {
			return 0, false
		}
		l.advance()
		if c == '*' && l.next() == '*' {
			l.advance()
		}
		for isDigit(c) && isDigit(l.next()) {
			l.advance()
		}
		l.markEnd()
		return rpmspecSpecialMacro, true

	case rpmspecIsNameStart(c):
		if !valid[rpmspecSimpleMacro] {
			return 0, false
		}
		name := rpmspecReadName(l)
		if rpmspecIsKeyword(name) || rpmspecIsPatch(name) {
			return 0, false
		}
		if name == "nil" {
			if !valid[rpmspecSpecialMacro] {
				return 0, false
			}
			l.markEnd()
			return rpmspecSpecialMacro, true
		}
		l.markEnd()
		return rpmspecSimpleMacro, true
	}
	return 0, false
}

// rpmspecScanExpand finds the text in %{expand:...} up to the brace that
// closes it or a macro in braces.
func rpmspecScanExpand(l *lexer) bool {
	depth, hasContent := 0, false
	for !l.eof() {
		switch l.next() {
		case '%':
			// The token ends before a macro.
			l.markEnd()
			l.advance()
			switch c := l.next(); {
			case c == '{':
				return hasContent
			case c == '%' || c == '#' || c == '*':
				l.advance()
			default:
				for isDigit(l.next()) {
					l.advance()
				}
			}
		case '{':
			depth++
			l.advance()
		case '}':
			if depth == 0 {
				return hasContent
			}
			depth--
			l.advance()
		default:
			l.advance()
		}
		hasContent = true
		l.markEnd()
	}
	return hasContent
}

// rpmspecScanShell finds the text in %(...) up to the parenthesis that closes
// it or a macro.
func rpmspecScanShell(l *lexer) bool {
	depth, hasContent := 0, false
	for !l.eof() {
		switch l.next() {
		case '%':
			// The token ends before a macro.
			l.markEnd()
			l.advance()
			if rpmspecIsMacroStart(l.next()) {
				return hasContent
			}
		case '(':
			depth++
			l.advance()
		case ')':
			if depth == 0 {
				return hasContent
			}
			depth--
			l.advance()
		default:
			l.advance()
		}
		hasContent = true
		l.markEnd()
	}
	return hasContent
}

// rpmspecReadName reads the letters, digits and underscores that are next.
func rpmspecReadName(l *lexer) string {
	var name strings.Builder
	for rpmspecIsNameStart(l.next()) || isDigit(l.next()) {
		name.WriteRune(l.next())
		l.advance()
	}
	return name.String()
}

func rpmspecIsSpace(c rune) bool { return c == ' ' || '\t' <= c && c <= '\r' }

func rpmspecIsNameStart(c rune) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c == '_'
}

func rpmspecIsMacroStart(c rune) bool {
	switch c {
	case '%', '{', '(', '[', '!', '?', '*', '#':
		return true
	}
	return rpmspecIsNameStart(c) || isDigit(c)
}

func rpmspecIsScriptlet(name string) bool { return slices.Contains(rpmspecScriptletKeywords, name) }

func rpmspecIsSection(name string) bool {
	return slices.Contains(rpmspecSubsectionKeywords, name) || rpmspecIsScriptlet(name) || name == "files"
}

func rpmspecIsKeyword(name string) bool {
	return slices.Contains(rpmspecKeywords, name) || rpmspecIsSection(name)
}

// rpmspecIsPatch reports whether a name is "patch" and a number.
func rpmspecIsPatch(name string) bool {
	number, ok := strings.CutPrefix(name, "patch")
	return ok && number != "" && strings.Trim(number, "0123456789") == ""
}

// rpmspecIsParametric reports whether a name can be that of a macro that takes
// the rest of the line as its arguments.
func rpmspecIsParametric(name string) bool {
	return !rpmspecIsKeyword(name) && !slices.Contains(rpmspecFilesKeywords, name) &&
		!rpmspecIsPatch(name) && name != "nil"
}

func (s *rpmspecScanner) save(buf []byte) int {
	clear(buf[:2])
	if s.cached {
		buf[0] = 1
	}
	if s.hasSection {
		buf[1] = 1
	}
	return 2
}

func (s *rpmspecScanner) load(buf []byte) {
	*s = rpmspecScanner{}
	if len(buf) >= 2 {
		s.cached, s.hasSection = buf[0] != 0, buf[1] != 0
	}
}
