package ui

import (
	"bytes"
	"embed"
	"image/png"
	"strings"

	"github.com/jfetkotto/heka/internal/term"
)

// The logo is kept as it looks at two widths. Each file has a grid for each of
// its four colours, with an empty line between them. A grid has a digit for
// every pixel, two of which go above each other in a cell: how much of it has
// that colour, from 1 to f, or a dot for none.
//
//go:embed logo/*
var logoFiles embed.FS

// The logo as it is, without a margin, for terminals that can show that.
var (
	imageOnDark  = loadImage("dark")
	imageOnLight = loadImage("light")
)

func loadImage(name string) *term.Image {
	data, err := logoFiles.ReadFile("logo/" + name + ".png")
	if err != nil {
		panic(err) // it is in the program
	}
	return &term.Image{PNG: data}
}

// The colours in the logo, in the order of the grids: the two circles, where
// they overlap with the first letter, and the other letters.
var (
	logoOnDark  = [4]term.Color{term.RGB(0xb2, 0x79, 0xa7), term.RGB(0x66, 0xa5, 0xad), term.RGB(0xb4, 0xbd, 0xc3), term.RGB(0x6f, 0x77, 0x7d)}
	logoOnLight = [4]term.Color{term.RGB(0x88, 0x50, 0x7d), term.RGB(0x3b, 0x89, 0x92), term.RGB(0x2c, 0x36, 0x3c), term.RGB(0x8a, 0x94, 0x9a)}
	// logoOnAny is for a background that only the terminal knows. Its text
	// colour goes with that, whatever it is.
	logoOnAny = [4]term.Color{logoOnDark[0], logoOnDark[1], 0, term.Palette(8)}
)

// logo is a picture of cells with two pixels each, or an image.
type logo struct {
	w, h  int // in cells
	cells []term.Cell
	image *term.Image // or nil
}

// isLight reports whether dark text goes best on a colour.
func isLight(r, g, b uint8) bool { return 299*int(r)+587*int(g)+114*int(b) > 128_000 }

// withImage returns the logo as an image of the same width, if the terminal
// can show that on this background.
func (l logo) withImage(g term.Graphics, on term.Style) logo {
	bg := on.Bg
	if bg == 0 {
		bg = g.Background
	}
	r, gr, b, ok := bg.RGB()
	if !ok || !g.Images {
		return l
	}
	l.image = imageOnDark
	if isLight(r, gr, b) {
		l.image = imageOnLight
	}
	size, err := png.DecodeConfig(bytes.NewReader(l.image.PNG))
	if err != nil {
		panic(err) // it is in the program
	}
	cw, ch := g.CellW, g.CellH
	if cw <= 0 || ch <= 0 {
		cw, ch = 1, 2
	}
	// Rounded up, as the last row can be used in part.
	l.h = (l.w*cw*size.Height + size.Width*ch - 1) / (size.Width * ch)
	return l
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

func newLogo(file string, on term.Style) logo {
	var grids [4][]string
	for i, g := range strings.Split(strings.TrimSpace(file), "\n\n") {
		grids[i] = strings.Split(g, "\n")
	}
	colours, exact := logoOnAny, false
	r, g, b, ok := on.Bg.RGB()
	if ok {
		exact = true
		colours = logoOnDark
		if isLight(r, g, b) {
			colours = logoOnLight
		}
	}
	// pixel returns the colour of one. ok is false if the background shows.
	pixel := func(x, y int) (c term.Color, ok bool) {
		var sum [3]int
		most, share, total := 0, 0, 0
		for i := range grids {
			n := strings.IndexByte(".123456789abcdef", grids[i][y][x])
			total += n
			if n > share {
				most, share = i, n
			}
			r, g, b, _ := colours[i].RGB()
			sum[0], sum[1], sum[2] = sum[0]+n*int(r), sum[1]+n*int(g), sum[2]+n*int(b)
		}
		const faint = 3 // is only a smudge
		if total <= faint {
			return 0, false
		}
		if !exact {
			return colours[most], total >= 8
		}
		// The edges are in between the two colours, which makes them smooth.
		total = max(total, 15)
		rest := total - countAll(grids, x, y)
		mix := func(sum int, back uint8) uint8 { return uint8((sum + rest*int(back)) / total) }
		return term.RGB(mix(sum[0], r), mix(sum[1], g), mix(sum[2], b)), rest < total
	}
	l := logo{w: len(grids[0][0]), h: len(grids[0]) / 2}
	for y := range l.h {
		for x := range l.w {
			top, isTop := pixel(x, 2*y)
			bottom, isBottom := pixel(x, 2*y+1)
			c := term.Cell{Text: " ", Width: 1, Style: on}
			switch {
			case isTop && isBottom && top == bottom:
				c.Text, c.Style.Fg = "█", top
			case isTop && isBottom && bottom == 0: // which cannot be a background
				c.Text, c.Style.Fg, c.Style.Bg = "▄", bottom, top
			case isTop && isBottom:
				c.Text, c.Style.Fg, c.Style.Bg = "▀", top, bottom
			case isTop:
				c.Text, c.Style.Fg = "▀", top
			case isBottom:
				c.Text, c.Style.Fg = "▄", bottom
			}
			l.cells = append(l.cells, c)
		}
	}
	return l
}

func countAll(grids [4][]string, x, y int) int {
	n := 0
	for _, g := range grids {
		n += strings.IndexByte(".123456789abcdef", g[y][x])
	}
	return n
}

func (l logo) draw(s *term.Screen, x0, y0 int) {
	if l.image != nil {
		s.SetImage(l.image, x0, y0, l.w, l.h)
		return
	}
	for i, c := range l.cells {
		s.Set(x0+i%l.w, y0+i/l.w, c.Text, c.Style)
	}
}
