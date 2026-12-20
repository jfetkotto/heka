package lsp

import "encoding/json"

// Colour is a colour in a text, with parts from 0 to 1.
type Colour struct {
	Red   float64 `json:"red"`
	Green float64 `json:"green"`
	Blue  float64 `json:"blue"`
	Alpha float64 `json:"alpha"`
}

// On returns how it looks on a background, as far as it can be seen through. ok is
// whether that is known: else it is taken to be black.
func (c Colour) On(r, g, b uint8, ok bool) (uint8, uint8, uint8) {
	if !ok {
		r, g, b = 0, 0, 0
	}
	part := func(x float64, under uint8) uint8 {
		a := min(max(c.Alpha, 0), 1)
		return uint8(min(max(x, 0), 1)*255*a + float64(under)*(1-a) + 0.5)
	}
	return part(c.Red, r), part(c.Green, g), part(c.Blue, b)
}

// ColourAt is where one is written.
type ColourAt struct {
	Range  Range  `json:"range"`
	Colour Colour `json:"color"`
}

// ParseColours reads the answer to textDocument/documentColor.
func ParseColours(data json.RawMessage) (out []ColourAt, err error) {
	return out, json.Unmarshal(data, &out)
}

// Notation is a way to write a colour.
type Notation struct {
	Label string     `json:"label"`
	Edit  *TextEdit  `json:"textEdit"` // or nil, for the label to go there
	More  []TextEdit `json:"additionalTextEdits"`
}

// ParseNotations reads the answer to textDocument/colorPresentation.
func ParseNotations(data json.RawMessage) (out []Notation, err error) {
	return out, json.Unmarshal(data, &out)
}

// Use is a place where the name that was asked about is used.
type Use struct {
	Range Range
	Write bool // whether it gets a value there
}

// ParseUses reads the answer to textDocument/documentHighlight.
func ParseUses(data json.RawMessage) ([]Use, error) {
	var all []struct {
		Range Range `json:"range"`
		Kind  int   `json:"kind"`
	}
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	var out []Use
	for _, u := range all {
		out = append(out, Use{u.Range, u.Kind == 3})
	}
	return out, nil
}
