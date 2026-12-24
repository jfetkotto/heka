package term

import (
	"iter"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"

	"github.com/jfetkotto/heka/internal/text"
)

// Cell is one place on the screen. A wide grapheme is in the cell it starts
// at, and the next one has a Width of 0.
type Cell struct {
	Text  string
	Width int
	Style Style
}

// Screen is a grid of cells to draw a frame in. It knows nothing of the
// terminal, so a view can be tested by what it leaves in one.
type Screen struct {
	w, h     int
	cells    []Cell
	cursor   Cursor
	image    placedImage
	behind   Cell // what each cell under the image has
	graphics Graphics
}

// Cursor is the terminal's own cursor.
type Cursor struct {
	X, Y  int
	Shape CursorShape // HiddenCursor for none
}

// CursorShape is the shape of the terminal's cursor.
type CursorShape uint8

const (
	HiddenCursor CursorShape = iota
	BlockCursor
	BarCursor
	UnderlineCursor
)

// NewScreen returns a blank screen.
func NewScreen(w, h int) *Screen {
	s := &Screen{}
	s.resize(w, h)
	return s
}

func (s *Screen) resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	s.cells = make([]Cell, s.w*s.h)
	s.Clear(Style{})
}

// Size returns the width and height in cells.
func (s *Screen) Size() (w, h int) { return s.w, s.h }

// Clear makes every cell a space of the style, and removes the
// cursor and the image.
func (s *Screen) Clear(style Style) {
	for i := range s.cells {
		s.cells[i] = Cell{" ", 1, style}
	}
	s.cursor = Cursor{}
	s.image = placedImage{}
}

// SetCursor puts the cursor somewhere, or hides it. Off the screen it is
// hidden.
func (s *Screen) SetCursor(c Cursor) {
	if c.X < 0 || c.X >= s.w || c.Y < 0 || c.Y >= s.h {
		c = Cursor{}
	}
	s.cursor = c
}

// Cursor returns where the cursor is.
func (s *Screen) Cursor() Cursor { return s.cursor }

// Cell returns the cell at x, y, or the zero Cell off the screen.
func (s *Screen) Cell(x, y int) Cell {
	if x < 0 || x >= s.w || y < 0 || y >= s.h {
		return Cell{}
	}
	return s.cells[y*s.w+x]
}

// Set draws one grapheme, and returns how many cells it takes. What is off
// the screen is left out, and a wide one that is half off it becomes a space.
//
// Text comes from files, which can hold anything, so what would upset the
// terminal is drawn as a replacement character.
func (s *Screen) Set(x, y int, grapheme string, style Style) int {
	grapheme, width := printable(grapheme)
	if y < 0 || y >= s.h || x >= s.w || x+width <= 0 {
		return width
	}
	if x < 0 || x+width > s.w {
		for i := max(x, 0); i < min(x+width, s.w); i++ {
			s.put(i, y, Cell{" ", 1, style})
		}
		return width
	}
	s.put(x, y, Cell{grapheme, width, style})
	for i := 1; i < width; i++ {
		s.put(x+i, y, Cell{"", 0, style})
	}
	return width
}

// put writes one cell. If that cuts a wide grapheme in two, the rest of it
// becomes a space.
func (s *Screen) put(x, y int, c Cell) {
	row := s.cells[y*s.w : (y+1)*s.w]
	if row[x].Width == 0 && c.Width != 0 {
		for i := x - 1; i >= 0; i-- {
			was := row[i].Width
			row[i] = Cell{" ", 1, row[i].Style}
			if was != 0 {
				break
			}
		}
	}
	for i := x + 1; i < s.w && i < x+row[x].Width; i++ {
		row[i] = Cell{" ", 1, row[i].Style}
	}
	row[x] = c
}

// Text draws a string on one line, up to but not including column end, and
// returns the column after it.
func (s *Screen) Text(x, y, end int, str string, style Style) int {
	for g := range drawn(str) {
		if x+Width(g) > end {
			break
		}
		x += s.Set(x, y, g, style)
	}
	return x
}

// TextWidth returns how many cells Text takes to draw all of a string. Unlike text.Width it
// counts what cannot be shown, as something is drawn for that.
func TextWidth(str string) (n int) {
	for g := range drawn(str) {
		n += Width(g)
	}
	return n
}

// drawn goes through the graphemes of a string as Text draws them, one by one.
func drawn(str string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for it := graphemes.FromString(str); it.Next(); {
			g := it.Value()
			if utf8.ValidString(g) {
				if !yield(g) {
					return
				}
				continue
			}
			// A byte that is no text counts as part of what it is next to, which is to show.
			for _, c := range g {
				if !yield(string(c)) {
					return
				}
			}
		}
	}
}

// Fill draws spaces over a rectangle.
func (s *Screen) Fill(x, y, w, h int, style Style) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			s.Set(i, j, " ", style)
		}
	}
}

// Restyle changes the style of a cell and leaves its text.
func (s *Screen) Restyle(x, y int, f func(Style) Style) {
	if x >= 0 && x < s.w && y >= 0 && y < s.h {
		c := &s.cells[y*s.w+x]
		c.Style = f(c.Style)
	}
}

// String returns the text on the screen, without the spaces that end lines,
// for tests.
func (s *Screen) String() string {
	var out strings.Builder
	for y := range s.h {
		var line strings.Builder
		for _, c := range s.cells[y*s.w : (y+1)*s.w] {
			line.WriteString(c.Text)
		}
		out.WriteString(strings.TrimRight(line.String(), " "))
		out.WriteByte('\n')
	}
	return out.String()
}

// printable returns what to draw for a grapheme, and the cells it takes.
func printable(g string) (string, int) {
	if len(g) == 1 && g[0] >= ' ' && g[0] < 0x7f {
		return g, 1
	}
	// Anywhere in it, as some bytes that are no text are controls to a terminal.
	if g == "" || !utf8.ValidString(g) || strings.ContainsFunc(g, unicode.IsControl) {
		return "\ufffd", 1
	}
	width := text.Width(g)
	if width < 1 {
		return "\ufffd", 1 // a mark with nothing to be on
	}
	return g, width
}

// Width returns how many cells Set takes to draw a grapheme.
func Width(grapheme string) int {
	_, w := printable(grapheme)
	return w
}
