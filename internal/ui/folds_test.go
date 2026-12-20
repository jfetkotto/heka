package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

func folded(t testing.TB, in string) *editor.Editor {
	t.Helper()
	ed := editor.New(noClipboard{}, nil, editor.Options{Folding: editor.FoldingOptions{Markers: true, Marker: [2]string{"{{{", "}}}"}, StartClosed: editor.CloseMarkers}})
	ed.HandlePaste(in)
	return ed
}

func TestDrawFold(t *testing.T) {
	ed := folded(t, "a\n{{{ one\nb\nc\n}}}\nd\n\te\n")
	keys(t, ed, "g", "g", "z", "M", "j", "j")
	s := term.NewScreen(30, 8)
	draw(s, ed, plainLook)
	check(t, s, `
   2 a
   1 {{{ one ⋯ 4 lines
   6 d
   1 │   e


 NORMAL  [scratch] [+]    75%
`)
	// All of it selected, the cursor is at what stands for the rest.
	keys(t, ed, "k", "x")
	draw(s, ed, plainLook)
	if c := s.Cursor(); c.X != 13 || c.Y != 1 {
		t.Errorf("the cursor is at %d, %d", c.X, c.Y)
	}
	if bg := s.Cell(15, 1).Style.Bg; bg != plainLook.primarySelected.Bg {
		t.Errorf("the count has the background %x", bg)
	}
	for w := range 50 {
		for h := range 12 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
	// A symbol of one's own.
	cfg := config.Default().Editor
	cfg.Folding.Symbol = "+"
	theme, err := config.LoadTheme("", "")
	if err != nil {
		t.Fatal(err)
	}
	draw(s, ed, newLook(theme, cfg))
	if !strings.Contains(s.String(), "one + 4 lines") {
		t.Errorf("there is\n%s", s)
	}
}

// Closed folds must not make it slow, however many there are.
func BenchmarkFolds(b *testing.B) {
	var sb strings.Builder
	for i := range 12_500 {
		fmt.Fprintf(&sb, "{{{ %d\nx\nx\n}}}\n", i)
	}
	ed := folded(b, sb.String())
	press := func(names ...string) {
		for _, name := range names {
			k, err := term.ParseKey(name)
			if err != nil {
				b.Fatal(err)
			}
			ev := term.KeyEvent{Key: k}
			if len(name) == 1 {
				ev.Text = name
			}
			ed.HandleKey(ev)
		}
	}
	press("z", "M", "g", "g")
	s := term.NewScreen(120, 50)
	draw(s, ed, plainLook)
	b.Run("move", func(b *testing.B) {
		for b.Loop() {
			press("j")
			draw(s, ed, plainLook)
		}
	})
	b.Run("type", func(b *testing.B) {
		press("g", "g", "i")
		for b.Loop() {
			press("a")
			draw(s, ed, plainLook)
		}
	})
}
