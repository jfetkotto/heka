package ui

import (
	"os"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

func TestDrawLines(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("file", []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ed := editor.New(noClipboard{}, nil, editor.Options{LineBetweenStacked: true})
	if err := ed.Open("file"); err != nil {
		t.Fatal(err)
	}
	s := term.NewScreen(31, 10)
	draw(s, ed, plainLook)
	keys(t, ed, "C-w", "v", "C-w", "s")
	lined := func(size config.LineSize, colour string) *look {
		return guideLook(t, func(c *config.Editor) { c.SplitLines = config.SplitLines{Size: size, Colour: colour} })
	}
	draw(s, ed, plainLook)
	check(t, s, `
   1 one       │   1 one
   1 two       │   1 two
               │
               │         file
               ├───────────────
               │   1 one
               │   1 two
               │
         file  │ NORMAL  file
`)
	for size, want := range map[config.LineSize][3]string{config.LineThin: {"│", "├", "─"}, config.LineThick: {"┃", "┣", "━"}, config.LineBlock: {"█", "█", "▀"}} {
		draw(s, ed, lined(size, "#5f87af"))
		for i, at := range [][2]int{{15, 0}, {15, 4}, {20, 4}} {
			c := s.Cell(at[0], at[1])
			if c.Text != want[i] || c.Style.Fg != term.RGB(0x5f, 0x87, 0xaf) {
				t.Errorf("size %d has %q in %v at %v", size, c.Text, c.Style.Fg, at)
			}
		}
	}
	// Without a colour of its own it has that of the theme.
	l := lined(config.LineThin, "")
	if want := l.theme.Style("ui.window").Over(l.text); l.separator != want {
		t.Errorf("the lines are %+v, want %+v", l.separator, want)
	}
	// Whatever the size of the screen, there is nothing drawn outside of it.
	for w := range 40 {
		for h := range 14 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
}
