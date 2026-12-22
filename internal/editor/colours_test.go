package editor

import (
	"fmt"
	"testing"
)

// fakeThemes has a theme with n colours.
type fakeThemes struct{ n int }

func (f *fakeThemes) Names() []string  { return nil }
func (f *fakeThemes) Current() string  { return "fake" }
func (f *fakeThemes) Use(string) error { return nil }
func (f *fakeThemes) Save() error      { return nil }
func (f *fakeThemes) Colours() []ColourGroup {
	g := ColourGroup{Title: "all"}
	for i := range f.n {
		g.Colours = append(g.Colours, NamedColour{fmt.Sprint("c", i), "#000000"})
	}
	return []ColourGroup{g}
}

// What points into the list has to stay inside of it when another theme has fewer colours.
func TestColoursKeepPlaces(t *testing.T) {
	for _, keys := range []string{"'a", "<C-o>", "<C-o><C-o>", "g'", "j"} {
		e := newTest(t, "#[x|]#")
		themes := &fakeThemes{50}
		e.options.Themes = themes
		feed(t, e, ":theme-colours<ret>/c45<ret>Magg/c40<ret>gg")
		d := e.view.doc
		themes.n = 2
		if err := e.useTheme("other"); err != nil {
			t.Fatal(err)
		}
		e.places(func(p *place) {
			if p.doc == d && (p.at.From() < 0 || p.at.To() > d.text.Len()) {
				t.Errorf("a place is at %v of %d", p.at, d.text.Len())
			}
		})
		feed(t, e, keys)
		if at := e.view.sel.Primary(); at.To() > e.view.doc.text.Len() {
			t.Errorf("%s goes to %v of %d", keys, at, e.view.doc.text.Len())
		}
	}
}
