package ui

import (
	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

// The sides of a cell that a line goes on to.
const (
	lineUp = 1 << iota
	lineDown
	lineLeft
	lineRight
)

// lineSymbols has a symbol for each set of sides. One that ends goes across its whole cell,
// so that it reaches the edge of the screen. The blocks that go sideways have half the height
// of a cell, as cells are about twice as high as wide.
var lineSymbols = [...][]rune{
	config.LineThin:  []rune("││││─┘┐┤─└┌├─┴┬┼"),
	config.LineThick: []rune("┃┃┃┃━┛┓┫━┗┏┣━┻┳╋"),
	config.LineBlock: []rune("████▀▀██▀▀██▀▀██"),
}

// drawLines draws the lines between views, which are where there is no view, in the first h
// rows. They are drawn together, for them to join where they meet.
func drawLines(s *term.Screen, l *look, views []*editor.View, w, h int) {
	if len(views) < 2 {
		return
	}
	taken, top := make([]bool, w*h), h
	for _, v := range views {
		top = min(top, v.Y)
		for y := max(v.Y, 0); y < min(v.Y+v.H, h); y++ {
			for x := max(v.X, 0); x < min(v.X+v.W, w); x++ {
				taken[y*w+x] = true
			}
		}
	}
	line := func(x, y, side int) int {
		if x < 0 || x >= w || y < top || y >= h || taken[y*w+x] {
			return 0
		}
		return side
	}
	for y := top; y < h; y++ {
		for x := range w {
			if line(x, y, 1) != 0 {
				sides := line(x, y-1, lineUp) | line(x, y+1, lineDown) | line(x-1, y, lineLeft) | line(x+1, y, lineRight)
				s.Set(x, y, string(lineSymbols[l.lines][sides]), l.separator)
			}
		}
	}
}
