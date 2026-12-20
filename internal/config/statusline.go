package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Statusline has what the status line shows. As in lualine, sections a, b and
// c are on the left, and x, y and z on the right. a and z have the colour of
// the mode.
type Statusline struct {
	SectionSeparators   SectionSeparators   `toml:"section-separators"`
	ComponentSeparators ComponentSeparators `toml:"component-separators"`

	A []Component `toml:"a"`
	B []Component `toml:"b"`
	C []Component `toml:"c"`
	X []Component `toml:"x"`
	Y []Component `toml:"y"`
	Z []Component `toml:"z"`
}

func defaultStatusline() Statusline {
	return Statusline{
		SectionSeparators: SectionSeparators{Left: "", Right: ""},
		// Not one that a font has to be made for.
		ComponentSeparators: ComponentSeparators{Left: "│", Right: "│"},

		A: []Component{"mode"},
		B: []Component{"branch"},
		C: []Component{"file"},
		X: []Component{"keys", "recording", "selections", "progress", "diagnostics", "language"},
		Y: []Component{"position"},
		Z: []Component{"percent"},
	}
}

// Component is a thing that the status line can show.
type Component string

// Components are all there are.
var Components = []Component{
	"branch", "diagnostics", "encoding", "file", "indent", "keys", "language", "line-ending", "lines", "mode", "percent", "position", "progress", "recording", "selections",
}

// check returns an error for a component that there is none of.
func (s *Statusline) check() error {
	for _, section := range []struct {
		name string
		has  []Component
	}{{"a", s.A}, {"b", s.B}, {"c", s.C}, {"x", s.X}, {"y", s.Y}, {"z", s.Z}} {
		for _, c := range section.has {
			if slices.Contains(Components, c) {
				continue
			}
			var names []string
			for _, n := range Components {
				names = append(names, string(n))
			}
			return fmt.Errorf("editor.statusline.%s: there is no %q, only %s", section.name, c, strings.Join(names, ", "))
		}
	}
	return nil
}

// Separators are the symbols between two parts, on the left and on the right
// side of the line.
type Separators struct{ Left, Right string }

// SectionSeparators are between sections of different backgrounds. They are
// written as the name of a shape or as the symbols themselves.
type SectionSeparators Separators

// ComponentSeparators are between the things in one section.
type ComponentSeparators Separators

// separatorShapes has the filled and the thin form of each shape. Arrow, round
// and slant are the powerline symbols, which are in Nerd Fonts.
var separatorShapes = map[string]struct{ filled, thin Separators }{
	"none":  {},
	"arrow": {Separators{"\ue0b0", "\ue0b2"}, Separators{"\ue0b1", "\ue0b3"}},
	"round": {Separators{"\ue0b4", "\ue0b6"}, Separators{"\ue0b5", "\ue0b7"}},
	"slant": {Separators{"\ue0bc", "\ue0ba"}, Separators{"\ue0bd", "\ue0bb"}},
	"block": {Separators{"▌", "▐"}, Separators{"▏", "▕"}},
	"bar":   {Separators{"│", "│"}, Separators{"│", "│"}},
	"dot":   {Separators{"·", "·"}, Separators{"·", "·"}},
	"slash": {Separators{"/", "/"}, Separators{"/", "/"}},
}

func (s *SectionSeparators) UnmarshalText(b []byte) error {
	if shape, ok := separatorShapes[string(b)]; ok {
		*s = SectionSeparators(shape.filled)
		return nil
	}
	own, err := parseSeparators(string(b))
	*s = SectionSeparators(own)
	return err
}

func (s *ComponentSeparators) UnmarshalText(b []byte) error {
	if shape, ok := separatorShapes[string(b)]; ok {
		*s = ComponentSeparators(shape.thin)
		return nil
	}
	own, err := parseSeparators(string(b))
	*s = ComponentSeparators(own)
	return err
}

// parseSeparators reads one symbol for both sides, or two with a space between
// them.
func parseSeparators(s string) (Separators, error) {
	const most = 3 // more than that is a name spelt wrong, not a symbol
	f := strings.Fields(s)
	for _, symbol := range f {
		if len([]rune(symbol)) > most {
			f = nil
		}
	}
	switch len(f) {
	case 1:
		return Separators{f[0], f[0]}, nil
	case 2:
		return Separators{f[0], f[1]}, nil
	}
	names := slices.Sorted(maps.Keys(separatorShapes))
	return Separators{}, fmt.Errorf("%q is not a separator: use %s, or one or two symbols", s, strings.Join(names, ", "))
}
