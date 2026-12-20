package lsp

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/sourcegraph/jsonrpc2"
)

// Pull is a set of diagnostics that a server only gives when asked. It can have
// several, told apart by ID.
type Pull struct {
	ID string `json:"identifier"`
	// InterFile is set if a change to one file can change what there is in others.
	InterFile bool `json:"interFileDependencies"`
	// Workspace is set if it can be asked about all files at once.
	Workspace bool `json:"workspaceDiagnostics"`
}

// addPull adds what a server says of its diagnostics.
func (c *capabilities) addPull(options json.RawMessage) {
	var p Pull
	if json.Unmarshal(options, &p) != nil {
		return
	}
	c.pulls = slices.DeleteFunc(slices.Clone(c.pulls), func(o Pull) bool { return o.ID == p.ID })
	c.pulls = append(c.pulls, p)
}

// Pulls returns the diagnostics that the server is to be asked for.
func (c *Client) Pulls() []Pull { return c.can().pulls }

// Report is the answer about one file.
type Report struct {
	Path      string
	Version   *int // that it is about, if the server says so
	ID        string
	Unchanged bool // since the report that had the ID which was given
	List      []Diagnostic
}

type report struct {
	URI     string            `json:"uri"`
	Version *int              `json:"version"`
	Kind    string            `json:"kind"`
	ID      string            `json:"resultId"`
	Items   []json.RawMessage `json:"items"`
	Related map[string]report `json:"relatedDocuments"`
}

func (r report) parse(uri string) (Report, bool, error) {
	path, ok := Path(uri)
	if !ok {
		return Report{}, false, nil // there is nowhere to show it
	}
	list, err := parseDiagnostics(r.Items)
	return Report{path, r.Version, r.ID, r.Kind == "unchanged", list}, true, err
}

// ParseReport reads the answer to textDocument/diagnostic for a document, and what
// it says of others on the way. The document's own is the first.
func ParseReport(uri string, data json.RawMessage) ([]Report, error) {
	var all report
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	own, ok, err := all.parse(uri)
	if err != nil || !ok {
		return nil, err
	}
	out := []Report{own}
	for _, name := range slices.Sorted(maps.Keys(all.Related)) {
		r, ok, err := all.Related[name].parse(name)
		if err != nil {
			return nil, err
		}
		if ok && r.Path != own.Path {
			out = append(out, r)
		}
	}
	return out, nil
}

// ParseWorkspaceReport reads the answer to workspace/diagnostic.
func ParseWorkspaceReport(data json.RawMessage) ([]Report, error) {
	var all struct {
		Items []report `json:"items"`
	}
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	var out []Report
	for _, r := range all.Items {
		p, ok, err := r.parse(r.URI)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, p)
		}
	}
	return out, nil
}

// These are said by a server that would have an answer at another time.
const (
	contentModified = -32801
	serverCancelled = -32802
)

// AskAgain reports whether an error only means that the server had no time for an
// answer, and wants to be asked again.
func AskAgain(err error) bool {
	var reply *jsonrpc2.Error
	if !errors.As(err, &reply) || reply.Code != contentModified && reply.Code != serverCancelled {
		return false
	}
	var data struct {
		Again *bool `json:"retriggerRequest"`
	}
	if reply.Data != nil && json.Unmarshal(*reply.Data, &data) == nil && data.Again != nil {
		return *data.Again
	}
	return true
}
