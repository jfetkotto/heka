package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

type noClipboard struct{}

func (noClipboard) Copy(string) error      { return nil }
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
	draw(s, ed)
	check(t, s, `
   1 one
   2     two 漢字
   1 three

 NOR  file           2:5  50%
`)
	if c := s.Cursor(); c.X != 9 || c.Y != 1 || c.Shape != term.BlockCursor {
		t.Errorf("cursor is %+v", c)
	}
	keys(t, ed, "i", "x")
	draw(s, ed)
	if c := s.Cursor(); c.X != 10 || c.Shape != term.BarCursor {
		t.Errorf("cursor is %+v when inserting", c)
	}
	if !strings.Contains(s.String(), "INS  file [+]") {
		t.Errorf("status line in\n%s", s)
	}
	keys(t, ed, "esc", ":", "w", "q")
	draw(s, ed)
	if c := s.Cursor(); c.X != 3 || c.Y != 5 {
		t.Errorf("cursor is %+v in the prompt", c)
	}
}

// A selection shows on the line ends in it, and other cursors show.
func TestDrawSelection(t *testing.T) {
	ed := open(t, "ab\ncd\n")
	s := term.NewScreen(20, 6)
	keys(t, ed, "x")
	draw(s, ed)
	for x, want := range []term.Style{selected, selected, selected, plain} {
		if got := s.Cell(5+x, 0).Style; got != want {
			t.Errorf("column %d is %+v", x, got)
		}
	}
	if got := s.Cell(5, 1).Style; got != plain {
		t.Errorf("the next line is %+v", got)
	}
	keys(t, ed, "g", "h", "C")
	draw(s, ed)
	if got := s.Cell(5, 0).Style; got != otherCursor {
		t.Errorf("the other cursor is %+v", got)
	}
}

func TestDrawScrolledRight(t *testing.T) {
	ed := open(t, "漢字漢字漢字漢字漢字漢字漢字漢字x\nab\n")
	s := term.NewScreen(15, 4)
	keys(t, ed, "g", "l")
	draw(s, ed)
	c := s.Cursor()
	if g := s.Cell(c.X, c.Y).Text; g != "x" {
		t.Errorf("the cursor is on %q in\n%s", g, s)
	}
}

// No size may panic, however small.
func TestDrawAnySize(t *testing.T) {
	ed := open(t, "one\n\ttwo 漢字\nthree\n")
	keys(t, ed, "%", "s", "o", "ret")
	for w := range 12 {
		for h := range 6 {
			draw(term.NewScreen(w, h), ed)
		}
	}
	keys(t, ed, ":", "a", "b", "c")
	for w := range 12 {
		draw(term.NewScreen(w, 3), ed)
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
			draw(s, ed)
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
				draw(s, ed)
			}
		})
	}
}
