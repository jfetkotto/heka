package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

// statusLook returns the look of a theme made for the test, with a status
// line that f has changed.
func statusLook(t *testing.T, theme string, f func(*config.Statusline)) *look {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "themes", "x.toml"), []byte(theme), 0o644); err != nil {
		t.Fatal(err)
	}
	th, err := config.LoadTheme(dir, "x")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default().Editor
	f(&cfg.Statusline)
	return newLook(th, cfg)
}

const statusTheme = `
"ui.background" = { bg = "#000000" }
"ui.text" = "#ffffff"
"ui.statusline.normal" = { fg = "#000000", bg = "#00ff00" }
"ui.statusline.section" = { bg = "#333333" }
"ui.statusline.inactive" = "#777777"
`

func arrows(l *config.Statusline) {
	l.B, l.C = []config.Component{"language", "indent"}, []config.Component{"file"}
	l.X, l.Y, l.Z = []config.Component{"line-ending"}, []config.Component{"lines"}, []config.Component{"position"}
	l.SectionSeparators = config.SectionSeparators{Left: ">", Right: "<"}
	l.ComponentSeparators = config.ComponentSeparators{Left: ")", Right: "("}
}

func TestStatusSections(t *testing.T) {
	ed := open(t, "a\nb\n")
	if err := os.WriteFile("x.go", []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ed.Open("x.go"); err != nil {
		t.Fatal(err)
	}
	l := statusLook(t, statusTheme, arrows)
	s := term.NewScreen(60, 4)
	draw(s, ed, l)
	row := strings.Split(s.String(), "\n")[2]
	if want := " NORMAL > go ) tabs > x.go               lf < 2 lines < 1:1"; row != want {
		t.Fatalf("got\n%q, want\n%q", row, want)
	}
	black, green, gray := term.RGB(0, 0, 0), term.RGB(0, 255, 0), term.RGB(0x33, 0x33, 0x33)
	for _, c := range []struct {
		x      int
		fg, bg term.Color
	}{
		{8, green, gray},                           // from the mode to section b
		{13, term.RGB(255, 255, 255), gray},        // within b
		{20, gray, black},                          // from b to the line
		{strings.Index(row, "<"), gray, black},     // from the line to y
		{strings.LastIndex(row, "<"), green, gray}, // from y to z
	} {
		if got := s.Cell(c.x, 2); got.Style.Fg != c.fg || got.Style.Bg != c.bg {
			t.Errorf("column %d, %q, is %+v", c.x, got.Text, got.Style)
		}
	}

	// The other view has the same things in the same places, but no colours.
	s = term.NewScreen(60, 13)
	draw(s, ed, l) // or there is no room to split
	keys(t, ed, "C-w", "s")
	draw(s, ed, l)
	y := 0
	for _, v := range ed.Views() {
		if v != ed.View() {
			y = v.Y + v.H - 1
		}
	}
	rows := strings.Split(s.String(), "\n")
	if want := "          go ) tabs   x.go               lf   2 lines   1:1"; rows[y] != want {
		t.Errorf("the other view has\n%q, want\n%q", rows[y], want)
	}
	for x := range 60 {
		if got := s.Cell(x, y).Style; got != l.statusInactive {
			t.Errorf("column %d of the other view is %+v", x, got)
		}
	}
}

// What does not fit is left out whole, the file last of all.
func TestStatusNarrow(t *testing.T) {
	ed := open(t, "a\nb\n")
	l := statusLook(t, statusTheme, arrows)
	for _, c := range []struct {
		w    int
		want string
	}{
		{48, " NORMAL > tabs > file   lf < 3 lines < 1:1 "},
		{41, " NORMAL > tabs > file   < 3 lines < 1:1 "},
		{35, " NORMAL > file < 3 lines < 1:1 "},
		{23, " NORMAL > file < 1:1 "},
		{17, " NORMAL > file "},
		{12, " NORMAL > fi"},
	} {
		s := term.NewScreen(c.w, 4)
		draw(s, ed, l)
		got := strings.Split(s.String(), "\n")[2]
		if strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(c.want), " ") {
			t.Errorf("%d wide it is %q, want %q", c.w, got, c.want)
		}
	}
}

// A terminal's own background can only be had as a foreground by reversing.
func TestStatusOnOwnBackground(t *testing.T) {
	ed := open(t, "a\n")
	l := statusLook(t, "'ui.statusline.section' = { bg = 'red' }\n", arrows)
	s := term.NewScreen(50, 4)
	draw(s, ed, l)
	if got := s.Cell(8, 2); got.Text != ">" || got.Style != (term.Style{Fg: term.Palette(1), Attrs: term.Reverse}) {
		t.Errorf("the separator is %+v", got)
	}
}

// Sections of one background have nothing between them, and no separator for
// components either.
func TestStatusSectionsAlike(t *testing.T) {
	ed := open(t, "a\n")
	l := statusLook(t, "", func(l *config.Statusline) {
		arrows(l)
		l.A = []config.Component{"mode", "lines"}
	})
	s := term.NewScreen(50, 4)
	draw(s, ed, l)
	if got, want := strings.Join(strings.Fields(strings.Split(s.String(), "\n")[2]), " "), "NORMAL ) 2 lines tabs file lf 2 lines 1:1"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Every component that can be set has to be one that can be drawn.
func TestComponents(t *testing.T) {
	ed := open(t, "a\n")
	for _, c := range config.Components {
		f := components[c]
		if f == nil {
			t.Errorf("%s cannot be drawn", c)
			continue
		}
		f(ed, ed.View())
	}
	if len(components) != len(config.Components) {
		t.Error("some that can be drawn cannot be set")
	}
}

// Only the outer sections change with the mode.
func TestStatusModeColours(t *testing.T) {
	for _, name := range config.Themes("") {
		l := lookOf("", name)
		normal := l.modes[editor.Normal]
		for mode, c := range l.modes {
			if c.middle != normal.middle || c.inner != normal.inner {
				t.Errorf("%s: the inner sections have other colours in %s", name, mode)
			}
		}
	}
}
