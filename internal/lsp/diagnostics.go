package lsp

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Severity is how bad something is. Less is worse.
type Severity int

const (
	Error Severity = iota + 1
	Warning
	Info
	Hint
)

func (s Severity) String() string {
	return [...]string{"", "error", "warning", "info", "hint"}[s]
}

// Diagnostic is something that a server found in a file.
type Diagnostic struct {
	Range       Range
	Severity    Severity
	Message     string
	Code        string // the server's name for this kind, or ""
	Unnecessary bool   // such as what is not used
	Deprecated  bool
	// Raw is all of it, to ask the server what can be done about it.
	Raw json.RawMessage
}

// Diagnostics is all that a server has found in a file. It takes the place of
// what it said of the file before.
type Diagnostics struct {
	Path string
	// Version is that of the document which it is about, or nil if the server
	// does not say.
	Version *int
	List    []Diagnostic
}

// ParseDiagnostics reads what textDocument/publishDiagnostics comes with.
func ParseDiagnostics(data json.RawMessage) (Diagnostics, error) {
	var p struct {
		URI         string            `json:"uri"`
		Version     *int              `json:"version"`
		Diagnostics []json.RawMessage `json:"diagnostics"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return Diagnostics{}, err
	}
	path, ok := Path(p.URI)
	if !ok {
		return Diagnostics{}, fmt.Errorf("it is not about a file but about %s", p.URI)
	}
	out := Diagnostics{Path: path, Version: p.Version}
	for _, raw := range p.Diagnostics {
		var d struct {
			Range    Range           `json:"range"`
			Severity Severity        `json:"severity"`
			Message  string          `json:"message"`
			Code     json.RawMessage `json:"code"` // a string or a number
			Tags     []int           `json:"tags"`
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			return Diagnostics{}, err
		}
		o := Diagnostic{Range: d.Range, Severity: d.Severity, Message: strings.TrimSpace(d.Message), Raw: raw}
		if o.Severity < Error || o.Severity > Hint {
			o.Severity = Error // it can be left out, and is best not missed then
		}
		if json.Unmarshal(d.Code, &o.Code) != nil && string(d.Code) != "null" {
			o.Code = string(d.Code)
		}
		for _, t := range d.Tags {
			o.Unnecessary = o.Unnecessary || t == 1
			o.Deprecated = o.Deprecated || t == 2
		}
		out.List = append(out.List, o)
	}
	return out, nil
}
