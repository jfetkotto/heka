// Command logo makes the grids that the start screen draws the logo from:
//
//	go run ./scripts/logo heka-lockup-for-light.png 71 > internal/ui/logo/71.txt
//
// The number is the width in cells. See internal/ui/logo.go for the format.
// The top of the arm of the k was touched up by hand at width 71.
package main

import (
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
)

// The colours of the logo for a light background, in the order of the digits
// that stand for them.
var colours = [4]color.NRGBA{
	{0x88, 0x50, 0x7d, 0xff},
	{0x3b, 0x89, 0x92, 0xff},
	{0x2c, 0x36, 0x3c, 0xff},
	{0x8a, 0x94, 0x9a, 0xff},
}

// picture can say how much of a rectangle has each colour.
type picture struct {
	w, h int
	sums [4][]int // how many pixels above and to the left have the colour
}

func main() {
	log.SetFlags(0)
	if len(os.Args) != 3 {
		log.Fatal("usage: logo file.png width")
	}
	cells, err := strconv.Atoi(os.Args[2])
	if err != nil || cells < 1 {
		log.Fatal("the width has to be a number of cells")
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		log.Fatal(err)
	}
	p := newPicture(img)

	// A cell is about twice as tall as it is wide, and has two pixels each
	// way, so that these are twice as tall as wide too.
	w := 2 * cells
	size := float64(p.w) / float64(w)
	h := int(math.Ceil(float64(p.h) / size / 2))
	h += h % 2

	// Straight edges should fall between pixels. Try slightly different sizes
	// and places, and keep those with the fewest pixels that are partly
	// covered. Across and down hardly affect each other.
	bx, by := size, 2*size
	x0, y0 := 0.0, (float64(p.h)-float64(h)*by)/2
	for range 2 {
		bx, x0 = best(size, x0, func(b, o float64) float64 { return p.blur(w, h, b, by, o, y0) })
		by, y0 = best(2*size, y0, func(b, o float64) float64 { return p.blur(w, h, bx, b, x0, o) })
	}
	var grid []string
	for y := range h {
		line := make([]byte, w)
		for x := range line {
			line[x] = '.'
			c, most, total := p.pixel(x, y, bx, by, x0, y0)
			if total >= 0.5 && most > 0 {
				line[x] = byte('1' + c)
			}
		}
		grid = append(grid, string(line))
	}
	// Without an empty line at both ends the letters fill whole cells.
	empty := strings.Repeat(".", w)
	for len(grid) > 2 && grid[0] == empty && grid[len(grid)-1] == empty {
		grid = grid[1 : len(grid)-1]
	}
	fmt.Println(strings.Join(grid, "\n"))
}

// newPicture crops the image to what is drawn in it.
func newPicture(img image.Image) *picture {
	var box image.Rectangle
	b := img.Bounds()
	solid := func(x, y int) bool { _, _, _, a := img.At(x, y).RGBA(); return a > 0x8000 }
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if solid(x, y) {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	p := &picture{w: box.Dx(), h: box.Dy()}
	for i := range p.sums {
		p.sums[i] = make([]int, (p.w+1)*(p.h+1))
	}
	for y := range p.h {
		for x := range p.w {
			is := -1
			if solid(box.Min.X+x, box.Min.Y+y) {
				is = nearest(img.At(box.Min.X+x, box.Min.Y+y))
			}
			for i, s := range p.sums {
				at := (y+1)*(p.w+1) + x + 1
				s[at] = s[at-1] + s[at-p.w-1] - s[at-p.w-2]
				if i == is {
					s[at]++
				}
			}
		}
	}
	return p
}

func nearest(c color.Color) int {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	out, least := 0, math.MaxInt
	for i, o := range colours {
		r, g, b := int(n.R)-int(o.R), int(n.G)-int(o.G), int(n.B)-int(o.B)
		if d := r*r + g*g + b*b; d < least {
			out, least = i, d
		}
	}
	return out
}

// pixel returns the colour that covers most of a pixel of the logo, how much
// that is, and how much all of them cover. 1 is the whole pixel.
func (p *picture) pixel(x, y int, w, h, x0, y0 float64) (c int, most, total float64) {
	clampX := func(v float64) int { return min(max(int(math.Round(v)), 0), p.w) }
	clampY := func(v float64) int { return min(max(int(math.Round(v)), 0), p.h) }
	l, r := clampX(x0+float64(x)*w), clampX(x0+float64(x+1)*w)
	t, b := clampY(y0+float64(y)*h), clampY(y0+float64(y+1)*h)
	row := p.w + 1
	for i, s := range p.sums {
		n := float64(s[b*row+r]-s[b*row+l]-s[t*row+r]+s[t*row+l]) / (w * h)
		total += n
		if n > most {
			c, most = i, n
		}
	}
	return c, most, total
}

// blur returns how much is lost by giving each pixel one colour or none.
func (p *picture) blur(w, h int, bx, by, x0, y0 float64) float64 {
	lost := 0.0
	for y := range h {
		for x := range w {
			_, most, total := p.pixel(x, y, bx, by, x0, y0)
			lost += min(total, 1-most)
		}
	}
	// What is cut off at the sides is lost too.
	all, seen := 0.0, 0.0
	for _, s := range p.sums {
		all += float64(s[len(s)-1]) / (bx * by)
	}
	for y := range h {
		for x := range w {
			_, _, total := p.pixel(x, y, bx, by, x0, y0)
			seen += total
		}
	}
	return lost + 2*max(all-seen, 0)
}

// best returns the pixel size near size, and the offset near from, that lose
// the least.
func best(size, from float64, blur func(size, offset float64) float64) (float64, float64) {
	outSize, outFrom, least := size, from, math.Inf(1)
	for i := -10; i <= 10; i++ {
		s := size * (1 + float64(i)*0.003)
		for j := -10; j <= 10; j++ {
			o := from + float64(j)*size/20
			if b := blur(s, o); b < least {
				outSize, outFrom, least = s, o, b
			}
		}
	}
	return outSize, outFrom
}
