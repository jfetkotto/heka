package picker

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jfetkotto/heka/internal/text"
)

func TestExclude(t *testing.T) {
	for _, c := range []struct {
		pattern, base, path string
		want                bool
	}{
		{"build", "", "build", true},
		{"build", "", "a/build/b/c", true},
		{"build", "", "a/rebuild/c", false},
		{"build", "", "a/build.go", false},
		{"build/", "", "a/build/c", true},
		{"build/", "", "a/build", false}, // a file
		{"*.runs", "", "x/synth_1.runs/log", true},
		{"/out", "", "out/x", true},
		{"/out", "", "a/out/x", false},
		{"ip/*/docs", "", "ip/uart/docs/x", true},
		{"ip/*/docs", "", "ip/a/b/docs/x", false},
		{"ip/**/docs", "", "ip/a/b/docs/x", true},
		{"ip/**/docs", "", "ip/docs/x", true},
		{"*.{o,a}", "", "x/y.a", true},
		// From a directory of the project.
		{"ip/*/docs", "ip/uart", "docs/x", true},
		{"/out", "ip", "out/x", false},
		{"build", "build/a", "x", false}, // one looks in there on purpose
		{"build", "build/a", "build/x", true},
	} {
		x, err := NewExclude([]string{"none", c.pattern})
		if err != nil {
			t.Fatal(err)
		}
		if got := x.matcher(c.base)(c.path, false); got != c.want {
			t.Errorf("%s leaves out %s in %q: %v", c.pattern, c.path, c.base, got)
		}
	}
	for _, p := range []string{"", "/", ".", "..", "../x", "a//b", "!a", "{a"} {
		if _, err := NewExclude([]string{p}); err == nil {
			t.Errorf("%q is taken", p)
		}
	}
}

// The same files are left out in and out of repositories, with rg and without.
func TestExcludeInProject(t *testing.T) {
	x, err := NewExclude([]string{"gen/", "*.log", "one/docs", "[x]y"})
	if err != nil {
		t.Fatal(err)
	}
	for _, repositories := range [][]string{nil, {"."}, {"one", "two"}, {".", "one"}} {
		top := t.TempDir()
		write(t, top, "gen/a=it", "gen.go=it", "b.log=it", "one/docs/c=it", "one/d=it", "one/gen/e=it", "two/docs/f=it", "two/g.log=it", "two/gen/h=it", "xy/i=it")
		for _, r := range repositories {
			runGit(t, filepath.Join(top, r), "init", "-q")
		}
		want := []string{"gen.go", "one/d", "two/docs/f"}
		check := func(how string, got []string) {
			t.Helper()
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("%s with repositories %q there are %q, want %q", how, repositories, got, want)
			}
		}
		list := func() (got []string) {
			if err := Files(t.Context(), top, x, "", false, func(f []string) { got = append(got, f...) }); err != nil {
				t.Fatal(err)
			}
			return got
		}
		search := func() (got []string) {
			s := Search{Dir: top, Pattern: "it", Exclude: x, Instead: map[string]text.Rope{"gen/a": text.New("it")}}
			if err := s.Run(t.Context(), func(h []Hit) {
				for _, h := range h {
					got = append(got, h.Path)
				}
			}); err != nil {
				t.Fatal(err)
			}
			return got
		}
		check("listed", list())
		check("searched", search()) // with rg, if there is one
		t.Run("without rg", func(t *testing.T) {
			dir := t.TempDir()
			if path, err := exec.LookPath("git"); err == nil {
				if err := os.Symlink(path, filepath.Join(dir, "git")); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", dir)
			check("searched", search())
		})
	}
}
