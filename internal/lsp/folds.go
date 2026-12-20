package lsp

import (
	"encoding/json"
	"math"
)

// ParseFolds reads the reply to foldingRange. One that has only lines is from the end
// of the first to the end of the last.
func ParseFolds(data json.RawMessage) ([]Range, error) {
	var all []struct {
		StartLine      int  `json:"startLine"`
		StartCharacter *int `json:"startCharacter"`
		EndLine        int  `json:"endLine"`
		EndCharacter   *int `json:"endCharacter"`
	}
	if len(data) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	column := func(c *int) int {
		if c == nil {
			return math.MaxInt32 // past the end, which is taken for that
		}
		return *c
	}
	var out []Range
	for _, f := range all {
		out = append(out, Range{Position{f.StartLine, column(f.StartCharacter)}, Position{f.EndLine, column(f.EndCharacter)}})
	}
	return out, nil
}
