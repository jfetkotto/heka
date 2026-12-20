// The scanner of smali, a port of src/scanner.c of https://github.com/tree-sitter-grammars/tree-sitter-smali.
// Copyright (c) 2023 Yotam Nachum <me@yotam.net>, Amaan Qureshi <amaanq12@gmail.com>, MIT License.

package scanners

func init() { known["smali"] = func() scanner { return &smaliScanner{} } }

const (
	smaliL = iota
	smaliClassIdentifier
)

// smaliScanner finds the L before the name of a class, and the parts of the name.
type smaliScanner struct{ stateless }

func (*smaliScanner) scan(l *lexer, valid []bool) (int, bool) {
	if valid[smaliL] {
		for isSpace(l.next()) {
			l.skip()
		}
		if l.next() == 'L' {
			l.advance()
			return smaliL, true
		}
	}
	if valid[smaliClassIdentifier] {
		for isAlnum(l.next()) || l.next() == '_' || l.next() == '-' || l.next() == '$' {
			l.advance()
		}
		return smaliClassIdentifier, true
	}
	return 0, false
}
