package lsp

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/text"
)

// The types of the protocol are written by hand, and only those in use.

// Position is a place in a text. What Character counts depends on the encoding
// that was agreed on.
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// Range is the text from Start up to End.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// ContentChange is a change to a document. Without a range it is all of it.
type ContentChange struct {
	Range *Range `json:"range,omitempty"`
	Text  string `json:"text"`
}

type textDocument struct {
	URI        string  `json:"uri"`
	LanguageID string  `json:"languageId,omitempty"`
	Version    *int    `json:"version,omitempty"`
	Text       *string `json:"text,omitempty"`
}

type didOpen struct {
	TextDocument textDocument `json:"textDocument"`
}

type didChange struct {
	TextDocument   textDocument    `json:"textDocument"`
	ContentChanges []ContentChange `json:"contentChanges"`
}

type didSave struct {
	TextDocument textDocument `json:"textDocument"`
	Text         *string      `json:"text,omitempty"`
}

type didClose struct {
	TextDocument textDocument `json:"textDocument"`
}

type folder struct {
	URI  string `json:"uri"`
	Name string `json:"name"`
}

// syncKind is how a server wants to hear of changes.
type syncKind int

const (
	syncNone syncKind = iota
	syncFull
	syncIncremental
)

// capabilities is what a server can do.
type capabilities struct {
	encoding  Encoding
	openClose bool
	change    syncKind
	save      bool
	saveText  bool // with the text
	provides  map[string]bool
	options   map[string]featureOptions
	pulls     []Pull // the diagnostics to ask for
	willSave  bool
	waitSave  bool // whether it has changes to make before a file is written
	// raw has all that it said, by capability or by the method registered.
	raw   map[string]json.RawMessage
	files map[string]json.RawMessage // what is done to files, such as willRename
}

// featureOptions is what a server says of something that it can do.
type featureOptions struct {
	Triggers []string `json:"triggerCharacters"`
	Commit   []string `json:"allCommitCharacters"`
	Commands []string `json:"commands"`
	// These two are the same for onTypeFormatting.
	First   string   `json:"firstTriggerCharacter"`
	More    []string `json:"moreTriggerCharacter"`
	Resolve bool     `json:"resolveProvider"`
	Prepare bool     `json:"prepareProvider"`
}

// and returns what a server can do that has said both: it can register a method more than
// once, and each time only with what is new.
func (o featureOptions) and(p featureOptions) featureOptions {
	out := featureOptions{
		Triggers: slices.Concat(o.Triggers, p.Triggers),
		Commit:   slices.Concat(o.Commit, p.Commit),
		Commands: slices.Concat(o.Commands, p.Commands),
		First:    o.First,
		More:     slices.Concat(o.More, p.More),
		Resolve:  o.Resolve || p.Resolve,
		Prepare:  o.Prepare || p.Prepare,
	}
	if out.First == "" {
		out.First = p.First
	} else if p.First != "" {
		out.More = append(out.More, p.First)
	}
	return out
}

