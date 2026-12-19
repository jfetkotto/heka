package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

func withTabs(t *testing.T, files ...string) *editor.Editor {
	t.Helper()
	t.Chdir(t.TempDir())
	ed := editor.New(noClipboard{}, nil, editor.Options{Tabs: editor.TabsMultiple})
	for _, f := range files {
		if err := os.WriteFile(f, []byte("text\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := ed.Open(f); err != nil {
			t.Fatal(err)
		}
	}
	return ed
}

const tabsTheme = `
"ui.background" = { bg = "#000000" }
"ui.text" = "#ffffff"
"ui.bufferline" = { fg = "#999999", bg = "#333333" }
"ui.bufferline.active" = { fg = "#ffffff", bg = "#0000ff" }
"ui.bufferline.background" = { bg = "#111111" }
`

func firstRow(s *term.Screen) string {
	row, _, _ := strings.Cut(s.String(), "\n")
	return row
}

func TestDrawTabs(t *testing.T) {
	ed := withTabs(t, "one", "two", "three", "four")
	keys(t, ed, "g", "p", "g", "p", "i", "x", "esc") // in two
	l := statusLook(t, tabsTheme, func(*config.Statusline) {})
	l.bufferline.SectionSeparators = config.SectionSeparators{Left: ">", Right: "<"}
	l.bufferline.ComponentSeparators = config.ComponentSeparators{Left: ")", Right: "("}
	s := term.NewScreen(60, 10)
	draw(s, ed, l)
	if got, want := firstRow(s), " one < two [+] > three ) four >"; got != want {
		t.Fatalf("the tabs are %q, want %q", got, want)
	}
	grey, blue, fill := term.RGB(0x33, 0x33, 0x33), term.RGB(0, 0, 255), term.RGB(0x11, 0x11, 0x11)
	for x, want := range map[int][2]term.Color{
		5:  {blue, grey}, // both shapes have the colour of the tab in view
		15: {blue, grey},
		23: {term.RGB(0x99, 0x99, 0x99), grey},
		30: {grey, fill},
	} {
		if got := s.Cell(x, 0).Style; got.Fg != want[0] || got.Bg != want[1] {
			t.Errorf("separator %d is %x on %x, want %x on %x", x, got.Fg, got.Bg, want[0], want[1])
		}
	}
	for x, want := range map[int]string{0: "one", 4: "one", 5: "", 6: "two", 14: "two", 24: "four", 40: ""} {
		got := ""
		if d := l.tabAt(x); d != nil {
			got = d.Name()
		}
		if got != want {
			t.Errorf("at %d there is %q, want %q", x, got, want)
		}
	}

	// The one in view is in sight, and what is cut off is marked.
	s = term.NewScreen(16, 10)
	for _, c := range []struct{ key, want string }{
		{"", "…e < two [+] > …"}, {"n", "…+] < three > f…"}, {"n", "… three < four >"}, {"n", " one > two [+] …"},
	} {
		if c.key != "" {
			keys(t, ed, "g", c.key)
		}
		draw(s, ed, l)
		if got := firstRow(s); got != c.want {
			t.Errorf("in little room the tabs are %q, want %q", got, c.want)
		}
	}
	if d := l.tabAt(1); d == nil || d.Name() != "one" {
		t.Error("a click is not on what is seen")
	}
	for w := range 40 {
		draw(term.NewScreen(w, 10), ed, l)
	}
}

// In every theme the tab in view can be told from the others.
func TestTabsInThemes(t *testing.T) {
	for _, name := range config.Themes("") {
		if l := lookOf("", name); l.tab == l.tabActive {
			t.Errorf("%s has one style for all tabs", name)
		}
	}
	ed := withTabs(t, "one", "two")
	s := term.NewScreen(40, 10)
	draw(s, ed, plainLook)
	if got := firstRow(s); got != " one │ two" {
		t.Errorf("by default the tabs are %q", got)
	}
}
