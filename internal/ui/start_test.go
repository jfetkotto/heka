package ui

import (
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

func TestDrawStart(t *testing.T) {
	ed := editor.New(noClipboard{}, nil, editor.Options{})
	ed.ShowStart()
	for _, c := range []struct{ w, h, blocks int }{{90, 24, 71}, {60, 24, 53}, {50, 24, 0}, {90, 12, 0}} {
		s := term.NewScreen(c.w, c.h)
		draw(s, ed, plainLook)
		first, last := c.w, -1
		for y := range c.h {
			for x := range c.w {
				if strings.ContainsAny(s.Cell(x, y).Text, "▘▝▀▖▌▞▛▗▚▐▜▄▙▟█") {
					first, last = min(first, x), max(last, x)
				}
			}
		}
		if got := max(last-first+1, 0); got != c.blocks {
			t.Errorf("at %d by %d the logo is %d wide, want %d", c.w, c.h, got, c.blocks)
		}
		if !strings.Contains(s.String(), "f  Find a file") || s.Cursor().Shape != term.HiddenCursor {
			t.Errorf("at %d by %d there is\n%s", c.w, c.h, s)
		}
	}
	for w := range 80 {
		for h := range 26 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
	for _, name := range config.Themes("") {
		draw(term.NewScreen(90, 24), ed, lookOf("", name))
	}
}

// The logo has other colours for a light background than for a dark one.
func TestLogoColours(t *testing.T) {
	for _, c := range []struct {
		bg, circle term.Color
	}{
		{term.RGB(0x1c, 0x19, 0x17), logoOnDark[0]},
		{term.RGB(0xf0, 0xed, 0xec), logoOnLight[0]},
		{0, logoOnAny[0]},
	} {
		l := newLogos(term.Style{Bg: c.bg})[0]
		if got := l.cells[l.w*(l.h/2)+2].Style.Fg; got != c.circle {
			t.Errorf("on %x the circle is %x, want %x", c.bg, got, c.circle)
		}
	}
}

// A cell has no more than two colours, none of them a blend.
func TestLogoCell(t *testing.T) {
	on := term.Style{Fg: term.RGB(9, 9, 9), Bg: term.RGB(1, 1, 1)}
	c := logoOnAny
	for _, tt := range []struct {
		pixels string
		text   string
		fg, bg term.Color
	}{
		{"....", " ", on.Fg, on.Bg},
		{"1111", "█", c[0], on.Bg},
		{"...4", "▗", c[3], on.Bg},
		{"1.11", "▙", c[0], on.Bg},
		{"1122", "▀", c[0], c[1]},
		{"1333", "▟", 0, c[0]}, // the text colour is in front
		{"1113", "▗", 0, c[0]}, // also if there is less of it
		{"1124", "▜", c[0], c[1]},
		{"11.2", "▛", c[0], c[1]},
		{"..12", "▖", c[0], on.Bg},
	} {
		got := logoCell([4]byte([]byte(tt.pixels)), c, on)
		if got.Text != tt.text || got.Style.Fg != tt.fg || got.Style.Bg != tt.bg {
			t.Errorf("%s is drawn as %q in %x on %x, want %q in %x on %x", tt.pixels, got.Text, got.Style.Fg, got.Style.Bg, tt.text, tt.fg, tt.bg)
		}
	}
	for _, bg := range []term.Color{0, term.RGB(0, 0, 0), term.RGB(255, 255, 255)} {
		own := map[term.Color]bool{bg: true}
		for _, set := range [][4]term.Color{logoOnAny, logoOnDark, logoOnLight} {
			for _, c := range set {
				own[c] = true
			}
		}
		for _, l := range newLogos(term.Style{Bg: bg}) {
			if len(l.cells) != l.w*l.h {
				t.Errorf("a logo of %d by %d has %d cells", l.w, l.h, len(l.cells))
			}
			for _, c := range l.cells {
				if !own[c.Style.Fg] || !own[c.Style.Bg] {
					t.Errorf("there is a cell in %x on %x", c.Style.Fg, c.Style.Bg)
				}
			}
		}
	}
}
