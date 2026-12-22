package config

import (
	"fmt"

	"github.com/jfetkotto/heka/internal/term"
)

// SplitLines are the lines between views.
type SplitLines struct {
	// Stacked has them between views one above the other as well. These have a status line
	// between them already, so that not everyone wants to give a row for it.
	Stacked bool     `toml:"stacked"`
	Size    LineSize `toml:"size"`
	// Colour is empty for that of the theme: see Own.
	Colour string `toml:"colour"`
}

// Own returns the colour that was set, and whether there is one.
func (l SplitLines) Own() (c term.Color, ok bool, err error) {
	if l.Colour == "" {
		return 0, false, nil
	}
	c, err = parseColour(l.Colour, namedColours)
	return c, err == nil, err
}

// LineSize is how thick a line is. A terminal has no other sizes than those of its symbols.
type LineSize int

const (
	LineThin LineSize = iota
	LineThick
	LineBlock
)

func (s *LineSize) UnmarshalText(b []byte) error {
	switch string(b) {
	case "thin":
		*s = LineThin
	case "thick":
		*s = LineThick
	case "block":
		*s = LineBlock
	default:
		return fmt.Errorf("%q is not a size of a line: use thin, thick or block", b)
	}
	return nil
}
