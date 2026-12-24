package picker

import (
	"errors"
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
// A name can have a line end in it, and the end of one can be that of another file. rg says something
// about binary files between the lines that it found.
func TestSearchNames(t *testing.T) {
	both(t, func(t *testing.T) {
		dir := t.TempDir()
		runGit(t, dir, "init", "-q")
		write(t, dir, "Makefile=all:\n", "x=x\n", ".gitignore=*.b\n")
		var want []string
		for _, name := range []string{"a\nMakefile", "b:1", "c\r", " d ", "e\n\nf/x"} {
			path := filepath.Join(dir, name)
			if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte("one\nfoo\n"), 0o644)); err != nil {
				t.Fatal(err)
			}
			want = append(want, name+":1:[foo]")
		}
		// What is ignored and tracked all the same is searched by name, and to its end.
		for i := range 5 {
			name := fmt.Sprintf("tracked%d.b", i)
			if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.Repeat("foo\n", 30)+"x\x00y\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write(t, dir, "z.b=foo\n")
		runGit(t, dir, "add", "-f", ".")
		want = append(want, "z.b:0:[foo]")
		slices.Sort(want)
		got, err := run(t, Search{Dir: dir, Pattern: "foo"})
		got = slices.DeleteFunc(got, func(s string) bool { return strings.HasPrefix(s, "tracked") }) // found or not, but nothing else
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("it finds %q, %v\nwant     %q", got, err, want)
		}
	})
}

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
// A line is found as it is in the text that heka has for the file, for a place in it to be one there.
func TestSearchBytes(t *testing.T) {
	long := strings.Repeat("x", MaxText-1) + "é foo"
	for _, c := range []struct {
		name, file string
		want       Hit
	}{
		{"UTF-8", "a\n\té\tfoo\n", Hit{Line: 1, Raw: "\té\tfoo", Col: 4, Size: 3, Text: "é foo", From: 3, To: 6}},
		{"one byte for each character", "a\n\xe9 foo\n", Hit{Line: 1, Raw: "é foo", Col: 3, Size: 3, Text: "é foo", From: 3, To: 6}},
		{"a broken line", "é\n\xb5 foo\n", Hit{Line: 1, Raw: "\xb5 foo", Col: 2, Size: 3, Text: "\ufffd foo", From: 4, To: 7}},
		{"a broken character", "é \xe2\x82 foo\n", Hit{Raw: "é \xe2\x82 foo", Col: 6, Size: 3, Text: "é \ufffd\ufffd foo", From: 10, To: 13}},
		{"a byte order mark", "\ufefffoo\n", Hit{Raw: "foo", Size: 3, Text: "foo", To: 3}},
		{"one that is none", "a\n\ufefffoo\n", Hit{Line: 1, Raw: "\ufefffoo", Col: 3, Size: 3, Text: "\ufefffoo", From: 3, To: 6}},
		{"a long line", long, Hit{Raw: long[:MaxText-1], Col: MaxText + 2, Size: 3, Text: long[:MaxText-1], From: MaxText - 1, To: MaxText - 1}},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "f"), []byte(c.file), 0o644); err != nil {
			t.Fatal(err)
		}
		c.want.Path = "f"
		both(t, func(t *testing.T) {
			var got []Hit
			if err := (Search{Dir: dir, Pattern: "foo"}).Run(t.Context(), func(h []Hit) { got = append(got, h...) }); err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0] != c.want {
				t.Errorf("with %s there is %#v, want %#v", c.name, got, c.want)
			}
		})
	}
	for line, want := range map[string]string{
		"é\r\r":                           "é",
		"\xb5\xb5é":                       "\ufffd\ufffdé",
		long:                              long[:MaxText-1],
		long[:MaxText-1] + "\r\r":         long[:MaxText-1],
		long[:MaxText-1] + "\xb5\xb5":     long[:MaxText-2], // as if they were a part of the last x
		strings.Repeat("\xb5", 2*MaxText): strings.Repeat("\ufffd", MaxText-4),
	} {
		if got := Start(line); got != want {
			t.Errorf("the start of %q is %q, want %q", line, got, want)
		}
	}
}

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

