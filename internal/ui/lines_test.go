package ui

import (
	"os"
	"strings"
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
	ed := editor.New(noClipboard{}, nil, editor.Options{HorizontalLines: true})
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
		draw(s, ed, lined(size, "water"))
		for i, at := range [][2]int{{15, 0}, {15, 4}, {20, 4}} {
			c := s.Cell(at[0], at[1])
			if c.Text != want[i] || c.Style.Fg != term.RGB(0x60, 0x99, 0xc0) {
				t.Errorf("size %d has %q in %v at %v", size, c.Text, c.Style.Fg, at)
			}
		}
	}
	// Without a colour of its own, or one that this theme does not have, it has the usual.
	for _, name := range []string{"", "none such"} {
		l := lined(config.LineThin, name)
		if want := l.theme.Style("ui.window").Over(l.text); l.separator != want {
			t.Errorf("with %q the lines are %+v, want %+v", name, l.separator, want)
		}
	}
	// A scope follows the theme.
	for _, name := range []string{"zenbones", "nord"} {
		if err := os.WriteFile("config.toml", []byte("theme = \""+name+"\"\n[editor.split-lines]\ncolour = \"function\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		th := &themes{dir: "."}
		if _, err := (settings{th}).Reload(); err != nil {
			t.Fatal(err)
		}
		if want := th.look.theme.Style("function").Fg; want == 0 || th.look.separator.Fg != want {
			t.Errorf("in %s the lines are %v, want %v", name, th.look.separator.Fg, want)
		}
	}
	// A wrong name is told when the settings are read, but does not keep a theme from being used.
	if err := os.WriteFile("config.toml", []byte("[editor.split-lines]\ncolour = \"watr\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	th := &themes{dir: "."}
	if _, err := (settings{th}).Reload(); err == nil || !strings.Contains(err.Error(), `no colour "watr"`) || th.look != nil {
		t.Errorf("a wrong name gives %v", err)
	}
	th.editor.SplitLines.Colour = "water"
	if err := th.Use("nord"); err != nil {
		t.Error(err)
	}
	// Whatever the size of the screen, there is nothing drawn outside of it.
	for w := range 40 {
		for h := range 14 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
}

func TestDrawNoVerticalLines(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("file", []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ed := editor.New(noClipboard{}, nil, editor.Options{NoVerticalLines: true, HorizontalLines: true})
	if err := ed.Open("file"); err != nil {
		t.Fatal(err)
	}
	s := term.NewScreen(30, 8)
	draw(s, ed, plainLook)
	keys(t, ed, "C-w", "v", "C-w", "s")
	draw(s, ed, plainLook)
	check(t, s, `
   1 one          1 one

                        file
               ───────────────
                  1 one

         file   NORMAL  file
`)
}
