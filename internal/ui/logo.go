package ui

import (
	"embed"
	"strings"

	"github.com/jfetkotto/heka/internal/term"
)

// The logo is kept as it looks at two widths, as scripts/logo makes it. Each
// file has a character for every pixel, four of which go in a cell: the number
// of its colour, or a dot for the background.
//
//go:embed logo/*.txt
var logoFiles embed.FS

// The colours in the logo, in the order of their numbers: the two circles,
// where they overlap with the first letter, and the other letters.
var (
	logoOnDark  = [4]term.Color{term.RGB(0xb2, 0x79, 0xa7), term.RGB(0x66, 0xa5, 0xad), term.RGB(0xb4, 0xbd, 0xc3), term.RGB(0x6f, 0x77, 0x7d)}
	logoOnLight = [4]term.Color{term.RGB(0x88, 0x50, 0x7d), term.RGB(0x3b, 0x89, 0x92), term.RGB(0x2c, 0x36, 0x3c), term.RGB(0x8a, 0x94, 0x9a)}
	// logoOnAny is for a background that only the terminal knows. Its text
	// colour goes with that, whatever it is.
	logoOnAny = [4]term.Color{logoOnDark[0], logoOnDark[1], 0, term.Palette(8)}
)

// logo is a picture of cells with two by two pixels each.
type logo struct {
	w, h  int // in cells
	cells []term.Cell
}

// newLogos returns the logo in each size, the largest first, for text of a
// style.
func newLogos(on term.Style) []logo {
	var out []logo
	for _, name := range []string{"71", "53"} {
		data, err := logoFiles.ReadFile("logo/" + name + ".txt")
		if err != nil {
			panic(err) // it is in the program
		}
		out = append(out, newLogo(string(data), on))
	}
	return out
}

// quadrants has the character for each set of pixels that are drawn in a cell:
// 1 is the upper left one, 2 the upper right, 4 the lower left and 8 the lower
// right. They are in far more fonts, and known to older terminals, than those
// that divide a cell further.
var quadrants = [16]string{" ", "▘", "▝", "▀", "▖", "▌", "▞", "▛", "▗", "▚", "▐", "▜", "▄", "▙", "▟", "█"}

func newLogo(file string, on term.Style) logo {
	colours := logoOnAny
	if r, g, b, ok := on.Bg.RGB(); ok {
		colours = logoOnDark
		if 299*int(r)+587*int(g)+114*int(b) > 128_000 {
			colours = logoOnLight
		}
	}
	grid := strings.Fields(file)
	l := logo{w: len(grid[0]) / 2, h: len(grid) / 2}
	for y := range l.h {
		for x := range l.w {
			up, down := grid[2*y], grid[2*y+1]
			l.cells = append(l.cells, logoCell([4]byte{up[2*x], up[2*x+1], down[2*x], down[2*x+1]}, colours, on))
		}
	}
	return l
}

// logoCell draws four pixels. The colours are not blended where they meet,
// which would look blurred at this size.
func logoCell(pixels [4]byte, colours [4]term.Color, on term.Style) term.Cell {
	var count [128]int
	for _, p := range pixels {
		count[p]++
	}
	// A cell has room for two kinds of pixel. Those of a third, which is only
	// ever one pixel, look like the most common.
	var first, second byte
	for _, p := range []byte("1234.") {
		switch {
		case count[p] > count[first]:
			first, second = p, first
		case count[p] > count[second]:
			second = p
		}
	}
	fg, bg := first, second
	// The background cannot be drawn, and the text colour of the terminal
	// cannot be drawn behind something.
	if fg == '.' || bg != 0 && bg != '.' && colours[bg-'1'] == 0 {
		fg, bg = bg, fg
	}
	if fg == 0 {
		return term.Cell{Text: " ", Width: 1, Style: on}
	}
	set := 0
	for i, p := range pixels {
		if p == fg || p != bg && fg == first {
			set |= 1 << i
		}
	}
	c := term.Cell{Text: quadrants[set], Width: 1, Style: on}
	c.Style.Fg = colours[fg-'1']
	if bg != 0 && bg != '.' {
		c.Style.Bg = colours[bg-'1']
	}
	return c
}

func (l logo) draw(s *term.Screen, x0, y0 int) {
	for i, c := range l.cells {
		s.Set(x0+i%l.w, y0+i/l.w, c.Text, c.Style)
	}
}
