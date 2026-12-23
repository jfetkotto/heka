package lsp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Location is a part of a file.
type Location struct {
	Path  string
	Range Range
}

// ParseLocations reads where a name is defined or used, in any of the forms that
// servers have for it. Places that are not in files, as some are in an archive, are left
// out: it is an error only if there are no others.
func ParseLocations(data json.RawMessage) ([]Location, error) {
	type location struct {
		URI    string `json:"uri"`
		Range  Range  `json:"range"`
		Target string `json:"targetUri"`
		// The other range it has is all of a function and not just its name.
		Selection Range `json:"targetSelectionRange"`
	}
	list, err := listOf[location](data)
	if err != nil {
		return nil, err
	}
	var out []Location
	elsewhere := ""
	for _, l := range list {
		if l.Target != "" {
			l.URI, l.Range = l.Target, l.Selection
		}
		path, ok := Path(l.URI)
		if !ok {
			elsewhere = l.URI
			continue
		}
		out = append(out, Location{path, l.Range})
	}
	if len(out) == 0 && elsewhere != "" {
		return nil, fmt.Errorf("it is not in a file but in %s", elsewhere)
	}
	return out, nil
}

// listOf reads a list, or what is the only thing in one, or null.
func listOf[T any](data json.RawMessage) (out []T, err error) {
	data = bytes.TrimSpace(data)
	if len(data) > 0 && data[0] == '{' {
		out = make([]T, 1)
		return out, json.Unmarshal(data, &out[0])
	}
	if len(data) == 0 {
		return nil, nil
	}
	return out, json.Unmarshal(data, &out)
}

// Symbol is something that has a name in a file.
type Symbol struct {
	Name   string
	Detail string // such as its type, or what it is in
	Kind   string
	Depth  int    // how many others it is in
	Path   string // or "" if it is in the file that was asked about
	Range  Range  // of the name
	Whole  Range  // of all that it is
}

var symbolKinds = []string{"", "file", "module", "namespace", "package", "class", "method", "property", "field", "constructor", "enum",
	"interface", "function", "variable", "constant", "string", "number", "boolean", "array", "object", "key", "null", "enum member",
	"struct", "event", "operator", "type parameter"}

type symbol struct {
	Name      string `json:"name"`
	Detail    string `json:"detail"`
	Container string `json:"containerName"`
	Kind      int    `json:"kind"`
	Range     Range  `json:"range"`
	Selection Range  `json:"selectionRange"`
	Location  *struct {
		URI   string `json:"uri"`
		Range Range  `json:"range"`
	} `json:"location"`
	Children []symbol `json:"children"`
}

// ParseSymbols reads the symbols of a file or a project. Those in others come
// right after what they are in.
func ParseSymbols(data json.RawMessage) ([]Symbol, error) {
	list, err := listOf[symbol](data)
	if err != nil {
		return nil, err
	}
	var out []Symbol
	var add func(list []symbol, depth int)
	add = func(list []symbol, depth int) {
		for _, s := range list {
			o := Symbol{Name: oneLine(s.Name), Detail: oneLine(s.Detail), Depth: depth, Range: s.Selection, Whole: s.Range}
			if s.Kind > 0 && s.Kind < len(symbolKinds) {
				o.Kind = symbolKinds[s.Kind]
			}
			if s.Location != nil {
				path, ok := Path(s.Location.URI)
				if !ok {
					continue
				}
				o.Path, o.Range, o.Whole, o.Detail = path, s.Location.Range, s.Location.Range, oneLine(s.Container)
			}
			out = append(out, o)
			add(s.Children, depth+1)
		}
	}
	add(list, 0)
	return out, nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// Hover is what a server says about a place in a text.
type Hover struct {
	Text  string
	Plain bool // or else it is Markdown
}

// ParseHover reads the reply to a hover. The text is empty if there is none.
func ParseHover(data json.RawMessage) (Hover, error) {
	var reply struct {
		Contents json.RawMessage `json:"contents"`
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return Hover{}, err
	}
	type content struct {
		Kind     string `json:"kind"`
		Language string `json:"language"`
		Value    string `json:"value"`
	}
	contents := bytes.TrimSpace(reply.Contents)
	if len(contents) > 0 && contents[0] == '"' {
		contents = append(append([]byte{'['}, contents...), ']')
	}
	list, err := listOf[json.RawMessage](contents)
	if err != nil {
		return Hover{}, err
	}
	var parts []string
	plain := false
	for _, data := range list {
		var c content
		if json.Unmarshal(data, &c.Value) != nil { // a string is Markdown
			if err := json.Unmarshal(data, &c); err != nil {
				return Hover{}, err
			}
		}
		plain = plain || c.Kind == "plaintext"
		if c.Language != "" {
			c.Value = "```" + c.Language + "\n" + c.Value + "\n```"
		}
		if strings.TrimSpace(c.Value) != "" {
			parts = append(parts, c.Value)
		}
	}
	return Hover{strings.ReplaceAll(strings.Join(parts, "\n\n---\n\n"), "\r\n", "\n"), plain}, nil
}
