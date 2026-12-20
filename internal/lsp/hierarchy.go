package lsp

import "encoding/json"

// HierarchyItem is a function that calls others, or a type that has others above
// or below it.
type HierarchyItem struct {
	Name, Detail, Kind string
	Path               string // or "" if it is not in a file
	Range              Range  // of the name
	// Raw is all of it, to ask the server for what is next to it.
	Raw json.RawMessage
	// Calls are where the one calls the other. They are in the file of the one
	// that does.
	Calls []Range
}

func parseHierarchyItem(raw json.RawMessage) (HierarchyItem, error) {
	var s struct {
		symbol
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return HierarchyItem{}, err
	}
	out := HierarchyItem{Name: oneLine(s.Name), Detail: oneLine(s.Detail), Range: s.Selection, Raw: raw}
	if s.Kind > 0 && s.Kind < len(symbolKinds) {
		out.Kind = symbolKinds[s.Kind]
	}
	out.Path, _ = Path(s.URI)
	return out, nil
}

// ParseHierarchy reads items, or calls, which have an item in them.
func ParseHierarchy(data json.RawMessage) ([]HierarchyItem, error) {
	list, err := listOf[json.RawMessage](data)
	if err != nil {
		return nil, err
	}
	var out []HierarchyItem
	for _, raw := range list {
		var call struct {
			From   json.RawMessage `json:"from"`
			To     json.RawMessage `json:"to"`
			Ranges []Range         `json:"fromRanges"`
		}
		if err := json.Unmarshal(raw, &call); err != nil {
			return nil, err
		}
		if call.From != nil {
			raw = call.From
		} else if call.To != nil {
			raw = call.To
		}
		item, err := parseHierarchyItem(raw)
		if err != nil {
			return nil, err
		}
		item.Calls = call.Ranges
		out = append(out, item)
	}
	return out, nil
}
