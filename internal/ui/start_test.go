package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/state"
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
				if strings.ContainsAny(s.Cell(x, y).Text, "█▀▄") {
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

func TestLogoImage(t *testing.T) {
	dark, light := term.Style{Bg: term.RGB(0x1c, 0x19, 0x17)}, term.Style{Bg: term.RGB(0xf0, 0xed, 0xec)}
	l := newLogos(dark)[0]
	for _, c := range []struct {
		what string
		g    term.Graphics
		on   term.Style
		want *term.Image
		h    int
	}{
		{"without images", term.Graphics{CellW: 10, CellH: 20}, dark, nil, l.h},
		{"on a dark theme", term.Graphics{Images: true, CellW: 10, CellH: 20}, dark, imageOnDark, 9},
		{"on a light theme", term.Graphics{Images: true, CellW: 10, CellH: 25}, light, imageOnLight, 7},
		{"with cells of a size not known", term.Graphics{Images: true}, dark, imageOnDark, 9},
		{"on a background not known", term.Graphics{Images: true}, term.Style{}, nil, l.h},
		{"on a light terminal", term.Graphics{Images: true, Background: light.Bg}, term.Style{}, imageOnLight, 9},
	} {
		if got := l.withImage(c.g, c.on); got.image != c.want || got.h != c.h || got.w != l.w {
			t.Errorf("%s the logo is %d by %d, want %d rows and the right image", c.what, got.w, got.h, c.h)
		}
	}

	ed := editor.New(noClipboard{}, nil, editor.Options{})
	ed.ShowStart()
	s := term.NewScreen(90, 24)
	s.SetGraphics(term.Graphics{Images: true, CellW: 10, CellH: 20, Background: dark.Bg})
	draw(s, ed, plainLook)
	if strings.ContainsAny(s.String(), "█▀▄") {
		t.Errorf("there are blocks as well as the image\n%s", s)
	}
}

func TestDrawSessions(t *testing.T) {
	store := state.Open(t.TempDir())
	defer store.Close()
	t.Chdir(t.TempDir())
	if err := os.WriteFile("a.sv", []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ed := editor.New(noClipboard{}, store, editor.Options{})
	ed.Resize(100, 23)
	if err := ed.Open("a.sv"); err != nil {
		t.Fatal(err)
	}
	keys(t, ed, "C-w", "v", ":")
	ed.HandlePaste("session add one")
	keys(t, ed, "ret", "space", "w")
	s := term.NewScreen(100, 24)
	draw(s, ed, plainLook)
	for _, want := range []string{"│ ┌────", "────┬────", "────┐ │", "│ a.sv:1 ", "│›a.sv:1 ", "────┘ │", "alt-a: add"} {
		if !strings.Contains(s.String(), want) {
			t.Errorf("there is no %q in\n%s", want, s)
		}
	}
	ed = editor.New(noClipboard{}, store, editor.Options{})
	ed.Resize(100, 23)
	ed.ShowStart()
	draw(s, ed, plainLook)
	for line := range strings.Lines(s.String()) {
		if strings.Contains(line, "S  Sessions") && strings.HasSuffix(strings.TrimSpace(line), " 1") {
			return
		}
	}
	t.Errorf("it does not say how many sessions there are\n%s", s)
}
