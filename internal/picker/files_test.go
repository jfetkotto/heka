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

func git(t *testing.T, dir string, args ...string) {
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
	if err := Files(t.Context(), dir, func(f []string) { got = append(got, f...) }); err != nil {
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
	if got := Root(filepath.Join(dir, "a")); got != filepath.Join(dir, "a") {
		t.Errorf("the root is %s", got)
	}
	if err := Files(t.Context(), filepath.Join(dir, "none"), func([]string) {}); err == nil {
		t.Error("no error for a directory that is not there")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Files(ctx, dir, func([]string) { t.Error("files after it was cancelled") }); err == nil {
		t.Error("no error when cancelled")
	}
}

func TestFilesInGit(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	write(t, dir, ".gitignore=*.o\nout/\n", "src/a.go", "src/a.o", "out/x", "new ü\n.txt", "gone", "inner/y", "inner/z.o")
	git(t, dir, "add", ".gitignore", "src", "gone")
	if err := os.Remove(filepath.Join(dir, "gone")); err != nil {
		t.Fatal(err)
	}
	git(t, filepath.Join(dir, "inner"), "init", "-q")
	files(t, dir, ".gitignore", "inner/y", "inner/z.o", "new ü\n.txt", "src/a.go")
	files(t, filepath.Join(dir, "src"), "a.go")
	files(t, filepath.Join(dir, "out"), "x")
	if got := Root(filepath.Join(dir, "src")); got != dir {
		t.Errorf("the root is %s, not %s", got, dir)
	}
	t.Setenv("PATH", "")
	files(t, filepath.Join(dir, "src"), "a.go", "a.o")
}
