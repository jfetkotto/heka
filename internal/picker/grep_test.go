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

// A pattern means the same to rg, which has another dialect than Go.
func TestSearchDialect(t *testing.T) {
	both(t, func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "a=func f() {\nvar x interface{}\r\nif x {\n", "b=y = {a, b};\nx{0} a{,2}\na\\b\n[1]\nx&&y\n", "c=éfoo\nfoo\r\nfooé\nFOO bar\n٣ foo_\n")
		for pattern, want := range map[string][]string{
			// A brace that counts nothing is one.
			`interface{}`:    {"a:1:var x [interface{}]"},
			`func f\(\) {`:   {"a:0:[func f() {]"},
			`{`:              {"a:0:func f() [{]", "a:1:var x interface[{]}", "a:2:if x [{]", "b:0:y = [{]a, b};", "b:1:x[{]0} a{,2}"},
			`a{,2}`:          {"b:1:x{0} [a{,2}]"},
			`x\x{7b}0`:       {"b:1:[x{0]} a{,2}"},
			`\Qf() {\E$`:     {"a:0:func [f() {]"},
			`a\\b`:           {"b:2:[a\\b]"},
			`[[]1`:           {"b:3:[[1]]"},
			`[^[]1`:          nil,
			`x[&&]`:          {"b:4:[x&]&y"},
			`[a&&b]foo|[&]y`: {"b:4:x&[&y]"},
			// A letter and a digit are those of ASCII.
			`\bfoo\b`: {"c:0:é[foo]", "c:1:[foo]", "c:2:[foo]é"},
			`\Bfoo`:   nil,
			`foo\w`:   {"c:4:٣ [foo_]"},
			`foo\W`:   {"c:2:[fooé]"},
			`^\d`:     nil,
			`^\D+$`:   {"a:0:[func f() {]", "a:1:[var x interface{}]", "a:2:[if x {]", "b:0:[y = {a, b};]", "b:2:[a\\b]", "b:4:[x&&y]", "c:0:[éfoo]", "c:1:[foo]", "c:2:[fooé]", "c:3:[FOO bar]", "c:4:[٣ foo_]"},
			// Each line is a text of its own.
			`^foo$`:             {"c:1:[foo]"},
			`\Afoo\z`:           {"c:1:[foo]"},
			`(?m)^foo$`:         {"c:1:[foo]"},
			`(?i:^FOO)\b`:       {"c:1:[foo]", "c:2:[foo]é", "c:3:[FOO] bar"},
			`(?s)O.b`:           {"c:3:FO[O b]ar"},
			`(?U)^fo+`:          {"c:1:[fo]o", "c:2:[fo]oé"},
			`(?P<x>é)foo|\351$`: {"c:0:[éfoo]", "c:2:foo[é]"},
			// What rg takes in no way.
			`\p{Cs}|if x`: {"a:2:[if x] {"},
			`\x00|^FOO`:   {"c:3:[FOO] bar"},
		} {
			for _, links := range []bool{false, true} {
				if got, err := run(t, Search{Dir: dir, Pattern: pattern, Links: links}); err != nil || !slices.Equal(got, want) {
					t.Errorf("%s finds\n%q, %v, want\n%q", pattern, got, err, want)
				}
			}
		}
		for _, pattern := range []string{`a\nb`, "x\n", `[\n]|foo`} {
			if got, err := run(t, Search{Dir: dir, Pattern: pattern}); len(got) > 0 || err != errLineEnd {
				t.Errorf("%q finds %q, %v", pattern, got, err)
			}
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
