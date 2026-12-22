package config

import "fmt"

// SplitLines are the lines between views.
type SplitLines struct {
	// Vertical has them between views side by side, and beside the explorer.
	Vertical bool `toml:"vertical"`
	// Horizontal has them between views one above the other. These have a status line
	// between them already, so that not everyone wants to give a row for it.
	Horizontal bool     `toml:"horizontal"`
	Size       LineSize `toml:"size"`
	// Colour is the name of one of the theme, or empty for the one that it has for these
	// lines. See Theme.Colour.
	Colour string `toml:"colour"`
}

// CheckTheme returns an error for a setting that names something the theme does not have.
func (e *Editor) CheckTheme(t *Theme) error {
	if e.SplitLines.Colour == "" {
		return nil
	}
	if _, err := t.Colour(e.SplitLines.Colour); err != nil {
		return fmt.Errorf("editor.split-lines.colour: %w", err)
	}
	return nil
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
