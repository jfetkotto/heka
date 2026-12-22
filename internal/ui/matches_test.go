package ui

import (
	"image/color"
	"os"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

// Matches are to be seen in every theme, and are neither the selection nor the text around them.
func TestSearchedStyle(t *testing.T) {
	for _, name := range config.Themes("") {
		l := codeLook(t, name, func(*config.Editor) {})
		c := l.searched.Bg
		if _, _, _, ok := l.text.Bg.RGB(); !ok {
			if c == 0 || l.searched.Fg == 0 {
				t.Errorf("%s has %+v", name, l.searched)
			}
			continue
		}
		for what, other := range map[string]term.Color{"background": l.text.Bg, "selection": l.selected.Bg, "main selection": l.primarySelected.Bg, "text": l.text.Fg} {
			if other != 0 && apart(c, other) < 35 {
				t.Errorf("%s: matches differ from the %s by %d only", name, what, apart(c, other))
			}
		}
		// Nor with 256 colours, as old terminals have.
		if few := few256(c); few == few256(l.text.Bg) || few == few256(l.primarySelected.Bg) {
			t.Errorf("%s: with 256 colours matches are %v, as other things are", name, few)
		}
	}
}

func TestDrawMatches(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("a.txt", []byte("one two\ntwo one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ed := editor.New(noClipboard{}, nil, editor.Options{SearchHighlights: true})
	if err := ed.Open("a.txt"); err != nil {
		t.Fatal(err)
	}
	l := codeLook(t, "zenbones", func(*config.Editor) {})
	s := term.NewScreen(30, 5)
	bg := func(x, y int) term.Color {
		draw(s, ed, l)
		return s.Cell(ed.Views()[0].Gutter+x, y).Style.Bg
	}
	keys(t, ed, "/", "t", "w", "o", "ret")
	if got := bg(0, 1); got != l.searched.Bg {
		t.Errorf("the other match has %v, want %v", got, l.searched.Bg)
	}
	if got := bg(4, 0); got != l.primarySelected.Bg {
		t.Errorf("the one that is selected has %v, want %v", got, l.primarySelected.Bg)
	}
	if got := bg(4, 1); got == l.searched.Bg {
		t.Error("what does not match is marked")
	}
	keys(t, ed, "esc")
	if got := bg(0, 1); got == l.searched.Bg {
		t.Error("it is still marked after esc")
	}
}

// few256 returns what a terminal with 256 colours has for one.
func few256(c term.Color) ansi.IndexedColor {
	r, g, b, _ := c.RGB()
	return ansi.Convert256(color.RGBA{r, g, b, 0xff})
}
