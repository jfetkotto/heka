package lsp

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// FileEdit is what is to be changed in one file.
type FileEdit struct {
	Path string
	// Version is that of the document which the ranges are in, or nil if the
	// server does not say.
	Version *int
	Edits   []TextEdit
	// Op is what is to be done to the file itself: create, rename, delete or
	// nothing.
	Op string
	To string // the new path, for rename
	// Overwrite and Ignore are what to do if there is a file already where there is
	// to be one, or none to delete. Without either it is an error.
	Overwrite, Ignore bool
	Recursive         bool // to delete a directory with what is in it
}

// ParseWorkspaceEdit reads changes to files. What heka cannot do is an error, so
// that nothing is ever done by half.
func ParseWorkspaceEdit(data json.RawMessage) ([]FileEdit, error) {
	var p struct {
		Changes   map[string][]TextEdit `json:"changes"`
		Documents []struct {
			Kind    string `json:"kind"` // of something else than an edit
			URI     string `json:"uri"`
			Old     string `json:"oldUri"`
			New     string `json:"newUri"`
			Options struct {
				Overwrite bool `json:"overwrite"`
				Exists    bool `json:"ignoreIfExists"`
				Missing   bool `json:"ignoreIfNotExists"`
				Recursive bool `json:"recursive"`
			} `json:"options"`
			TextDocument struct {
				URI     string `json:"uri"`
				Version *int   `json:"version"`
			} `json:"textDocument"`
			Edits []TextEdit `json:"edits"`
		} `json:"documentChanges"`
	}
	if len(data) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	var out []FileEdit
	add := func(uri string, f FileEdit) error {
		path, ok := Path(uri)
		if !ok {
			return fmt.Errorf("it is not a file that is to change but %s", uri)
		}
		f.Path = path
		// All of the edits of a file are to be made at once, if they are for the
		// same text. They are not if the file was moved or replaced in between.
		for i, o := range slices.Backward(out) {
			if f.Op != "" || o.Op != "" && (touches(o.Path, path) || touches(o.To, path)) {
				break
			}
			if o.Op == "" && o.Path == path {
				if f.Version != nil && o.Version != nil && *f.Version != *o.Version {
					return fmt.Errorf("there are changes to two versions of %s", path)
				}
				if f.Version != nil {
					out[i].Version = f.Version
				}
				out[i].Edits = append(o.Edits, f.Edits...)
				return nil
			}
		}
		out = append(out, f)
		return nil
	}
	for _, d := range p.Documents {
		var err error
		switch d.Kind {
		case "":
			err = add(d.TextDocument.URI, FileEdit{Version: d.TextDocument.Version, Edits: d.Edits})
		case "create", "delete":
			err = add(d.URI, FileEdit{Op: d.Kind, Overwrite: d.Options.Overwrite, Ignore: d.Options.Exists || d.Options.Missing, Recursive: d.Options.Recursive})
		case "rename":
			to, ok := Path(d.New)
			if !ok {
				return nil, fmt.Errorf("it is not a file that is to be made but %s", d.New)
			}
			err = add(d.Old, FileEdit{Op: d.Kind, To: to, Overwrite: d.Options.Overwrite, Ignore: d.Options.Exists})
		default:
			err = fmt.Errorf("heka does not know how to %s a file", d.Kind)
		}
		if err != nil {
			return nil, err
		}
	}
	if len(p.Documents) > 0 {
		return out, nil
	}
	for _, uri := range slices.Sorted(maps.Keys(p.Changes)) {
		if err := add(uri, FileEdit{Edits: p.Changes[uri]}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// touches reports whether something done to a file or directory is done to path too.
func touches(what, path string) bool {
	return what != "" && (path == what || strings.HasPrefix(path, strings.TrimSuffix(what, string(filepath.Separator))+string(filepath.Separator)))
}

// ParseTextEdits reads the reply to formatting.
func ParseTextEdits(data json.RawMessage) (out []TextEdit, err error) {
	if len(data) == 0 {
		return nil, nil
	}
	return out, json.Unmarshal(data, &out)
}

// Command is something that a server does when told to.
type Command struct {
	Name      string            `json:"command"`
	Arguments []json.RawMessage `json:"arguments,omitempty"`
}

// Action is something that a server offers to do about a part of a text.
type Action struct {
	Title     string
	Kind      string // such as quickfix or refactor.extract.function
	Preferred bool
	Edit      json.RawMessage // or nil
	Command   *Command        // to be run after Edit, or nil
	Raw       json.RawMessage // all of it, to ask the server for the edit
}

// ParseActions reads the reply to codeAction, without what cannot be done now.
func ParseActions(data json.RawMessage) ([]Action, error) {
	list, err := listOf[json.RawMessage](data)
	if err != nil {
		return nil, err
	}
	var out []Action
	for _, raw := range list {
		a, disabled, err := parseAction(raw)
		if err != nil {
			return nil, err
		}
		if !disabled {
			out = append(out, a)
		}
	}
	return out, nil
}

// ParseAction reads one of them, as codeAction/resolve replies with.
func ParseAction(data json.RawMessage) (Action, error) {
	a, _, err := parseAction(data)
	return a, err
}

func parseAction(data json.RawMessage) (a Action, disabled bool, err error) {
	var p struct {
		Title     string          `json:"title"`
		Kind      string          `json:"kind"`
		Preferred bool            `json:"isPreferred"`
		Edit      json.RawMessage `json:"edit"`
		Command   json.RawMessage `json:"command"`
		Disabled  *struct{}       `json:"disabled"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return Action{}, false, err
	}
	a = Action{Title: oneLine(p.Title), Kind: p.Kind, Preferred: p.Preferred, Edit: p.Edit, Raw: data}
	if string(a.Edit) == "null" {
		a.Edit = nil
	}
	if len(p.Command) > 0 && string(p.Command) != "null" {
		// It can be a command itself, where this is its name.
		from := p.Command
		if p.Command[0] == '"' {
			from = data
		}
		a.Command = &Command{}
		if err := json.Unmarshal(from, a.Command); err != nil {
			return Action{}, false, err
		}
	}
	return a, p.Disabled != nil, nil
}

// Renameable is what a server says before something gets another name.
type Renameable struct {
	Range *Range // or nil if it is the word at the cursor
	Name  string // or "" if it is what is in Range
}

// ParseRenameable reads the reply to prepareRename. It returns nil if there is
// nothing that can have another name.
func ParseRenameable(data json.RawMessage) (*Renameable, error) {
	var p *struct {
		Range       *Range    `json:"range"`
		Placeholder string    `json:"placeholder"`
		Start       *Position `json:"start"` // it can be only the range
		End         *Position `json:"end"`
		Default     bool      `json:"defaultBehavior"`
	}
	if err := json.Unmarshal(data, &p); err != nil || p == nil {
		return nil, err
	}
	out := &Renameable{Range: p.Range, Name: p.Placeholder}
	if p.Start != nil && p.End != nil {
		out.Range = &Range{Start: *p.Start, End: *p.End}
	}
	if out.Range == nil && !p.Default {
		return nil, nil
	}
	return out, nil
}