// The search looks at what is listed, whatever rules rg has of its own.
func TestSearchWhatIsListed(t *testing.T) {
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_AUTHOR_NAME": "Ann", "GIT_AUTHOR_EMAIL": "a@example.com", "GIT_COMMITTER_NAME": "Ann", "GIT_COMMITTER_EMAIL": "a@example.com"} {
		t.Setenv(k, v)
	}
	repository := func(t *testing.T, dir string, add ...string) {
		runGit(t, dir, "init", "-q")
		runGit(t, dir, append([]string{"add", "-f"}, add...)...)
		runGit(t, dir, "commit", "-qm", "x")
	}
	// many has more names than one rg can get.
	var many []string
	for i := range 1000 {
		many = append(many, fmt.Sprintf("out/%s/%03d", strings.Repeat("d", 200), i))
	}
	for name, c := range map[string]struct {
		setup func(t *testing.T, dir string)
		want  []string
	}{
		"tracked though ignored": {func(t *testing.T, dir string) {
			write(t, dir, ".gitignore=out/\n*.log\n", "a=it", "out/run=it", "x.log=it", "y.log=it", "bin.log=it\x00")
			repository(t, dir, "a", "out/run", "x.log", "bin.log")
		}, []string{"a", "bin.log", "out/run", "x.log"}},
		"many of them": {func(t *testing.T, dir string) {
			write(t, dir, ".gitignore=out/\n")
			for _, f := range many {
				write(t, dir, f+"=it")
			}
			repository(t, dir, "out")
		}, many},
		"in .ignore": {func(t *testing.T, dir string) {
			write(t, dir, ".ignore=lib/\n", ".rgignore=b\n", "a=it", "b=it", "lib/c=it")
			repository(t, dir, ".")
		}, []string{"a", "b", "lib/c"}},
		"hidden in a repository": {func(t *testing.T, dir string) {
			write(t, dir, "one/.github/ci=it", "one/a=it", ".hidden=it", "b=it")
			repository(t, filepath.Join(dir, "one"), "a")
		}, []string{"b", "one/.github/ci", "one/a"}},
		"in a submodule": {func(t *testing.T, dir string) {
			write(t, dir, "sub/.gitignore=*.o\n", "sub/a=it", "sub/gone=it", "sub/x.o=it", "sub/y.o=it", "b=it", "none/c=it")
			for _, sub := range []string{"sub", "none"} {
				repository(t, filepath.Join(dir, sub), ".")
			}
			runGit(t, filepath.Join(dir, "sub"), "rm", "-q", "--cached", "y.o")
			repository(t, dir, ".")
			write(t, dir, "sub/new=it")
			if err := errors.Join(os.Remove(filepath.Join(dir, "sub/gone")), os.RemoveAll(filepath.Join(dir, "none"))); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(dir, "none"), 0o755); err != nil { // as one that was not fetched
				t.Fatal(err)
			}
		}, []string{"b", "sub/a", "sub/new", "sub/x.o"}},
		"not on the disk": {func(t *testing.T, dir string) {
			write(t, dir, "a/x=it", "b/y=it", "c/z=it", "d/w=it")
			repository(t, dir, ".")
			runGit(t, dir, "sparse-checkout", "set", "a", "c", "d")
			if err := os.Remove(filepath.Join(dir, "c/z")); err != nil {
				t.Fatal(err)
			}
			// What a link has in the place of a directory is there only for those that follow it.
			if err := os.Rename(filepath.Join(dir, "d"), filepath.Join(t.TempDir(), "d")); err != nil {
				t.Fatal(err)
			}
			link(t, "a", filepath.Join(dir, "d"))
		}, []string{"a/x"}},
		"in another case": {func(t *testing.T, dir string) {
			write(t, dir, "readme=it", "a=it")
			repository(t, dir, ".")
			if err := os.Rename(filepath.Join(dir, "readme"), filepath.Join(dir, "README")); err != nil {
				t.Fatal(err)
			}
		}, nil}, // which goes by the disk
	} {
		t.Run(name, func(t *testing.T) {
			both(t, func(t *testing.T) {
				dir := t.TempDir()
				c.setup(t, dir)
				var got, listed []string
				if err := Files(t.Context(), dir, Exclude{}, "", false, func(f []string) { listed = append(listed, f...) }); err != nil {
					t.Fatal(err)
				}
				hits, err := run(t, Search{Dir: dir, Pattern: "it"})
				if err != nil {
					t.Fatal(err)
				}
				for _, h := range hits {
					got = append(got, strings.TrimSuffix(h, ":0:[it]"))
				}
				if c.want == nil {
					if len(got) != 2 || len(listed) != 2 {
						t.Errorf("it finds %q, and lists %q", got, listed)
					}
					return
				}
				listed = slices.DeleteFunc(listed, func(f string) bool {
					info, err := os.Lstat(filepath.Join(dir, f))
					return strings.HasSuffix(f, "ignore") || err == nil && !info.Mode().IsRegular()
				})
				if !slices.Equal(listed, c.want) {
					t.Errorf("it lists %.300q, want %.300q", listed, c.want)
				}
				if want := slices.DeleteFunc(slices.Clone(c.want), func(f string) bool { return f == "bin.log" }); !slices.Equal(got, want) {
					t.Errorf("it finds %d: %.300q, want %.300q", len(got), got, want)
				}
			})
		})
	}
}

// What git ignores is not searched for being open with changes, but what is not written yet is.
func TestSearchOpen(t *testing.T) {
	both(t, func(t *testing.T) {
		dir := t.TempDir()
		runGit(t, dir, "init", "-q")
		write(t, dir, ".gitignore=*.log\n", "a=it", "x.log=it", "y.log=it")
		runGit(t, dir, "add", "-f", "a", "y.log")
		open := map[string]text.Rope{}
		for _, f := range []string{"a", "x.log", "y.log", "new"} {
			open[f] = text.New("now it")
		}
		for _, links := range []bool{false, true} {
			got, err := run(t, Search{Dir: dir, Pattern: "it", Instead: open, Links: links})
			if want := []string{"a:0:now [it]", "new:0:now [it]", "y.log:0:now [it]"}; err != nil || !slices.Equal(got, want) {
				t.Errorf("it finds %q, %v, want %q", got, err, want)
			}
		}
	})
}
