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
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "maintenance.auto", "GIT_CONFIG_VALUE_0": "false", "GIT_AUTHOR_NAME": "a", "GIT_AUTHOR_EMAIL": "a", "GIT_COMMITTER_NAME": "a", "GIT_COMMITTER_EMAIL": "a"} {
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

func TestDrawCompared(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("there is no git")
	}
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "maintenance.auto", "GIT_CONFIG_VALUE_0": "false", "GIT_AUTHOR_NAME": "a", "GIT_AUTHOR_EMAIL": "a", "GIT_COMMITTER_NAME": "a", "GIT_COMMITTER_EMAIL": "a"} {
		t.Setenv(k, v)
	}
	t.Chdir(t.TempDir())
	for i, s := range []string{"one\nsay two\nthree\n", "zero\none\nsay 2\n"} {
		if i == 1 {
			for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-qm", "x"}} {
				if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
					t.Fatalf("%s: %s", args, out)
				}
			}
		}
		if err := os.WriteFile("a", []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ed := editor.New(noClipboard{}, nil, editor.Options{Git: true})
	ed.Resize(60, 8)
	if err := ed.Open("a"); err != nil {
		t.Fatal(err)
	}
	keys(t, ed, "space", "g", "d")
	for limit := time.After(20 * time.Second); len(ed.Views()) < 2; {
		select {
		case m := <-ed.Messages():
			ed.Handle(m)
		case <-limit:
			t.Fatal("nothing is compared")
		}
	}
	theme, err := config.LoadTheme("", "catppuccin_mocha")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []*look{plainLook, newLook(theme, config.Default().Editor)} {
		s := term.NewScreen(60, 8)
		draw(s, ed, l)
		got := strings.Split(s.String(), "\n")
		for i, want := range []string{"╱╱╱", "one", "-say two", "-three"} {
			if left, _, _ := strings.Cut(got[i], "│"); !strings.Contains(left, want) {
				t.Errorf("row %d on the left is %q, want %q", i, left, want)
			}
		}
		for i, want := range []string{"+zero", "one", "+say 2", "╱╱╱"} {
			if _, right, _ := strings.Cut(got[i], "│"); !strings.Contains(right, want) {
				t.Errorf("row %d on the right is %q, want %q", i, right, want)
			}
		}
		if l == plainLook {
			continue
		}
		// All of a line that differs has a colour behind it, and what is another in it a
		// stronger one.
		row := func(y int, find string) term.Color {
			x := strings.Index(got[y], find)
			return s.Cell(len([]rune(got[y][:x])), y).Style.Bg
		}
		plain, line, part := row(1, "one"), row(2, "say two"), row(2, "two")
		if line == plain || part == plain || line == part || row(3, "three") != line || row(2, "say 2") == line {
			t.Errorf("behind the text there are %v, %v and %v", plain, line, part)
		}
	}
	for w := range 50 {
		for h := range 8 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
}

func TestDrawBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("there is no git")
	}
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "maintenance.auto", "GIT_CONFIG_VALUE_0": "false", "GIT_AUTHOR_NAME": "a", "GIT_AUTHOR_EMAIL": "a", "GIT_COMMITTER_NAME": "a", "GIT_COMMITTER_EMAIL": "a"} {
		t.Setenv(k, v)
	}
	t.Chdir(t.TempDir())
	write := func(name, s string) {
		if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a", "1\n2\n")
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"commit", "-qm", "x"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %s", args, out)
		}
	}
	theme, err := config.LoadTheme("", "catppuccin_mocha")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default().Editor
	ed := editor.New(noClipboard{}, nil, editor.Options{Git: true})
	ed.Resize(80, 6)
	if err := ed.Open("a"); err != nil {
		t.Fatal(err)
	}
	ed.Resize(80, 6) // as each frame does
	// want has the last row say that, once git has answered, and returns the colour of it.
	want := func(what, shown string, dirty bool) (l *look, colour func(string) term.Style) {
		t.Helper()
		for limit := time.After(20 * time.Second); ; {
			if s, ok := ed.BranchState(ed.Docs()[0]); ok && s.Dirty == dirty {
				break
			}
			select {
			case m := <-ed.Messages():
				ed.Handle(m)
			case <-limit:
				t.Fatalf("%s: git says nothing", what)
			}
		}
		l = newLook(theme, cfg)
		s := term.NewScreen(80, 6)
		draw(s, ed, l)
		row := strings.Split(s.String(), "\n")[4]
		if !strings.Contains(row, shown) {
			t.Errorf("%s: there is %q, want %q", what, row, shown)
		}
		return l, func(of string) term.Style {
			x := strings.Index(row, of)
			return s.Cell(max(len([]rune(row[:max(x, 0)])), 0), 4).Style
		}
	}
	l, colour := want("clean", " main  ", false)
	clean := colour("main")
	if clean.Fg != l.changes[editor.GitAdded][0].Fg {
		t.Errorf("a clean branch is %v", clean)
	}
	write("new", "")
	ed.Focus()
	l, colour = want("untracked", " main  ", true)
	if st := colour("main"); st.Fg != l.changes[editor.GitDeleted][0].Fg || st.Bg != clean.Bg {
		t.Errorf("a dirty branch is %v, and a clean one %v", st, clean)
	}
	// Saving asks by itself.
	keys(t, ed, "r", "x", "y", "p", ":", "w", "ret")
	for limit := time.After(20 * time.Second); ; {
		if s, _ := ed.BranchState(ed.Docs()[0]); s.Added > 0 {
			break
		}
		select {
		case m := <-ed.Messages():
			ed.Handle(m)
		case <-limit:
			t.Fatal("it does not see what was saved")
		}
	}
	l, colour = want("changed", " main +1 -1 ", true)
	if colour("+1").Fg != l.changes[editor.GitAdded][0].Fg || colour("-1").Fg != l.changes[editor.GitDeleted][0].Fg {
		t.Error("the counts have other colours")
	}
	cfg.Git.BranchChanges, cfg.Git.BranchColours = false, false
	l, colour = want("plain", " main  ", true)
	if st := colour("main"); st.Fg != l.modes[editor.Normal].middle.Fg {
		t.Errorf("without colours it is %v", st)
	}
}

func TestDefaultAliases(t *testing.T) {
	if err := editor.CheckAliases(config.Default().Editor.Git.Aliases); err != nil {
		t.Error(err)
	}
}
