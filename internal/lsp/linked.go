package lsp

import "encoding/json"

// ParseLinked reads the reply to linkedEditingRange: places that have the same
// text, and a pattern for what this can become, or "".
func ParseLinked(data json.RawMessage) ([]Range, string, error) {
	var p struct {
		Ranges  []Range `json:"ranges"`
		Pattern string  `json:"wordPattern"`
	}
	if len(data) == 0 {
		return nil, "", nil
	}
	err := json.Unmarshal(data, &p)
	return p.Ranges, p.Pattern, err
}

// ParseSelectionRanges reads the reply to selectionRange: for each position that it
// was asked for the ranges around that, from the innermost out.
func ParseSelectionRanges(data json.RawMessage) ([][]Range, error) {
	type nested struct {
		Range  Range   `json:"range"`
		Parent *nested `json:"parent"`
	}
	var all []*nested
	if len(data) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	out := make([][]Range, len(all))
	for i, n := range all {
		for ; n != nil; n = n.Parent {
			out[i] = append(out[i], n.Range)
		}
	}
	return out, nil
}
