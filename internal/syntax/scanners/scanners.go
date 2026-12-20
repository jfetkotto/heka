// Package scanners has the parts of grammars that are written by hand: each
// finds the tokens that the tables of its grammar cannot describe, such as
// indentation or the end of a nested string. Every file is a port of the
// scanner.c of one grammar, under the licence of that grammar, and keeps to how
// it goes about things, so that the two can be compared.
package scanners

import (
	"unicode"

	ts "github.com/odvcencio/gotreesitter"
)

// maxState is how much of its state a scanner can save, as in C.
const maxState = 1024

// scanner is what a port has to do.
type scanner interface {
	// scan finds a token, and returns which of the externals of the grammar it
	// is. valid says which of those can be at this place.
	scan(l *lexer, valid []bool) (token int, ok bool)
	// save writes the state to buf, which has maxState bytes, and returns how
	// many it used.
	save(buf []byte) int
	// load sets the state to a saved one, or to that at the start of a text if
	// buf is empty. Nothing of the state from before may be left.
	load(buf []byte)
}

// stateless is for scanners that have no state.
type stateless struct{}

func (stateless) save([]byte) int { return 0 }
func (stateless) load([]byte)     {}

// lexer has the names that C has for what a scanner reads.
type lexer struct{ in *ts.ExternalLexer }

// next returns the character after those read, or 0 at the end.
func (l *lexer) next() rune { return l.in.Lookahead() }

// eof reports whether all is read.
func (l *lexer) eof() bool { return l.in.EOF() }

// advance reads a character into the token, and skip one that is before it.
func (l *lexer) advance() { l.in.Advance(false) }
func (l *lexer) skip()    { l.in.Advance(true) }

// markEnd makes the token end here, whatever is read after.
func (l *lexer) markEnd() { l.in.MarkEnd() }

// column returns the number of characters before this place in its line.
func (l *lexer) column() int { return int(l.in.Column()) }

// known are the scanners by the name of the grammar.
var known = map[string]func() scanner{}

// Attach gives a grammar its scanner, if there is one of that name.
func Attach(name string, lang *ts.Language) bool {
	create := known[name]
	if create != nil {
		lang.ExternalScanner = port{create, lang.ExternalSymbols}
	}
	return create != nil
}

// port makes a scanner into what the parser wants.
type port struct {
	create  func() scanner
	symbols []ts.Symbol
}

func (p port) Create() any { return p.create() }
func (p port) Destroy(any) {}

func (p port) Serialize(state any, buf []byte) int {
	return state.(scanner).save(buf[:min(len(buf), maxState)])
}

func (p port) Deserialize(state any, buf []byte) { state.(scanner).load(buf) }

func (p port) Scan(state any, in *ts.ExternalLexer, valid []bool) bool {
	token, ok := state.(scanner).scan(&lexer{in}, valid)
	if !ok || token < 0 || token >= len(p.symbols) {
		return false
	}
	in.SetResultSymbol(p.symbols[token])
	return true
}

// What C has in wctype.h.

func isSpace(c rune) bool { return unicode.IsSpace(c) && c != 0xa0 && c != 0x2007 && c != 0x202f }
func isAlpha(c rune) bool { return unicode.IsLetter(c) }
func isDigit(c rune) bool { return '0' <= c && c <= '9' }
func isAlnum(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) }
func isHex(c rune) bool {
	return isDigit(c) || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}
