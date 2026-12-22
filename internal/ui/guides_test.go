package ui

import (
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

func guideLook(t *testing.T, f func(*config.Editor)) *look {
	t.Helper()
	theme, err := config.LoadTheme("", "zenbones")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default().Editor
	cfg.IndentGuides.Show = false
	f(&cfg)
	return newLook(theme, cfg)
}

func TestGuides(t *testing.T) {
	ed := open(t, "a\n\tb\n\t\tc  d\n\n\t\te\n\tf\n\n")
	s := term.NewScreen(24, 10)
	draw(s, ed, guideLook(t, func(c *config.Editor) { c.IndentGuides.Show = true }))
	check(t, s, `
   1 a
   1 │   b
   2 │   │   c  d
   3 │   │
   4 │   │   e
   5 │   f
   6

 NORMAL  file  1:1  12%
`)
	draw(s, ed, guideLook(t, func(c *config.Editor) {
		c.IndentGuides = config.IndentGuides{Show: true, Symbol: "┊"}
		c.VisibleTabs = config.VisibleTabs{Show: true, Symbol: "→"}
		c.Rulers = config.Rulers{Show: true, Columns: []int{9, 11, 50}, Symbol: "|"}
	}))
	// What is in the text goes before all that is not.
	check(t, s, `
   1 a        | |
   1 →   b    | |
   2 →   →   c| d
   3 ┊   ┊    | |
   4 →   →   e| |
   5 →   f    | |
   6          | |
              | |
 NORMAL  file  1:1  12%
`)
}

func TestGuidesWithSpaces(t *testing.T) {
	ed := open(t, "a\n  b\n    c\n     d\n")
	l := guideLook(t, func(c *config.Editor) { c.IndentGuides.Show = true })
	s := term.NewScreen(24, 6)
	draw(s, ed, l)
	check(t, s, `
   1 a
   1 │ b
   2 │ │ c
   3 │ │ │d
 NORMAL  file  1:1  20%
`)
	if got := s.Cell(5, 1).Style.Fg; got != l.guide {
		t.Errorf("a guide is %x, want %x", got, l.guide)
	}
}

// With a space the ruler is a column of another background, as in Helix.
func TestRulerBackground(t *testing.T) {
	ed := open(t, "abcdef\n")
	l := guideLook(t, func(c *config.Editor) { c.Rulers = config.Rulers{Show: true, Columns: []int{3}, Symbol: " "} })
	s := term.NewScreen(24, 6)
	draw(s, ed, l)
	for y := range 4 {
		if got := s.Cell(8, y).Style.Bg; got != l.ruler || got == l.text.Bg {
			t.Errorf("in row %d the ruler is %x, want %x", y, got, l.ruler)
		}
	}
	if got := s.Cell(8, 0).Text; got != "d" {
		t.Errorf("the text under it is %q", got)
	}
}

func TestIndentOf(t *testing.T) {
	doc := text.New("a\n\n    b\n  \n        c\n\n\n\td")
	for line, want := range []int{0, 0, 4, 4, 8, 4, 4, 4} {
		if got := indentOf(doc, line, 4); got != want {
			t.Errorf("line %d is indented by %d, want %d", line, got, want)
		}
	}
}

func TestGuideColours(t *testing.T) {
	for _, name := range config.Themes("") {
		l := lookOf("", name)
		for what, c := range map[string]term.Color{"guide": l.guide, "ruler": l.ruler, "tab": l.whitespace} {
			if c == 0 || c == l.text.Bg {
				t.Errorf("a %s does not show in %s", what, name)
			}
		}
	}
}
