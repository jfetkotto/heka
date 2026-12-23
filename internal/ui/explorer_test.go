package ui

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

func TestDrawExplorer(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("there is no git")
	}
	dir := t.TempDir() + "/top"
	if err := os.MkdirAll(dir+"/src", 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	for _, name := range []string{"a", "src/b", "a_name_that_is_too_long_for_it"} {
		if err := os.WriteFile(name, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("git", "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("%s", out)
	}
	ed := editor.New(noClipboard{}, nil, editor.Options{Git: true, ProjectMarkers: []string{".git"}, ExplorerWidth: 22})
	ed.Resize(66, 8)
	if err := ed.Open("a"); err != nil {
		t.Fatal(err)
	}
	ed.HandleKey(term.KeyEvent{Key: term.Key{Code: ' '}, Text: " "})
	ed.HandleKey(term.KeyEvent{Key: term.Key{Code: 'e'}, Text: "e"})
	s := term.NewScreen(66, 9)
	for limit := time.After(20 * time.Second); !strings.Contains(s.String(), "a                ? │") || !strings.Contains(s.String(), "main  a "); {
		select {
		case m := <-ed.Messages():
			ed.Handle(m)
			draw(s, ed, plainLook)
		case <-limit:
			t.Fatalf("there are no signs in\n%s", s)
		}
	}
	check(t, s, `
 top/               ● │   1 x
 ▸ src/             ● │
   a                ? │
   a_name_that_is_t ? │
                      │
                      │
                      │
 NORMAL  [top]    75% │         main  a                  1:1  50%
ret: open, a: create, r: rename, d: delete, s: stage, u: unstage,`)
	// The names of what is selected are underlined, and nothing has a colour behind it.
	underlined := func() (out string) {
		for y := range 7 {
			for x := range 22 {
				c := s.Cell(x, y)
				if c.Style.Underline != 0 {
					out += c.Text
				}
				if c.Style.Bg != plainLook.text.Bg {
					t.Errorf("there is a colour behind %d,%d", x, y)
				}
			}
		}
		return out
	}
	if got := underlined(); got != "a" {
		t.Errorf("underlined is %q", got)
	}
	for _, k := range "ggxx" {
		ed.HandleKey(term.KeyEvent{Key: term.Key{Code: k}, Text: string(k)})
	}
	draw(s, ed, plainLook)
	if got := underlined(); got != "top/src/" {
		t.Errorf("of two rows underlined is %q", got)
	}
	for w := range 90 {
		for h := range 8 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
	// No list has a place in it, but in a preview it is drawn as any text is.
	v := *ed.View()
	v.Preview, v.Reveal = true, true
	drawText(s, ed, plainLook, &v)
}

func TestDrawGuide(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{".top", "a"} {
		if err := os.WriteFile(name, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ed := editor.New(noClipboard{}, nil, editor.Options{ProjectMarkers: []string{".top"}, ExplorerWidth: 32, ExplorerKeys: true})
	ed.Resize(100, 18)
	if err := ed.Open("a"); err != nil {
		t.Fatal(err)
	}
	keys(t, ed, "space", "e")
	s := term.NewScreen(100, 19)
	draw(s, ed, plainLook)
	var got []string
	for _, line := range strings.Split(s.String(), "\n")[10:17] {
		got = append(got, strings.TrimRight(strings.Split(line, "│")[0], " "))
	}
	want := []string{
		strings.Repeat("─", 32),
		" ret open       a create",
		" C-s split      r rename",
		" C-v vsplit     d delete",
		" .   show all   s stage",
		" l   expand     u unstage",
		" h   collapse   space e hide",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the guide is\n%s", strings.Join(got, "\n"))
	}
	lit := s.Cell(1, 11).Style
	keys(t, ed, "C-w", "l")
	draw(s, ed, plainLook)
	if s.Cell(1, 11).Style == lit {
		t.Error("the keys look the same while they are for another view")
	}
}
