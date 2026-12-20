package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

func TestDrawPicker(t *testing.T) {
	ed := open(t, "x\n")
	if err := os.Mkdir("directory", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("directory/with_a_name.go", []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := term.NewScreen(30, 8)
	draw(s, ed, plainLook)
	keys(t, ed, "space", "f")
	ready := func() {
		for done := false; !done; {
			select {
			case m := <-ed.Messages():
				ed.Handle(m)
			case <-time.After(200 * time.Millisecond):
				_, _, loading := ed.Picker().Counts()
				done = !loading
			}
		}
	}
	ready()
	keys(t, ed, "e")
	draw(s, ed, plainLook)
	check(t, s, `
┌─ Files ────────────────────┐
│ e                      1/2 │
├────────────────────────────┤
│ file                       │
│ directory/with_a_name.go   │
│                            │
└────────────────────────────┘
`)
	if c := s.Cursor(); c.X != 3 || c.Y != 1 {
		t.Errorf("the cursor is at %d, %d", c.X, c.Y)
	}

	s = term.NewScreen(20, 8)
	keys(t, ed, "down")
	draw(s, ed, plainLook)
	if row := strings.Split(s.String(), "\n")[4]; row != "│ …/with_a_name.go │" {
		t.Errorf("a long path is %q", row)
	}

	s = term.NewScreen(90, 8)
	draw(s, ed, plainLook)
	ready()
	draw(s, ed, plainLook)
	if row := strings.Split(s.String(), "\n")[1]; !strings.Contains(row, "│   1 package a ") {
		t.Errorf("the preview is %q", row)
	}

	for w := range 100 {
		for h := range 9 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
}

func TestDrawPalette(t *testing.T) {
	ed := open(t, "x\n")
	s := term.NewScreen(60, 6)
	draw(s, ed, plainLook)
	keys(t, ed, "space", "?", "^", ":", "v", "s", "p")
	draw(s, ed, plainLook)
	want := "│ :vsplit                           Split the view s…  :vs │"
	if got := strings.Split(s.String(), "\n")[3]; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// In every theme it has to show what is chosen.
func TestPickedShows(t *testing.T) {
	for _, name := range config.Themes("") {
		if l := lookOf("", name); l.picked == l.text || l.picked.Bg == l.text.Bg && l.picked.Attrs&term.Reverse == 0 {
			t.Errorf("%s: the chosen row looks like the others", name)
		}
	}
}

func TestDrawUndoTree(t *testing.T) {
	ed := editor.New(noClipboard{}, nil, editor.Options{})
	press := func(keys ...string) {
		for _, name := range keys {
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
	press("i", "a", "tab", "b", "esc", "u", "i", "c", "esc", "space", "u", "down")
	s := term.NewScreen(100, 16)
	draw(s, ed, plainLook)
	for _, want := range []string{"● +c", "│ ○ +a b", "○─╯ (the beginning)", "1 - c", "  + a   b"} {
		if !strings.Contains(s.String(), want) {
			t.Errorf("%q is not in\n%s", want, s)
		}
	}
	for w := range 110 {
		for h := range 14 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
}

func TestBorderColour(t *testing.T) {
	for _, name := range config.Themes("") {
		if l := lookOf("", name); l.border != l.text {
			t.Errorf("%s has a border of %+v, and text of %+v", name, l.border, l.text)
		}
	}
	own := statusLook(t, statusTheme+"\"ui.picker.border\" = \"#123456\"\n", func(*config.Statusline) {})
	if own.border.Fg != term.RGB(0x12, 0x34, 0x56) || own.separator.Fg == own.border.Fg {
		t.Errorf("a theme's own border is %x", own.border.Fg)
	}
}

// The line that a place is in is to be seen at once, and so is what is selected in
// it.
func TestRevealedLine(t *testing.T) {
	ed := open(t, "one\n\ttwo three\nfour\n")
	s := term.NewScreen(100, 16)
	draw(s, ed, plainLook)
	keys(t, ed, "j", "w", "M", "a", "g", "g", "space", "m")
	if ed.Picker() == nil {
		t.Fatal("there is no picker of marks")
	}
	for _, name := range append(config.Themes(""), "") {
		l := lookOf("", name)
		if l.revealed == 0 || l.revealed == l.text.Bg {
			t.Errorf("%s: the line looks like the others", name)
		}
		draw(s, ed, l)
		v, _ := ed.Picker().Preview()
		if v == nil {
			t.Fatal("there is no preview")
		}
		for row, want := range []bool{false, true, false} {
			for _, x := range []int{v.X + v.Gutter, v.X + v.W - 1} {
				if got := s.Cell(x, v.Y+row).Style.Bg == l.revealed; got != want {
					t.Errorf("%s: row %d is highlighted at %d: %v", name, row, x, got)
				}
			}
		}
	}
}

func TestPreviewBelow(t *testing.T) {
	open(t, "one\ntwo\nthree\n") // makes the file
	ed := editor.New(noClipboard{}, nil, editor.Options{PreviewBelow: true})
	if err := ed.Open("file"); err != nil {
		t.Fatal(err)
	}
	s := term.NewScreen(30, 20)
	draw(s, ed, plainLook)
	keys(t, ed, "space", "b")
	draw(s, ed, plainLook)
	check(t, s, `
┌─ Buffers ──────────────────┐
│                        1/1 │
├────────────────────────────┤
│ file                       │
│                            │
│                            │
│                            │
│                            │
├───────────────────── file ─┤
│   1 one                    │
│   2 two                    │
│   3 three                  │
│                            │
│                            │
│                            │
│                            │
│                            │
│                            │
└────────────────────────────┘
`)
	keys(t, ed, "esc", "space", "u") // nothing to see, or a difference
	for w := range 100 {
		for h := range 30 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
	keys(t, ed, "esc", "space", "b")
	for w := range 100 {
		for h := range 30 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
}

// It shows how far down a long list one is.
func TestPickerPlace(t *testing.T) {
	open(t, "a\n") // in a directory of its own
	for _, below := range []bool{false, true} {
		ed := editor.New(noClipboard{}, nil, editor.Options{PreviewBelow: below})
		for i := range 41 {
			if err := ed.Open(fmt.Sprintf("f%02d", i)); err != nil {
				t.Fatal(err)
			}
		}
		s := term.NewScreen(100, 30)
		draw(s, ed, plainLook)
		keys(t, ed, "space", "b")
		draw(s, ed, plainLook)
		// bar returns the first and last row of it, counting from the list's.
		bar := func() (from, to int) {
			p := ed.Picker()
			from = -1
			for y := range p.ListH {
				if s.Cell(p.X+p.ListW+1, p.Y+3+y).Text == "█" {
					if from < 0 {
						from = y
					}
					to = y
				}
			}
			return from, to
		}
		rows := ed.Picker().ListH
		from, to := bar()
		if from != 0 || to >= rows-1 || !strings.Contains(s.String(), "1/41 ") {
			t.Errorf("at the start it is from %d to %d of %d\n%s", from, to, rows, s)
		}
		keys(t, ed, "up") // round to the last
		draw(s, ed, plainLook)
		if from, to = bar(); from == 0 || to != rows-1 || !strings.Contains(s.String(), "41/41 ") {
			t.Errorf("at the end it is from %d to %d of %d\n%s", from, to, rows, s)
		}
		keys(t, ed, "f", "0")
		draw(s, ed, plainLook)
		if !strings.Contains(s.String(), " of 41 ") {
			t.Errorf("it does not say how many there are\n%s", s)
		}
		keys(t, ed, "z", "z")
		draw(s, ed, plainLook)
		if from, _ = bar(); from >= 0 || !strings.Contains(s.String(), "0/0 of 41 ") {
			t.Errorf("with nothing there it is\n%s", s)
		}
		keys(t, ed, "esc")
	}
}
