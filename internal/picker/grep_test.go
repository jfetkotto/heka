package picker

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/text"
)

// both runs a test with rg, and without any.
func both(t *testing.T, f func(t *testing.T)) {
	t.Run("rg", func(t *testing.T) {
		if _, err := exec.LookPath("rg"); err != nil {
			t.Skip("there is no rg")
		}
		f(t)
	})
	t.Run("without", func(t *testing.T) {
		git, err := exec.LookPath("git")
		if err != nil {
			t.Skip("there is no git")
		}
		bin := t.TempDir()
		if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		f(t)
	})
}

func run(t *testing.T, s Search) ([]string, error) {
	t.Helper()
	var got []string
	err := s.Run(t.Context(), func(hits []Hit) {
		for _, h := range hits {
			got = append(got, fmt.Sprintf("%s:%d:%s[%s]%s", h.Path, h.Line, h.Text[:h.From], h.Text[h.From:h.To], h.Text[h.To:]))
		}
	})
	slices.Sort(got)
	return got, err
}

func TestSearch(t *testing.T) {
	both(t, func(t *testing.T) {
		dir := t.TempDir()
		runGit(t, dir, "init", "-q")
		write(t, dir, ".gitignore=*.o\n", "a.go=one\n\tTwo one\r\nthree", "sub/b=\xff one", "c.o=one", ".dot=one",
			"bin=one\x00one", "long="+strings.Repeat("x", 1000)+"one"+strings.Repeat("y", 100_000)+"\none", "-e=two", "changed=one")
		for _, c := range []struct {
			s    Search
			want []string
		}{
			{Search{Pattern: "one"}, []string{".dot:0:[one]", "a.go:0:[one]", "a.go:1:Two [one]", "changed:0:[one]", "long:0:" + strings.Repeat("x", 400) + "[]", "long:1:[one]", "sub/b:0:ÿ [one]"}},
			{Search{Pattern: "two", IgnoreCase: true}, []string{"-e:0:[two]", "a.go:1:[Two] one"}},
			{Search{Pattern: "two"}, []string{"-e:0:[two]"}},
			{Search{Pattern: "^th|w[o]$", Instead: map[string]text.Rope{"changed": text.New("a\nnow\r\nthen\n")}}, []string{"-e:0:t[wo]", "a.go:2:[th]ree", "changed:2:[th]en"}},
			{Search{Pattern: "-e none"}, nil},
			{Search{Pattern: "e$"}, []string{".dot:0:on[e]", "a.go:0:on[e]", "a.go:1:Two on[e]", "a.go:2:thre[e]", "changed:0:on[e]", "long:1:on[e]", "sub/b:0:ÿ on[e]"}},
		} {
			c.s.Dir = dir
			got, err := run(t, c.s)
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("%q finds\n%q, %v, want\n%q", c.s.Pattern, got, err, c.want)
			}
		}
		if _, err := run(t, Search{Dir: dir, Pattern: "("}); err == nil {
			t.Error("no error for a bad regex")
		}
		write(t, dir, "many="+strings.Repeat("m\n", maxHits+5))
		if got, err := run(t, Search{Dir: dir, Pattern: "m"}); len(got) != maxHits || err != errEnough {
			t.Errorf("%d hits, %v", len(got), err)
		}
	})
}

// What does not count is no part of the limit either.
func TestSearchKeep(t *testing.T) {
	both(t, func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "many="+strings.Repeat("m\n", maxHits+5)+"m this\n")
		s := Search{Dir: dir, Pattern: "m", Keep: func(h Hit) bool { return strings.Contains(h.Raw, "this") }}
		for _, instead := range []map[string]text.Rope{nil, {"many": text.New(strings.Repeat("m\n", maxHits+5) + "m this\n")}} {
			s.Instead = instead
			if got, err := run(t, s); len(got) != 1 || err != nil {
				t.Errorf("%d hits, %v", len(got), err)
			}
		}
		s.Keep = func(Hit) bool { return true }
		if got, err := run(t, s); len(got) != maxHits || err != errEnough {
			t.Errorf("%d hits, %v", len(got), err)
		}
	})
}
