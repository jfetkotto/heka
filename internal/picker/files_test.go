package picker

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, dir string, files ...string) {
	t.Helper()
	for _, f := range files {
		name, data, _ := strings.Cut(f, "=")
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("there is no git")
	}
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func files(t *testing.T, dir string, want ...string) {
	t.Helper()
	var got []string
	if err := Files(t.Context(), dir, Exclude{}, "", false, func(f []string) { got = append(got, f...) }); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("in %s there are %q, want %q", dir, got, want)
	}
}

func TestFilesOutsideGit(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "b", "a/c", ".hidden", ".dir/x", ".gitignore=b")
	if err := os.Symlink("b", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	files(t, dir, "a/c", "b", "link")
	if got := Root(filepath.Join(dir, "a"), []string{".git"}); got != filepath.Join(dir, "a") {
		t.Errorf("the root is %s", got)
	}
	if err := Files(t.Context(), filepath.Join(dir, "none"), Exclude{}, "", false, func([]string) {}); err == nil {
		t.Error("no error for a directory that is not there")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Files(ctx, dir, Exclude{}, "", false, func([]string) { t.Error("files after it was cancelled") }); err == nil {
		t.Error("no error when cancelled")
	}
}

func TestFilesInGit(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	write(t, dir, ".gitignore=*.o\nout/\n", "src/a.go", "src/a.o", "out/x", "new ü\n.txt", "gone", "inner/y", "inner/z.o")
	runGit(t, dir, "add", ".gitignore", "src", "gone")
	if err := os.Remove(filepath.Join(dir, "gone")); err != nil {
		t.Fatal(err)
	}
	runGit(t, filepath.Join(dir, "inner"), "init", "-q")
	files(t, dir, ".gitignore", "inner/y", "inner/z.o", "new ü\n.txt", "src/a.go")
	files(t, filepath.Join(dir, "src"), "a.go")
	files(t, filepath.Join(dir, "out"), "x")
	if got := Root(filepath.Join(dir, "src"), []string{".git"}); got != dir {
		t.Errorf("the root is %s, not %s", got, dir)
	}
	t.Setenv("PATH", "")
	files(t, filepath.Join(dir, "src"), "a.go", "a.o")
}

// A project of several repositories, which is in none itself.
func TestProjectOfRepositories(t *testing.T) {
	top := t.TempDir()
	write(t, top, ".top", "readme", "one/.gitignore=*.o\n", "one/a.go=find me\n", "one/a.o=find me\n", "deep/two/.gitignore=out/\n", "deep/two/b=find me\n", "deep/two/out/x=find me\n", "deep/plain=find me\n")
	for _, r := range []string{"one", "deep/two"} {
		runGit(t, filepath.Join(top, r), "init", "-q")
	}
	in := filepath.Join(top, "deep", "two")
	for _, c := range []struct {
		markers []string
		want    string
	}{
		{[]string{".git"}, in},
		{[]string{".top", ".git"}, top}, // though .git is nearer
		{[]string{".git", ".top"}, in},
		{[]string{".none", ".git"}, in},
		{nil, in},
	} {
		if got := Root(in, c.markers); got != c.want {
			t.Errorf("with %q the root is %s, want %s", c.markers, got, c.want)
		}
	}
	if got := Root(filepath.Join(top, "deep"), []string{".git"}); got != filepath.Join(top, "deep") {
		t.Errorf("outside of the repositories the root is %s", got)
	}

	var got []string
	if err := Files(t.Context(), top, Exclude{}, "", false, func(f []string) { got = append(got, f...) }); err != nil {
		t.Fatal(err)
	}
	if want := []string{"deep/plain", "deep/two/.gitignore", "deep/two/b", "one/.gitignore", "one/a.go", "readme"}; !slices.Equal(got, want) {
		t.Errorf("there are %q, want %q", got, want)
	}

	search := func() {
		t.Helper()
		var hits []string
		if err := (Search{Dir: top, Pattern: "find me"}).Run(t.Context(), func(h []Hit) {
			for _, h := range h {
				hits = append(hits, h.Path)
			}
		}); err != nil {
			t.Fatal(err)
		}
		slices.Sort(hits)
		if want := []string{"deep/plain", "deep/two/b", "one/a.go"}; !slices.Equal(hits, want) {
			t.Errorf("it finds %q, want %q", hits, want)
		}
	}
	search() // with rg, if there is one
	dir, path := t.TempDir(), ""
	if path, _ = exec.LookPath("git"); path != "" {
		if err := os.Symlink(path, filepath.Join(dir, "git")); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	search()
}

func TestFilesDoNotRunMonitor(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, args := range [][]string{{"init", "-q"}, {"config", "core.fsmonitor", "touch ran; false"}} {
		if err := exec.Command("git", args...).Run(); err != nil {
			t.Skip("there is no git")
		}
	}
	write(t, dir, "a=x")
	if err := Files(t.Context(), dir, Exclude{}, "", false, func([]string) {}); err != nil {
		t.Fatal(err)
	}
	if _, err := List(t.Context(), dir, Exclude{}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("ran"); err == nil {
		t.Error("it was run")
	}
}
