package picker

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// listed returns what List has, with a mark for each thing that it says.
func listed(t *testing.T, dir, base string, x Exclude) string {
	t.Helper()
	l, err := List(t.Context(), dir, x, base)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range l.Entries {
		s := f.Name
		for _, m := range []struct {
			is   bool
			mark string
		}{{f.Dir, "/"}, {f.Link, "@"}, {f.Repo, "+"}, {f.Out, "-"}} {
			if m.is {
				s += m.mark
			}
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func TestList(t *testing.T) {
	top := t.TempDir()
	x, err := NewExclude([]string{"*.log", "one/gen"})
	if err != nil {
		t.Fatal(err)
	}
	write(t, top, ".dot", "a", "b.log", "one/.gitignore=*.o\nout/\n:x\n", "one/.dot", "one/a.o", "one/kept.o", "one/new ü\n.txt",
		"one/out/x", "one/gen/y", "one/:x", "one/-z", "one/two/deep")
	runGit(t, filepath.Join(top, "one"), "init", "-q")
	runGit(t, filepath.Join(top, "one"), "add", "-f", "kept.o")
	for link, to := range map[string]string{"up": "..", "one/to": "two", "one/none": "nowhere"} {
		if err := os.Symlink(to, filepath.Join(top, link)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(top, "one", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ dir, want string }{
		{"", ".dot- a b.log- one/+ up/@"},
		{"one", "-z .dot .gitignore :x- a.o- empty/ gen/- kept.o new ü\n.txt none@ out/- to/@ two/"},
		{"one/out", "x-"}, // all that is in it is ignored too
		{"one/empty", ""},
	} {
		if got := listed(t, filepath.Join(top, c.dir), c.dir, x); got != c.want {
			t.Errorf("%q has\n%s\nwant\n%s", c.dir, got, c.want)
		}
	}
	l, err := List(t.Context(), filepath.Join(top, "one", "to"), x, "one/to")
	real, _ := filepath.EvalSymlinks(top)
	if err != nil || l.Real != filepath.Join(real, "one", "two") || l.Repo != filepath.Join(real, "one") {
		t.Errorf("a link leads to %+v (%v)", l, err)
	}
	if _, err := List(t.Context(), filepath.Join(top, "none"), x, "none"); !os.IsNotExist(err) {
		t.Errorf("one that is not there gives %v", err)
	}
}
