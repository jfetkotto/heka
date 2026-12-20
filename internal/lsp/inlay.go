package lsp

import (
	"encoding/json"
	"strings"
)

// InlayKind is what an inlay hint is about.
type InlayKind int

const (
	InlayType InlayKind = iota + 1 // and 0 if the server does not say
	InlayParameter
)

// InlayHint is something that a server would have shown in a text, such as the
// type of a variable for which none is written.
type InlayHint struct {
	At    Position
	Label string
	Kind  InlayKind
	// Left and Right are whether there is to be a space on that side of it.
	Left, Right bool
	// Edits are what makes it a part of the text, or nil.
	Edits []TextEdit
	// Raw is all of it, to ask the server for the rest.
	Raw json.RawMessage
}

// ParseInlayHints reads the answer to textDocument/inlayHint.
func ParseInlayHints(data json.RawMessage) ([]InlayHint, error) {
	var all []json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	var out []InlayHint
	for _, raw := range all {
		h, err := ParseInlayHint(raw)
		if err != nil {
			return nil, err
		}
		if h.Label != "" {
			out = append(out, h)
		}
	}
	return out, nil
}

// ParseInlayHint reads one, as inlayHint/resolve gives it.
func ParseInlayHint(raw json.RawMessage) (InlayHint, error) {
	var h struct {
		Position Position        `json:"position"`
		Label    json.RawMessage `json:"label"` // a string, or parts of one
		Kind     InlayKind       `json:"kind"`
		Left     bool            `json:"paddingLeft"`
		Right    bool            `json:"paddingRight"`
		Edits    json.RawMessage `json:"textEdits"`
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		return InlayHint{}, err
	}
	out := InlayHint{At: h.Position, Kind: h.Kind, Left: h.Left, Right: h.Right, Raw: raw}
	if json.Unmarshal(h.Label, &out.Label) != nil {
		var parts []struct {
			Value string `json:"value"`
		}
		if err := json.Unmarshal(h.Label, &parts); err != nil {
			return InlayHint{}, err
		}
		var sb strings.Builder
		for _, p := range parts {
			sb.WriteString(p.Value)
		}
		out.Label = sb.String()
	}
	// It has one line to be in.
	out.Label = strings.Join(strings.Fields(out.Label), " ")
	if len(h.Edits) > 0 {
		var err error
		if out.Edits, err = ParseTextEdits(h.Edits); err != nil {
			return InlayHint{}, err
		}
	}
	return out, nil
}
