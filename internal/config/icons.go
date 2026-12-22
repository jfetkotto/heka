package config

import "fmt"

// ShowIcons is whether to show symbols that only a Nerd Font has.
type ShowIcons int

const (
	IconsAuto ShowIcons = iota
	IconsAlways
	IconsNever
)

func (s *ShowIcons) UnmarshalText(b []byte) error {
	switch string(b) {
	case "auto":
		*s = IconsAuto
	case "always":
		*s = IconsAlways
	case "never":
		*s = IconsNever
	default:
		return fmt.Errorf("%q does not say when to show icons: use auto, always or never", b)
	}
	return nil
}

// HasIcons reports whether to show icons. A terminal cannot be asked for its font, and over
// ssh the one of this machine says nothing, but whoever has set another symbol of a Nerd
// Font has one.
func (e *Editor) HasIcons() bool {
	if e.ExplorerIcons != IconsAuto {
		return e.ExplorerIcons == IconsAlways
	}
	for _, s := range []string{
		e.Statusline.SectionSeparators.Left, e.Statusline.SectionSeparators.Right, e.Statusline.ComponentSeparators.Left, e.Statusline.ComponentSeparators.Right,
		e.Bufferline.SectionSeparators.Left, e.Bufferline.SectionSeparators.Right, e.Bufferline.ComponentSeparators.Left, e.Bufferline.ComponentSeparators.Right,
		e.Git.BranchSymbol, e.Diagnostics.Error, e.Diagnostics.Warning, e.Diagnostics.Info, e.Diagnostics.Hint, e.Folding.Symbol,
	} {
		for _, c := range s {
			// The areas that Unicode leaves for anyone's own symbols.
			if c >= 0xe000 && c <= 0xf8ff || c >= 0xf0000 && c <= 0x10ffff {
				return true
			}
		}
	}
	return false
}
