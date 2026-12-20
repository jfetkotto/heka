package lsp

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/jfetkotto/heka/internal/text"
)

// tokenTypes and tokenModifiers are those that the protocol has names for. A
// server can have others, and says so.
var (
	tokenTypes = []string{
		"namespace", "type", "class", "enum", "interface", "struct", "typeParameter", "parameter", "variable", "property", "enumMember",
		"event", "function", "method", "macro", "keyword", "modifier", "comment", "string", "number", "regexp", "operator", "decorator", "label",
	}
	tokenModifiers = []string{
		"declaration", "definition", "readonly", "static", "deprecated", "abstract", "async", "modification", "documentation", "defaultLibrary",
	}
)

// TokenSupport is how a server can be asked what the words in a text are.
type TokenSupport struct {
	Types, Modifiers   []string
	Full, Delta, Range bool
}

// Tokens returns how the server can be asked for semantic tokens. Nothing is set
// if it has none.
func (c *Client) Tokens() TokenSupport {
	can := c.can()
	var o struct {
		Legend struct {
			Types     []string `json:"tokenTypes"`
			Modifiers []string `json:"tokenModifiers"`
		} `json:"legend"`
		Full  json.RawMessage `json:"full"`
		Range json.RawMessage `json:"range"`
	}
	if !can.provides["semanticTokensProvider"] || json.Unmarshal(can.raw["semanticTokensProvider"], &o) != nil {
		return TokenSupport{}
	}
	is := func(raw json.RawMessage) bool { return len(raw) > 0 && string(raw) != "false" && string(raw) != "null" }
	var full struct {
		Delta bool `json:"delta"`
	}
	_ = json.Unmarshal(o.Full, &full) // it can be only true
	return TokenSupport{Types: o.Legend.Types, Modifiers: o.Legend.Modifiers, Full: is(o.Full), Delta: full.Delta, Range: is(o.Range)}
}

// Token is a part of a text, in bytes, and what it is.
type Token struct {
	From, To  int
	Type      string
	Modifiers []string
}

// TokenData is tokens as a server sends them, to which the next answer can be
// only a change.
type TokenData struct {
	ID   string // or "" if there is nothing to tell them by
	Data []uint32
}

// Update reads an answer to a request for tokens, be it all of them or a change
// to those that were there.
func (d TokenData) Update(answer json.RawMessage) (TokenData, error) {
	type change struct {
		Start  int      `json:"start"`
		Delete int      `json:"deleteCount"`
		Data   []uint32 `json:"data"`
	}
	var a struct {
		ID    string   `json:"resultId"`
		Data  []uint32 `json:"data"`
		Edits []change `json:"edits"`
	}
	if err := json.Unmarshal(answer, &a); err != nil {
		return TokenData{}, err
	}
	if a.Edits == nil {
		return TokenData{a.ID, a.Data}, nil
	}
	// All have their place in what was there before.
	slices.SortStableFunc(a.Edits, func(x, y change) int { return x.Start - y.Start })
	var out []uint32
	at := 0
	for _, e := range a.Edits {
		if e.Start < at || e.Delete < 0 || e.Start > len(d.Data) || e.Delete > len(d.Data)-e.Start {
			return TokenData{}, errors.New("the change to the tokens does not fit them")
		}
		out = append(append(out, d.Data[at:e.Start]...), e.Data...)
		at = e.Start + e.Delete
	}
	return TokenData{a.ID, append(out, d.Data[at:]...)}, nil
}

// Tokens returns the tokens of the text that they were asked for.
func (d TokenData) Tokens(s TokenSupport, enc Encoding, t text.Rope) []Token {
	out := make([]Token, 0, len(d.Data)/5)
	line, char := 0, 0
	mods := map[uint32][]string{} // there are few that differ
	for part := range slices.Chunk(d.Data, 5) {
		if len(part) < 5 {
			break
		}
		if part[0] > 0 {
			char = 0
		}
		line, char = line+int(part[0]), char+int(part[1])
		if line >= t.Lines() {
			break // it is of another text
		}
		from, to := enc.Offset(t, Position{line, char}), enc.Offset(t, Position{line, char + int(part[2])})
		if from >= to || int(part[3]) >= len(s.Types) {
			continue
		}
		set, ok := mods[part[4]]
		if !ok {
			for i, name := range s.Modifiers {
				if i < 32 && part[4]&(1<<i) != 0 {
					set = append(set, name)
				}
			}
			mods[part[4]] = set
		}
		out = append(out, Token{from, to, s.Types[part[3]], set})
	}
	return out
}
