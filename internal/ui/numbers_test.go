package ui

import (
	"os"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

func TestLineNumbers(t *testing.T) {
	for _, c := range []struct {
		numbers config.LineNumbers
		want    string
	}{
		{config.NumbersRelative, `
   1 a
   2 b
b  1 c
   2 d`},
		{config.NumbersAbsolute, `
   1 a
   2 b
b  3 c
   4 d`},
		{config.NumbersOff, `
  a
  b
b c
  d`},
	} {
		t.Chdir(t.TempDir())
		if err := os.WriteFile("file", []byte("a\nb\nc\nd\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		ed := editor.New(noClipboard{}, nil, editor.Options{NoNumbers: c.numbers == config.NumbersOff})
		if err := ed.Open("file"); err != nil {
			t.Fatal(err)
		}
		keys(t, ed, "j", "j", "M", "b", "k")
		s := term.NewScreen(24, 6)
		draw(s, ed, guideLook(t, func(e *config.Editor) { e.LineNumbers = c.numbers }))
		check(t, s, c.want+"\n NORMAL  file  2:1  40%")
		if v := ed.Views()[0]; v.Numbered() != (c.numbers != config.NumbersOff) {
			t.Error("the view does not know of it")
		}
	}
}
