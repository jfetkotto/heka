package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

// Text, guides, the cursor and the mouse all go by the same tabs.
func TestTabsOfProject(t *testing.T) {
	for _, c := range []struct {
		tab  int
		want string
	}{
		{2, "\n   1 a\n   1 │ b\n   2 │ │ c d\n NORMAL  file.txt              1:1  25%"},
		{4, "\n   1 a\n   1 │   b\n   2 │   │   c   d\n NORMAL  file.txt              1:1  25%"},
		{8, "\n   1 a\n   1 │       b\n   2 │       │       c       d\n NORMAL  file.txt              1:1  25%"},
	} {
		t.Chdir(t.TempDir())
		for name, s := range map[string]string{"file.txt": "a\n\tb\n\t\tc\td\n", ".editorconfig": fmt.Sprintf("root=true\n[*]\nindent_style=tab\nindent_size=%d\n", c.tab)} {
			if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		ed := editor.New(noClipboard{}, nil, editor.Options{EditorConfig: true})
		if err := ed.Open("file.txt"); err != nil {
			t.Fatal(err)
		}
		s := term.NewScreen(40, 5)
		l := guideLook(t, func(e *config.Editor) { e.IndentGuides.Show = true })
		draw(s, ed, l)
		check(t, s, c.want)
		position := func(want int) {
			t.Helper()
			draw(s, ed, l)
			if at := fmt.Sprintf(" 3:%d ", want); !strings.Contains(s.String(), at) {
				t.Errorf("tabs of %d: the cursor is not at %s in\n%s", c.tab, at, s)
			}
		}
		keys(t, ed, "j", "j", "g", "l")
		position(3*c.tab + 1)
		x := ed.Views()[0].Gutter + 2*c.tab
		ed.HandleMouse(term.MouseEvent{Button: term.LeftButton, X: x, Y: 2, Action: term.MousePress})
		position(2*c.tab + 1)
	}
}
