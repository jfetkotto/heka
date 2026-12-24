package ui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
)

var plainLook = lookOf("", "")

func lookOf(dir, name string) *look {
	theme, err := config.LoadTheme(dir, name)
	if err != nil {
		panic(err)
	}
	return newLook(theme, config.Default().Editor)
}

type noClipboard struct{}

func (noClipboard) Copy(string) error      { return nil }
func (noClipboard) Waits() bool            { return false }
func (noClipboard) Paste() (string, error) { return "", term.ErrNoClipboard }

func open(t *testing.T, s string) *editor.Editor {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.WriteFile("file", []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	ed := editor.New(noClipboard{}, nil, editor.Options{})
	if err := ed.Open(filepath.Join(".", "file")); err != nil {
		t.Fatal(err)
	}
	return ed
}

func keys(t *testing.T, ed *editor.Editor, names ...string) {
	t.Helper()
	for _, name := range names {
		k, err := term.ParseKey(name)
		if err != nil {
			t.Fatal(err)
		}
		ev := term.KeyEvent{Key: k}
		if len(name) == 1 {
			ev.Text = name
		}
		ed.HandleKey(ev)
	}
}

func check(t *testing.T, s *term.Screen, want string) {
	t.Helper()
	var got []string
	for _, l := range strings.Split(strings.TrimRight(s.String(), "\n"), "\n") {
		got = append(got, strings.TrimRight(l, " "))
	}
	if g := strings.TrimRight(strings.Join(got, "\n"), "\n"); g != strings.Trim(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", g, strings.Trim(want, "\n"))
	}
}

func TestDraw(t *testing.T) {
	ed := open(t, "one\n\ttwo 漢字\nthree\n")
	s := term.NewScreen(30, 6)
	keys(t, ed, "j", "l")
	draw(s, ed, plainLook)
	check(t, s, `
   1 one
   2 │   two 漢字
   1 three

 NORMAL  file        2:5  50%
`)
	if c := s.Cursor(); c.X != 9 || c.Y != 1 || c.Shape != term.BlockCursor {
		t.Errorf("cursor is %+v", c)
	}
	keys(t, ed, "i", "x")
	draw(s, ed, plainLook)
	if c := s.Cursor(); c.X != 10 || c.Shape != term.BarCursor {
		t.Errorf("cursor is %+v when inserting", c)
	}
	if !strings.Contains(s.String(), "INSERT  file [+]") {
		t.Errorf("status line in\n%s", s)
	}
	keys(t, ed, "esc", ":", "w", "q")
	draw(s, ed, plainLook)
	if c := s.Cursor(); c.X != 3 || c.Y != 5 {
		t.Errorf("cursor is %+v in the prompt", c)
	}
}

func TestDrawSplits(t *testing.T) {
	ed := open(t, "one\n漢字漢字漢\nthree\n")
	s := term.NewScreen(32, 10)
	draw(s, ed, plainLook)
	keys(t, ed, "C-w", "v", "j", "C-w", "s")
	draw(s, ed, plainLook)
	check(t, s, `
   1 one       │   1 one
   1 漢字漢字漢│   2 漢字漢字漢
   2 three     │   1 three
               │         file
               │   1 one
               │   2 漢字漢字漢
               │   1 three
               │
         file  │ NORMAL  file
`)
	if c := s.Cursor(); c.X != 21 || c.Y != 5 {
		t.Errorf("cursor is %+v", c)
	}
	if got := s.Cell(5, 0).Style; got != plainLook.cursor {
		t.Errorf("the cursor of another view is %+v", got)
	}
}

// A selection shows on the line ends in it, and other cursors show.
func TestDrawSelection(t *testing.T) {
	ed := open(t, "ab\ncd\n")
	s := term.NewScreen(20, 6)
	keys(t, ed, "x")
	draw(s, ed, plainLook)
	for x, want := range []term.Style{plainLook.primarySelected, plainLook.primarySelected, plainLook.primarySelected, plainLook.text} {
		if got := s.Cell(5+x, 0).Style; got != want {
			t.Errorf("column %d is %+v", x, got)
		}
	}
	if got := s.Cell(5, 1).Style; got != plainLook.text {
		t.Errorf("the next line is %+v", got)
	}
	keys(t, ed, "g", "h", "C")
	draw(s, ed, plainLook)
	if got := s.Cell(5, 0).Style; got != plainLook.cursor {
		t.Errorf("the other cursor is %+v", got)
	}
}

// What is typed before an accent is one character with it on the screen, and the cursor between
// them shows there, as does that of another selection.
func TestDrawCursorInCharacter(t *testing.T) {
	ed := open(t, "\u0301y\n\u0301y\n")
	s := term.NewScreen(20, 6)
	keys(t, ed, "C", "i", "b")
	draw(s, ed, plainLook)
	if got := s.Cell(5, 1).Text; got != "b\u0301" {
		t.Fatalf("there is %q", got)
	}
	if c := s.Cursor(); c.X != 5 || c.Y != 1 || c.Shape != term.BarCursor {
		t.Errorf("the cursor is at %d, %d, of shape %v", c.X, c.Y, c.Shape)
	}
	for x, want := range []term.Style{plainLook.cursor, plainLook.text} {
		if got := s.Cell(5+x, 0).Style; got != want {
			t.Errorf("column %d of the other line is %+v", x, got)
		}
	}
}

// A theme that has a style for the cursor gets a drawn one, in block shape.
func TestDrawThemeCursor(t *testing.T) {
	ed := open(t, "ab\n")
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	theme := "'ui.cursor.primary' = { fg = 'black', bg = 'red' }\n'ui.background' = { bg = 'blue' }\n'ui.text' = 'white'\n"
	if err := os.WriteFile(filepath.Join(dir, "themes", "x.toml"), []byte(theme), 0o644); err != nil {
		t.Fatal(err)
	}
	l := lookOf(dir, "x")
	s := term.NewScreen(20, 4)
	draw(s, ed, l)
	if got := s.Cell(5, 0).Style; got.Bg != term.Palette(1) || s.Cursor().Shape != term.HiddenCursor {
		t.Errorf("cursor is %+v, and the terminal's %+v", got, s.Cursor())
	}
	if got := s.Cell(6, 0).Style; got.Bg != term.Palette(4) || got.Fg != term.Palette(15) {
		t.Errorf("text is %+v", got)
	}
	if got := s.Cell(15, 1).Style; got.Bg != term.Palette(4) {
		t.Errorf("where there is no text it is %+v", got)
	}
	keys(t, ed, "i")
	draw(s, ed, l)
	if c := s.Cursor(); c.Shape != term.BarCursor || s.Cell(5, 0).Style.Bg == term.Palette(1) {
		t.Errorf("cursor is %+v when inserting", c)
	}
}

func TestDrawScrolledRight(t *testing.T) {
	ed := open(t, "漢字漢字漢字漢字漢字漢字漢字漢字x\nab\n")
	s := term.NewScreen(15, 4)
	keys(t, ed, "g", "l")
	draw(s, ed, plainLook)
	c := s.Cursor()
	if g := s.Cell(c.X, c.Y).Text; g != "x" {
		t.Errorf("the cursor is on %q in\n%s", g, s)
	}
}

// No size may panic, however small.
func TestDrawAnySize(t *testing.T) {
	ed := open(t, "one\n\ttwo 漢字\nthree\n")
	keys(t, ed, "%", "s", "o", "ret")
	for w := range 60 {
		draw(term.NewScreen(w, 4), ed, statusLook(t, statusTheme, arrows))
	}
	for w := range 12 {
		for h := range 6 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
	draw(term.NewScreen(80, 40), ed, plainLook)
	keys(t, ed, "C-w", "v", "C-w", "s", "C-w", "v")
	for w := range 24 {
		for h := range 12 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
	keys(t, ed, ":", "a", "b", "c")
	for w := range 12 {
		draw(term.NewScreen(w, 3), ed, plainLook)
	}
}

// A key in a large file, with the frame that follows it.
func BenchmarkKey(b *testing.B) {
	for _, c := range []struct {
		name string
		keys []string
	}{
		{"move", []string{"j", "k"}},
		{"type", []string{"x", "y"}},
		{"search", []string{"n", "N"}},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.Chdir(b.TempDir())
			if err := os.WriteFile("file", []byte(strings.Repeat("\tassign data_o = valid_i ? data_i : '0;\n", 50_000)), 0o644); err != nil {
				b.Fatal(err)
			}
			ed := editor.New(noClipboard{}, nil, editor.Options{})
			if err := ed.Open("file"); err != nil {
				b.Fatal(err)
			}
			s := term.NewScreen(200, 60)
			draw(s, ed, plainLook)
			press := func(name string) {
				k, _ := term.ParseKey(name)
				ed.HandleKey(term.KeyEvent{Key: k, Text: name})
			}
			for _, k := range "/valid" {
				press(string(k))
			}
			press("ret")
			for _, k := range "25000G" {
				press(string(k))
			}
			if c.name == "type" {
				press("i")
			}
			for i := 0; b.Loop(); i++ {
				press(c.keys[i%len(c.keys)])
				draw(s, ed, plainLook)
			}
		})
	}
}

func TestDrawMenu(t *testing.T) {
	ed := open(t, "one\n")
	s := term.NewScreen(44, 12)
	keys(t, ed, ":", "b", "u", "tab")
	draw(s, ed, plainLook)
	got := strings.Split(s.String(), "\n")
	if l := strings.TrimRight(got[10], " "); !strings.Contains(l, "buffer-") {
		t.Errorf("menu is %q", l)
	}
	if !strings.HasPrefix(got[11], ":buffer-close") {
		t.Errorf("prompt is %q", got[11])
	}
	chosen := 0
	for y := range 11 {
		for x := range 44 {
			if s.Cell(x, y).Style == plainLook.menuChosen {
				chosen++
			}
		}
	}
	if want := len(" buffer-previous "); chosen != want {
		t.Errorf("%d cells are chosen, want %d", chosen, want)
	}
	for w := range 30 {
		for h := range 14 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
}

// A theme can give the status line a background. If it does not, it has that of
// the text.
func TestStatusBackground(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		status string
		want   term.Color
	}{
		{`{ fg = "#040506" }`, term.RGB(1, 2, 3)},
		{`{ fg = "#040506", bg = "#070809" }`, term.RGB(7, 8, 9)},
	} {
		theme := "\"ui.background\" = { bg = \"#010203\" }\n\"ui.statusline\" = " + c.status + "\n"
		if err := os.WriteFile(filepath.Join(dir, "themes", "mine.toml"), []byte(theme), 0o644); err != nil {
			t.Fatal(err)
		}
		if l := lookOf(dir, "mine"); l.status.Bg != c.want || l.statusInactive.Bg != c.want {
			t.Errorf("with %s the backgrounds are %v and %v, want %v", c.status, l.status.Bg, l.statusInactive.Bg, c.want)
		}
	}
}

func TestDrawMarks(t *testing.T) {
	ed := open(t, "one\ntwo\nthree\nfour\n")
	s := term.NewScreen(30, 7)
	draw(s, ed, plainLook)
	keys(t, ed, "M", "a", "M", "b", "j", "j", "M")
	ed.HandleKey(term.KeyEvent{Key: term.Key{Code: '漢'}, Text: "漢"}) // too wide to show
	draw(s, ed, plainLook)
	check(t, s, `
b  2 one
   1 two
•  3 three
   1 four

 NORMAL  file        3:1  60%
marked as 漢
`)
	if s.Cell(0, 0).Style == s.Cell(3, 0).Style {
		t.Error("a mark looks like a line number")
	}
	keys(t, ed, "g", "g", "O", "esc")
	draw(s, ed, plainLook)
	if s.Cell(0, 1).Text != "b" || s.Cell(0, 0).Text != " " {
		t.Error("the mark did not move with its line")
	}
}

func TestMarksShow(t *testing.T) {
	for _, name := range config.Themes("") {
		if l := lookOf("", name); l.mark == l.text || l.mark == l.number || l.mark.Fg == l.mark.Bg && l.mark.Fg != 0 || l.label.Fg == l.text.Fg && l.label.Attrs&term.Reverse == 0 {
			t.Errorf("%s: marks or labels cannot be told from the rest", name)
		}
	}
}

func TestDrawLabels(t *testing.T) {
	ed := open(t, "one two x\n\t漢字 four\n")
	s := term.NewScreen(30, 5)
	draw(s, ed, plainLook)
	keys(t, ed, "w", "g", "w")
	draw(s, ed, plainLook)
	check(t, s, `
   1 abe aao x
   1 │   ac字 adur

 NORMAL  file    gw  1:4  33%
`)
	keys(t, ed, "esc")
	draw(s, ed, plainLook)
	if strings.Contains(s.String(), "ad") {
		t.Error("the labels are still there")
	}
}

func TestDrawHints(t *testing.T) {
	ed := open(t, "a\n")
	s := term.NewScreen(70, 20)
	keys(t, ed, "m")
	if _, h := ed.Hints(); h != nil {
		t.Error("there are hints though they are off")
	}
	ed = editor.New(noClipboard{}, nil, editor.Options{KeyHints: true})
	keys(t, ed, "z")
	draw(s, ed, plainLook)
	check(t, s, `
   1


                         ┌─ z ───────────────────────────────────────┐
                         │ z  Scroll cursor to centre                │
                         │ t  Scroll cursor to top                   │
                         │ b  Scroll cursor to bottom                │
                         │ j  Scroll down                            │
                         │ k  Scroll up                              │
                         │ a  Toggle fold                            │
                         │ o  Open fold                              │
                         │ c  Close fold                             │
                         │ O  Open fold and all inside               │
                         │ C  Close fold and all inside              │
                         │ R  Open all folds                         │
                         │ M  Close all folds                        │
                         │ f  Add fold markers around selected lines │
                         └───────────────────────────────────────────┘
 NORMAL  [scratch]                                       z  1:1  100%
`)
	keys(t, ed, "esc")
	if _, h := ed.Hints(); h != nil {
		t.Error("they are still there")
	}
	keys(t, ed, "m", "i")
	if typed, h := ed.Hints(); typed != "m i" || len(h) != 5 { // those of any text
		t.Errorf("after %s there are %v", typed, h)
	}
	keys(t, ed, "p", "M", "x", "'")
	if _, h := ed.Hints(); len(h) != 1 || h[0].Keys != "x" {
		t.Errorf("for a mark there are %v", h)
	}
	keys(t, ed, "esc", "space")
	for w := range 130 {
		for h := range 20 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
}

func TestDrawInlay(t *testing.T) {
	const line = "a := f(1)"
	hints := []editor.InlayHint{{At: 1, Text: " int", Width: 4}, {At: 7, Text: "é: ", Width: 3, Ahead: true}, {At: 9, Text: "!", Width: 1}}
	draw := func(left, cursor int, mode editor.Mode) (string, int) {
		s := term.NewScreen(12, 1)
		s.Clear(plainLook.text)
		styles := make([]term.Style, len(line))
		at := edit.Point(cursor)
		drawLine(s, plainLook, lineView{text.New(line), 0, len(line), left, 0, 12, 0, styles, 0, hints, 4, 0, 0}, []edit.Range{at}, at, cursor, mode)
		return strings.TrimRight(s.String(), "\n"), s.Cursor().X
	}
	for _, c := range []struct {
		left, cursor int
		mode         editor.Mode
		want         string
		x            int
	}{
		{0, 0, editor.Normal, "a int := f(é", 0},
		{0, 1, editor.Normal, "a int := f(é", 5},
		{0, 1, editor.Insert, "a int := f(é", 1}, // what is typed goes before it
		{3, 7, editor.Insert, "nt := f(é: 1", 11},
		{6, 9, editor.Insert, ":= f(é: 1)!", 10},
	} {
		if got, x := draw(c.left, c.cursor, c.mode); got != c.want || x != c.x {
			t.Errorf("%+v is %q with the cursor at %d", c, got, x)
		}
	}
}

// Uses of a name come by themselves, so they must be seen and yet not be taken for
// a selection.
func TestUsesStyle(t *testing.T) {
	for _, name := range config.Themes("") {
		l := lookOf("", name)
		for _, st := range l.uses {
			if over := st.Over(l.text); over == l.text || over.Bg == l.selected.Over(l.text).Bg && st.Underline == 0 {
				t.Errorf("%s shows them as %+v", name, st)
			}
		}
	}
}

func TestDrawColour(t *testing.T) {
	s := term.NewScreen(12, 1)
	h := editor.InlayHint{At: 0, Width: 2, Ahead: true, Colour: &lsp.Colour{Red: 1, Alpha: 1}}
	drawLine(s, plainLook, lineView{text.New("red"), 0, 3, 0, 0, 12, 0, make([]term.Style, 3), 0, []editor.InlayHint{h}, 4, 0, 0}, nil, edit.Point(-1), -1, editor.Normal)
	if got := strings.TrimSpace(s.String()); got != "■ red" || s.Cell(0, 0).Style.Fg != term.RGB(255, 0, 0) {
		t.Errorf("it is %q in %v", got, s.Cell(0, 0).Style)
	}
}

// Of very long lines only what is in sight is looked at, and that has to show as if all
// of it were.
func TestDrawLongLine(t *testing.T) {
	colours := lookOf("", "catppuccin_mocha")
	t.Chdir(t.TempDir())
	line := "[" + strings.Repeat(`{"plain": [1, true, "漢字 é"]},	`, 2500) + "{}]\n"
	if err := os.WriteFile("a.json", []byte("[\n"+line+","+line+"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	show := func() (out []string) {
		ed := editor.New(noClipboard{}, nil, editor.Options{})
		if err := ed.Open("a.json"); err != nil {
			t.Fatal(err)
		}
		for limit := time.After(20 * time.Second); len(ed.View().Doc().Highlights(0, 50)) == 0; {
			select {
			case m := <-ed.Messages():
				ed.Handle(m)
			case <-limit:
				t.Fatal("not parsed")
			}
		}
		screen := term.NewScreen(40, 6)
		keys(t, ed, "j")
		for range 12 {
			keys(t, ed, "4", "7", "l", "v", "3", "l", "esc")
			draw(screen, ed, colours)
			for y := range 4 {
				for x := range 40 {
					out = append(out, fmt.Sprint(screen.Cell(x, y)))
				}
			}
		}
		return out
	}
	parts := show()
	defer func(a, b int) { maxStyled, maxSkipped = a, b }(maxStyled, maxSkipped)
	maxStyled, maxSkipped = math.MaxInt, math.MaxInt
	if !slices.Equal(parts, show()) {
		t.Error("a long line shows differently")
	}
}
