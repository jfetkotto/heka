package config

import (
	"fmt"
	"slices"
)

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
	if name := e.SplitLines.Colour; name != "" && !slices.Contains(Messages, name) {
		if _, err := t.Colour(name); err != nil {
			return fmt.Errorf("editor.split-lines.colour: %w", err)
		}
	}
	words, err := e.Todo()
	if err != nil {
		return err
	}
	for _, w := range words {
		if slices.Contains(Messages, w.Colour) {
			continue
		}
		if _, err := t.Colour(w.Colour); err != nil {
			return fmt.Errorf("editor.todo-words: %w", err)
		}
	}
	return nil
}

// LineSize is how thick a line is. A terminal has no other sizes than those of its symbols.
type LineSize int

const (
	LineThin LineSize = iota
	LineThick
)

func (s *LineSize) UnmarshalText(b []byte) error {
	switch string(b) {
	case "thin":
		*s = LineThin
	case "thick":
		*s = LineThick
	default:
		return fmt.Errorf("%q is not a size of a line: use thin or thick", b)
	}
	return nil
}
