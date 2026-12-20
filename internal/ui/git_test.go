package ui

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

func TestDrawGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("there is no git")
	}
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "a", "GIT_AUTHOR_EMAIL": "a", "GIT_COMMITTER_NAME": "a", "GIT_COMMITTER_EMAIL": "a"} {
		t.Setenv(k, v)
	}
	t.Chdir(t.TempDir())
	write := func(s string) {
		if err := os.WriteFile("a", []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %s", args, out)
		}
	}
	run("init", "-q", "-b", "main")
	write("1\n2\n3\n{{{\n4\n}}}\n5\n6\n")
	run("add", ".")
	run("commit", "-qm", "x")
	write("1\nx\n3\n{{{\n4\n}}}\n5\n6\n")
	run("add", ".")
	write("1\nx\n{{{\nnew\n4\n}}}\n5\n6\nnew\n")

	ed := editor.New(noClipboard{}, nil, editor.Options{Git: true, Folding: editor.FoldingOptions{Markers: true, Marker: [2]string{"{{{", "}}}"}, StartClosed: editor.CloseMarkers}})
	ed.Resize(40, 10)
	if err := ed.Open("a"); err != nil {
		t.Fatal(err)
	}
	ed.Focus()
	for limit := time.After(20 * time.Second); ; {
		if _, ok := ed.Docs()[0].GitChange(0, 8); ok {
			break
		}
		select {
		case m := <-ed.Messages():
			ed.Handle(m)
		case <-limit:
			t.Fatal("git says nothing")
		}
	}
	s := term.NewScreen(40, 10)
	draw(s, ed, plainLook)
	check(t, s, `
   1 1
   1▁x
   2▎{{{ ⋯ 4 lines
   3 5
   4 6
   5▎new


 NORMAL  main  a               1:1  10%
`)
	cfg := config.Default().Editor
	cfg.Git.BranchSymbol = "#"
	theme, err := config.LoadTheme("", "catppuccin_mocha")
	if err != nil {
		t.Fatal(err)
	}
	draw(s, ed, newLook(theme, cfg))
	if !strings.Contains(s.String(), "# main") {
		t.Errorf("there is no symbol in\n%s", s)
	}
	cfg.Git.Gutter = false
	draw(s, ed, newLook(theme, cfg))
	if strings.Contains(s.String(), "▎") {
		t.Errorf("there are bars in\n%s", s)
	}
	for w := range 30 {
		for h := range 8 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
}

func TestWrapped(t *testing.T) {
	for _, c := range []struct {
		in    string
		width int
		want  string
	}{
		{"", 5, ""}, {"one two three", 7, "one two|three"}, {"one two", 5, "one|two"}, {"onetwo", 4, "onet|wo"},
		{"  ab cd", 4, "  ab|cd"}, {"   abcd", 4, "   a|bcd"}, {"ab   ", 3, "ab |"}, {"日本", 1, "日|本"}, {"ab", -2, "a|b"},
	} {
		if got := strings.Join(wrapped(c.in, c.width), "|"); got != c.want {
			t.Errorf("%q in %d is %q, want %q", c.in, c.width, got, c.want)
		}
	}
}
