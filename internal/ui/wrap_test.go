package ui

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/term"
)

func TestDrawWrapped(t *testing.T) {
	ed := open(t, "one\nsome words that are too long for a row\n\ttwo\n")
	ed.Resize(25, 9)
	s := term.NewScreen(25, 10)
	keys(t, ed, ":")
	for _, c := range "toggle-soft-wrap" {
		keys(t, ed, string(c))
	}
	keys(t, ed, "ret", "j", "j")
	draw(s, ed, plainLook)
	check(t, s, `
   1 one
   2 some words that are
     too long for a row
   1 │   two




 NORMAL  file  2:21  50%
`)
}

// The cursor is on the character it is at, and a click there goes to it.
func TestCursorInWrapped(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	var sb strings.Builder
	for range 250 {
		sb.WriteString([]string{"word ", "漢字", "\t", "\n", "a_long_name_that_is_cut_somewhere", "x", " "}[r.IntN(7)])
	}
	t.Chdir(t.TempDir())
	ed := open(t, sb.String())
	ed.Resize(30, 12)
	s := term.NewScreen(30, 13)
	keys(t, ed, ":")
	for _, c := range "toggle-soft-wrap" {
		keys(t, ed, string(c))
	}
	keys(t, ed, "ret")
	for last := -1; ; {
		v := ed.View()
		at := v.Selection().Primary().From()
		if at == last {
			break
		}
		last = at
		draw(s, ed, plainLook)
		c := s.Cursor()
		tx := v.Doc().Text()
		if want := tx.Text(at, tx.NextGrapheme(at)); want != "" && want != "\n" && want != " " && want != "\t" && s.Cell(c.X, c.Y).Text != want {
			t.Fatalf("at %d the cursor is on %q, want %q\n%s", at, s.Cell(c.X, c.Y).Text, want, s)
		}
		ed.HandleMouse(term.MouseEvent{Action: term.MousePress, Button: term.LeftButton, X: c.X, Y: c.Y})
		if got := ed.View().Selection().Primary().From(); got != at {
			t.Fatalf("a click on %d goes to %d", at, got)
		}
		ed.HandleMouse(term.MouseEvent{Action: term.MouseRelease, Button: term.LeftButton, X: c.X, Y: c.Y})
		keys(t, ed, "l")
	}
}
