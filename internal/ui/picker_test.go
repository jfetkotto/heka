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
	want := "│ :vsplit                           Split side by si…  :vs │"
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

// It shows how far down the list one is.
// What cannot be shown takes a column too, which the cursor is to be after.
func TestPromptCursor(t *testing.T) {
	for _, in := range []string{"plain", "漢字", "a\tb\tc", "a\x1b[31mb", "a\u200bb", "a\xe9\u0301b", strings.Repeat("a\tb", 40)} {
		for _, with := range [][]string{{"/"}, {"space", "b"}} {
			ed := open(t, "one\n")
			s := term.NewScreen(60, 10)
			keys(t, ed, with...)
			ed.HandlePaste(in)
			draw(s, ed, plainLook)
			c := s.Cursor()
			if last := s.Cell(c.X-1, c.Y); last.Width != 0 && !strings.HasSuffix(in, last.Text) || s.Cell(c.X, c.Y).Text != " " {
				t.Errorf("%q in %q: the cursor is in column %d, between %q and %q", in, with, c.X, last.Text, s.Cell(c.X, c.Y).Text)
			}
		}
	}
}

func TestPickerPlace(t *testing.T) {
	ed := open(t, "a\n")
	for i := range 40 {
		if err := ed.Open(fmt.Sprintf("f%02d", i)); err != nil {
			t.Fatal(err)
		}
	}
	keys(t, ed, "space", "b")
	for _, c := range []struct{ key, want string }{{"", " 1/41 "}, {"down", " 2/41 "}, {"up", " 1/41 "}, {"up", " 41/41 "}, {"z", " 0/0 "}} {
		if c.key != "" {
			keys(t, ed, c.key)
		}
		s := term.NewScreen(100, 30)
		draw(s, ed, plainLook)
		if !strings.Contains(s.String(), c.want) {
			t.Errorf("after %q it does not say %s\n%s", c.key, c.want, s)
		}
	}
}

func TestDrawDiffTabs(t *testing.T) {
	for _, tab := range []int{2, 8} {
		s := term.NewScreen(30, 2)
		drawDiff(s, plainLook, []editor.DiffLine{{Kind: editor.DiffAdded, Text: "\tx"}}, tab, 0, 0, 30, 2)
		if row := strings.Split(s.String(), "\n")[0]; !strings.HasSuffix(strings.TrimRight(row, " "), "+ "+strings.Repeat(" ", tab)+"x") {
			t.Errorf("with tabs of %d it is %q", tab, row)
		}
	}
}

func TestInSight(t *testing.T) {
	for _, c := range []struct {
		line  string
		at, w int
		want  string
	}{
		{"", 0, 5, ""}, {"abc", 3, 5, "abc"}, {"abcde", 5, 5, "bcde"}, {"abcdefgh", 5, 5, "bcdefgh"}, {"abcdefgh", 2, 5, "abcdefgh"},
		{"🙂🙂🙂", 12, 5, "🙂🙂"}, {"a🙂🙂", 9, 5, "🙂🙂"}, {"abc", 3, 0, ""}, {"abc", 2, -3, "c"}, {"e\u0301e\u0301e\u0301", 9, 3, "e\u0301e\u0301"},
	} {
		got, at := inSight(c.line, c.at, c.w)
		if got != c.want || at != c.at-(len(c.line)-len(c.want)) {
			t.Errorf("%q at %d in %d columns is %q at %d, want %q", c.line, c.at, c.w, got, at, c.want)
		}
	}
	// As much as can be pasted by mistake must not take seconds.
	long := strings.Repeat("some text ", 100_000)
	began := time.Now()
	for range 20 {
		inSight(long, len(long), 80)
	}
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("20 frames take %v", took)
	}
}
