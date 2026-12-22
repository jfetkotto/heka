package editor

import (
	"os"
	"path/filepath"
	"testing"
)

func abs(t *testing.T, path string) string {
	t.Helper()
	path, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMovePath(t *testing.T) {
	project(t, "dir/a=a\n", "dir/sub/b=b\n", "c=c\n", "dirt/x=x\n")
	e := openTest(t, "dir/a", "dir/sub/b", "dirt/x", "c")
	bad := func(from, to string) {
		t.Helper()
		if err := e.movePath(abs(t, from), abs(t, to), false); err == nil {
			t.Errorf("%s can be moved to %s", from, to)
		}
	}
	bad("dir", "dir")
	bad("dir", "dir/sub/new")
	bad("dir", "dirt")
	bad("c", "dir/a")
	os.Link("c", "hard")
	bad("c", "hard") // to the same file, but not the same name
	if err := e.movePath(abs(t, "dir"), abs(t, "new"), false); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range e.docs {
		names = append(names, d.Name())
	}
	if got := filepath.Join(names...); got != "new/a/new/sub/b/dirt/x/c" {
		t.Errorf("open are %v", names)
	}
	wantFile(t, "new/sub/b", "b\n")
	feed(t, e, ":open new/a<ret>ix<esc>:w<ret>")
	wantFile(t, "new/a", "xa\n")

	// A link goes by itself, and may lead to what it is moved beside.
	os.Symlink("c", "link")
	bad("link", "c")
	if err := e.movePath(abs(t, "link"), abs(t, "other"), false); err != nil {
		t.Error(err)
	}
	if to, _ := os.Readlink("other"); to != "c" {
		t.Errorf("the link leads to %q", to)
	}
	wantFile(t, "c", "c\n")
}

func TestCreateAndDeletePath(t *testing.T) {
	project(t, "dir/a=a\n", "dir/b=b\n", "out/keep=1\n")
	e := openTest(t, "dir/a", "dir/b")
	if err := e.createPath(abs(t, "one/two/f"), false); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "one/two/f", "")
	if err := e.createPath(abs(t, "one/d"), true); err != nil || !isDir("one/d") {
		t.Errorf("no directory is made: %v", err)
	}
	if err := e.createPath(abs(t, "dir/a"), false); err != errExists {
		t.Errorf("one that exists gives %v", err)
	}
	wantFile(t, "dir/a", "a\n")

	os.Symlink("../out", "dir/link")
	if err := e.deletePath(abs(t, "dir/link")); err != nil {
		t.Error(err)
	}
	os.Symlink("../out", "dir/link")
	if err := e.deletePath(abs(t, "dir")); err != nil || isDir("dir") {
		t.Errorf("the directory stays: %v", err)
	}
	wantFile(t, "out/keep", "1\n")
	if len(e.docs) != 1 || e.docs[0].path != "" {
		t.Errorf("%d documents are left open", len(e.docs))
	}
}
