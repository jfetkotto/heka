package lsp

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
)

// Link is a part of a text that leads to somewhere else.
type Link struct {
	Range  Range  `json:"range"`
	Target string `json:"target"` // a URI, or "" if the server is to be asked for it
	// Raw is all of it, to do that.
	Raw json.RawMessage `json:"-"`
}

// ParseLinks reads the reply to documentLink.
func ParseLinks(data json.RawMessage) ([]Link, error) {
	list, err := listOf[json.RawMessage](data)
	if err != nil {
		return nil, err
	}
	var out []Link
	for _, raw := range list {
		l, err := ParseLink(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

// ParseLink reads one, as documentLink/resolve gives it.
func ParseLink(raw json.RawMessage) (Link, error) {
	l := Link{Raw: raw}
	err := json.Unmarshal(raw, &l)
	return l, err
}

var lineFragment = regexp.MustCompile(`^L?(\d+)(?:,(\d+))?`)

// LinePlace returns the line and column that the end of a URI names, as in
// file:///a#L12,3. Both are from 0.
func LinePlace(uri string) (line, col int) {
	u, err := url.Parse(uri)
	if err != nil {
		return 0, 0
	}
	if m := lineFragment.FindStringSubmatch(u.Fragment); m != nil {
		line, _ = strconv.Atoi(m[1])
		col, _ = strconv.Atoi(m[2])
	}
	return max(line-1, 0), max(col-1, 0)
}
