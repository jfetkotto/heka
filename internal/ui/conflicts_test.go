package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

func TestDrawConflict(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("a", []byte("same\n<<<<<<< HEAD\nours\n||||||| b\nbase\n=======\ntheirs\n>>>>>>> other\nsame\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ed := editor.New(nil, nil, editor.Options{})
	ed.Resize(40, 12)
	if err := ed.Open("a"); err != nil {
		t.Fatal(err)
	}
	theme, err := config.LoadTheme("", "catppuccin_mocha")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []*look{plainLook, newLook(theme, config.Default().Editor)} {
		s := term.NewScreen(40, 12)
		draw(s, ed, l)
		got := strings.Split(s.String(), "\n")
		for row, want := range map[int]string{2: "<ours", 4: "|base", 6: ">theirs"} {
			if !strings.Contains(got[row], want) {
				t.Errorf("row %d is %q, want %q", row, got[row], want)
			}
		}
		if l == plainLook {
			continue
		}
		behind := map[term.Color]bool{}
		for _, row := range []int{0, 2, 4, 6} {
			behind[s.Cell(30, row).Style.Bg] = true
		}
		if len(behind) != 4 {
			t.Errorf("there are %d colours behind the text, want 4", len(behind))
		}
	}
}
