package config

import "fmt"

// Bufferline has the line above the text that shows which files are open.
type Bufferline struct {
	Show ShowBufferline `toml:"show"`
	// The separators are as those of the status line: the first go where
	// backgrounds differ, so around the file in view, and the others between
	// the rest.
	SectionSeparators   SectionSeparators   `toml:"section-separators"`
	ComponentSeparators ComponentSeparators `toml:"component-separators"`
}

// ShowBufferline says when there is a buffer line, written as always, multiple
// or never. It is not a string since those are read without UnmarshalText.
type ShowBufferline int

const (
	BufferlineNever    ShowBufferline = iota
	BufferlineMultiple                // if more than one file is open
	BufferlineAlways
)

func (s *ShowBufferline) UnmarshalText(b []byte) error {
	switch string(b) {
	case "always":
		*s = BufferlineAlways
	case "multiple":
		*s = BufferlineMultiple
	case "never":
		*s = BufferlineNever
	default:
		return fmt.Errorf("%q does not say when to show it: there are always, multiple and never", b)
	}
	return nil
}

func defaultBufferline() Bufferline {
	return Bufferline{Show: BufferlineMultiple, ComponentSeparators: ComponentSeparators{Left: "│", Right: "│"}}
}
