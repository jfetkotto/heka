package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

// Between a symbol and the number there is always a space, for icons that are wider than a column.
func TestGutterRoom(t *testing.T) {
	t.Chdir(t.TempDir())
	for lines, want := range map[int]string{9: "a  9 x", 99: "a 99 x", 100: "a 100 x", 999: "a 999 x", 1000: "a 1000 x", 12345: "a 12345 x"} {
		if err := os.WriteFile("a.txt", []byte(strings.Repeat("x\n", lines-1)+"x"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, numbers := range []config.LineNumbers{config.NumbersRelative, config.NumbersAbsolute} {
			ed := editor.New(noClipboard{}, nil, editor.Options{})
			if err := ed.Open("a.txt"); err != nil {
				t.Fatal(err)
			}
			l := guideLook(t, func(c *config.Editor) { c.LineNumbers = numbers })
			s := term.NewScreen(40, 8)
			draw(s, ed, l)
			keys(t, ed, "g", "e", "M", "a")
			draw(s, ed, l)
			v := ed.Views()[0]
			row := v.RowOf(lines - 1)
			got := ""
			for x := range v.Gutter + 1 {
				got += s.Cell(x, v.Y+row).Text
			}
			if got = strings.ReplaceAll(got, "\x00", " "); got != want {
				t.Errorf("%d lines: the last is %q, want %q", lines, got, want)
			}
		}
	}
}
