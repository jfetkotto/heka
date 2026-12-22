package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

// Every name in the list can be used in the settings, in every theme.
func TestThemeColoursAreAccepted(t *testing.T) {
	for _, name := range config.Themes("") {
		th := &themes{editor: config.Default().Editor}
		if err := th.Use(name); err != nil {
			t.Fatal(err)
		}
		var seen []string
		for _, g := range th.Colours() {
			for _, c := range g.Colours {
				if slices.Contains(seen, c.Name) {
					t.Errorf("%s has %q twice", name, c.Name)
				}
				seen = append(seen, c.Name)
				e := config.Default().Editor
				e.TodoWords = []any{[]any{"TODO", c.Name}}
				e.SplitLines.Colour = c.Name
				if err := e.CheckTheme(th.look.theme); err != nil {
					t.Errorf("%s: %v", name, err)
				}
			}
		}
		for _, want := range append([]string{"function", "comment", "ui.linenr"}, config.Messages...) {
			if !slices.Contains(seen, want) {
				t.Errorf("%s does not list %q", name, want)
			}
		}
	}
}

func TestDrawThemeColours(t *testing.T) {
	t.Chdir(t.TempDir())
	th := &themes{editor: config.Default().Editor}
	if err := th.Use("zenbones"); err != nil {
		t.Fatal(err)
	}
	ed := editor.New(noClipboard{}, nil, editor.Options{Themes: th})
	ed.Resize(80, 40)
	run := func(s string) {
		t.Helper()
		for _, r := range s {
			ed.HandleKey(term.KeyEvent{Key: term.Key{Code: r}, Text: string(r)})
		}
		enter, err := term.ParseKey("ret")
		if err != nil {
			t.Fatal(err)
		}
		ed.HandleKey(term.KeyEvent{Key: enter})
	}
	// swatch returns the colour shown before a name, and its row.
	swatch := func(name string) (term.Color, string) {
		t.Helper()
		v := ed.View()
		s := v.Doc().Text().String()
		for _, line := range strings.SplitAfter(s, "\n") {
			if f := strings.Fields(line); len(f) > 2 && f[1] == name {
				at := strings.Index(s, line) + 2
				return th.look.styles(v.Doc(), at, at+3, nil)[0].Fg, line
			}
		}
		t.Fatalf("%q is not in the list:\n%s", name, s)
		return 0, ""
	}
	run(":theme-colours")
	if len(ed.Views()) != 2 {
		t.Fatalf("there are %d views", len(ed.Views()))
	}
	if c, row := swatch("water"); c != term.RGB(0x60, 0x99, 0xc0) || !strings.Contains(row, "#6099c0") {
		t.Errorf("water is %v in %q", c, row)
	}
	before, _ := swatch("function")
	run(":theme nord")
	after, _ := swatch("function")
	if want := th.look.theme.Style("function").Fg; after != want || after == before {
		t.Errorf("after a change of theme function is %v, want %v", after, want)
	}
	if s := ed.View().Doc().Text().String(); strings.Contains(s, "water") || !strings.Contains(s, "colours of nord") {
		t.Errorf("the list is still that of the other theme:\n%s", s)
	}
	run(":theme-colours")
	if len(ed.Views()) != 2 {
		t.Errorf("a second list gives %d views", len(ed.Views()))
	}
}
