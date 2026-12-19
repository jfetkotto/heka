package term

import (
	"image/color"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Color is a colour of the terminal's palette or an exact one. The zero Color
// is the terminal's default.
type Color uint32

const (
	paletteColor Color = 1 << 24
	exactColor   Color = 2 << 24
)

// Palette returns colour n of the terminal's 256. The first 16 are the ones
// that the user's terminal theme sets.
func Palette(n uint8) Color { return paletteColor | Color(n) }

// RGB returns an exact colour. A terminal that has none shows the nearest it
// does have.
func RGB(r, g, b uint8) Color {
	return exactColor | Color(r)<<16 | Color(g)<<8 | Color(b)
}

// RGB returns the parts of an exact colour. ok is false for one that the
// terminal decides.
func (c Color) RGB() (r, g, b uint8, ok bool) {
	return uint8(c >> 16), uint8(c >> 8), uint8(c), c&^0xffffff == exactColor
}

func (c Color) uv() color.Color {
	switch c &^ 0xffffff {
	case paletteColor:
		if c&0xff < 16 {
			return ansi.BasicColor(c & 0xff)
		}
		return ansi.IndexedColor(c & 0xff)
	case exactColor:
		return color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 0xff}
	}
	return nil
}

// Attr is a set of text attributes.
type Attr uint8

const (
	Bold Attr = 1 << iota
	Dim
	Italic
	Reverse
	CrossedOut
)

// Underline is a style of underline. Terminals without the fancy ones show a
// plain line.
type Underline uint8

const (
	NoUnderline Underline = iota
	LineUnderline
	CurlUnderline
	DottedUnderline
	DashedUnderline
	DoubleUnderline
)

// Style is how a cell looks.
type Style struct {
	Fg, Bg         Color
	UnderlineColor Color
	Underline      Underline
	Attrs          Attr
}

// Over returns the style with s drawn over base: what s leaves at its default
// shows through.
func (s Style) Over(base Style) Style {
	if s.Fg == 0 {
		s.Fg = base.Fg
	}
	if s.Bg == 0 {
		s.Bg = base.Bg
	}
	if s.UnderlineColor == 0 {
		s.UnderlineColor = base.UnderlineColor
	}
	if s.Underline == NoUnderline {
		s.Underline = base.Underline
	}
	s.Attrs |= base.Attrs
	return s
}

func (s Style) uv() uv.Style {
	out := uv.Style{Fg: s.Fg.uv(), Bg: s.Bg.uv(), UnderlineColor: s.UnderlineColor.uv()}
	for attr, to := range map[Attr]uint8{
		Bold: uv.AttrBold, Dim: uv.AttrFaint, Italic: uv.AttrItalic,
		Reverse: uv.AttrReverse, CrossedOut: uv.AttrStrikethrough,
	} {
		if s.Attrs&attr != 0 {
			out.Attrs |= to
		}
	}
	out.Underline = [...]uv.Underline{
		NoUnderline:     uv.UnderlineNone,
		LineUnderline:   uv.UnderlineSingle,
		CurlUnderline:   uv.UnderlineCurly,
		DottedUnderline: uv.UnderlineDotted,
		DashedUnderline: uv.UnderlineDashed,
		DoubleUnderline: uv.UnderlineDouble,
	}[s.Underline]
	return out
}