// parseCapabilities reads the reply to initialize.
func parseCapabilities(data json.RawMessage) (capabilities, error) {
	var reply struct {
		Capabilities struct {
			PositionEncoding string          `json:"positionEncoding"`
			TextDocumentSync json.RawMessage `json:"textDocumentSync"`
			Workspace        struct {
				Files map[string]json.RawMessage `json:"fileOperations"`
			} `json:"workspace"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return capabilities{}, err
	}
	c := capabilities{encoding: UTF16, provides: map[string]bool{}, options: map[string]featureOptions{}, raw: map[string]json.RawMessage{}, files: reply.Capabilities.Workspace.Files}
	var all struct {
		Capabilities map[string]json.RawMessage `json:"capabilities"`
	}
	if err := json.Unmarshal(data, &all); err != nil {
		return capabilities{}, err
	}
	for name, v := range all.Capabilities {
		c.raw[name] = v
		c.provides[name] = string(v) != "false" && string(v) != "null"
		var o featureOptions
		if json.Unmarshal(v, &o) == nil {
			c.options[name] = o
		}
	}
	if c.provides["diagnosticProvider"] {
		c.addPull(c.raw["diagnosticProvider"])
	}
	if reply.Capabilities.PositionEncoding == "utf-8" {
		c.encoding = UTF8
	}
	sync := reply.Capabilities.TextDocumentSync
	if len(sync) == 0 || string(sync) == "null" {
		return c, nil
	}
	// It is only a number in servers that are old, which hear of everything.
	if json.Unmarshal(sync, &c.change) == nil {
		c.openClose, c.save = c.change != syncNone, c.change != syncNone
		return c, nil
	}
	var options struct {
		OpenClose bool            `json:"openClose"`
		Change    syncKind        `json:"change"`
		Save      json.RawMessage `json:"save"`
		WillSave  bool            `json:"willSave"`
		WaitSave  bool            `json:"willSaveWaitUntil"`
	}
	if err := json.Unmarshal(sync, &options); err != nil {
		return c, err
	}
	c.openClose, c.change = options.OpenClose, options.Change
	c.willSave, c.waitSave = options.WillSave, options.WaitSave
	switch s := string(options.Save); s {
	case "", "null", "false":
	case "true":
		c.save = true
	default:
		var save struct {
			IncludeText bool `json:"includeText"`
		}
		if err := json.Unmarshal(options.Save, &save); err != nil {
			return c, err
		}
		c.save, c.saveText = true, save.IncludeText
	}
	return c, nil
}

// Encoding is what the characters of a position are.
type Encoding int

const (
	// UTF16 is what every server knows, and what it is if nothing is said.
	UTF16 Encoding = iota
	// UTF8 counts bytes, as heka does.
	UTF8
)

// Position returns where an offset is.
func (e Encoding) Position(t text.Rope, off int) Position {
	line := t.Line(off)
	start := t.LineStart(line)
	if e == UTF8 {
		return Position{line, off - start}
	}
	return Position{line, t.UTF16(off) - t.UTF16(start)}
}

// Offset returns the offset of a position. One past the end of a line or of the
// text, which the protocol allows, is at that end.
func (e Encoding) Offset(t text.Rope, p Position) int {
	if p.Line < 0 {
		return 0
	}
	if p.Line >= t.Lines() {
		return t.Len()
	}
	start, end := t.LineStart(p.Line), t.LineEnd(p.Line)
	char := min(max(p.Character, 0), end-start) // before it is added to anything, as some send the largest number there is
	if e == UTF8 {
		off := start + char
		for off > start && off < t.Len() && !utf8.RuneStart(t.Byte(off)) {
			off--
		}
		return off
	}
	units := t.UTF16(start) + char
	if units >= t.UTF16(end) {
		return end
	}
	return t.UTF16Offset(units)
}

// changes returns a change to old as the protocol has it. They are made one
// after the other, so the last comes first: then none moves those still to come,
// and all can have their place in the old text.
func (e Encoding) changes(old text.Rope, c edit.ChangeSet) []ContentChange {
	var out []ContentChange
	for ch := range c.Changes() {
		r := Range{e.Position(old, ch.From), e.Position(old, ch.To)}
		out = append(out, ContentChange{&r, ch.Text})
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// URI returns the name that a file has in the protocol.
func URI(path string) string {
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// Path returns the file that a URI is for. ok is false if it is not for one. That of a directory
// can end with a slash, which is left out.
func Path(uri string) (path string, ok bool) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" || !strings.HasPrefix(u.Path, "/") {
		return "", false
	}
	return filepath.Clean(u.Path), true
}

// languageID returns the name that the protocol has for a language of heka's.
func languageID(name string) string {
	if l := syntax.Lookup(name); l != nil {
		return l.ID()
	}
	return name
}
