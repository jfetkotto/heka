package editor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// twoProjects makes the projects one and two, and returns the directory they are in.
func twoProjects(t *testing.T) string {
	t.Helper()
	project(t, "one/.git/x=", "one/a=a\n", "one/sub/deep/s=s\n", "two/.git/x=", "two/b=b\n")
	top, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return top
}

func wantDir(t *testing.T, want string) {
	t.Helper()
	got, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if shown, _ := workDir(); got != want || shown != want || os.Getenv("PWD") != want {
		t.Errorf("it is in %s, shows %s and tells programs %s, want %s", got, shown, os.Getenv("PWD"), want)
	}
}

func TestChangeDirectory(t *testing.T) {
	top := twoProjects(t)
	t.Setenv("HOME", top)
	t.Setenv("WORK", filepath.Join(top, "two"))
	t.Chdir(filepath.Join(top, "one"))
	e := openTest(t, "a")
	e.options.ProjectMarkers = []string{".git"}
	feed(t, e, "ix<esc>") // what is not written is no reason to stay
	for _, c := range []struct{ typed, dir, says string }{
		{":cd sub/deep", "one/sub/deep", "~/one/sub/deep, in the project ~/one"},
		{":cd ..", "one/sub", "~/one/sub, in the project ~/one"},
		{":cd -", "one/sub/deep", "~/one/sub/deep, in the project ~/one"},
		{":cd -", "one/sub", "~/one/sub, in the project ~/one"},
		{":cd ~/two/", "two", "~/two"},
		{":pwd", "two", "~/two"},
		{":cd", "", "~"},
		{":cd $WORK", "two", "~/two"},
		{":change-directory ../one", "one", "~/one"},
	} {
		feed(t, e, c.typed+"<ret>")
		wantStatus(t, e, c.says)
		wantDir(t, filepath.Join(top, c.dir))
	}
	// A mistake leaves all as it was.
	for _, typed := range []string{":cd none", ":cd a", ":cd $NOT_SET_AT_ALL"} {
		feed(t, e, typed+"<ret>")
		wantError(t, e, "")
		wantDir(t, filepath.Join(top, "one"))
	}
	feed(t, e, ":cd -<ret>")
	wantDir(t, filepath.Join(top, "two"))

	// The file is the same one, and is written where it was.
	if got := e.view.doc.Name(); got != filepath.Join(top, "one/a") {
		t.Errorf("the file is shown as %s", got)
	}
	feed(t, e, ":w<ret>")
	wantFile(t, filepath.Join(top, "one/a"), "xa\n")
	feed(t, e, ":open b<ret>")
	if got := e.view.doc.Path(); got != filepath.Join(top, "two/b") {
		t.Errorf("it opened %s", got)
	}

	// Leaving a link goes to where the link is, as in a shell.
	if err := os.Symlink(filepath.Join(top, "one/sub/deep"), filepath.Join(top, "two/link")); err != nil {
		t.Fatal(err)
	}
	feed(t, e, ":cd link<ret>")
	wantDir(t, filepath.Join(top, "two/link"))
	feed(t, e, ":cd ..<ret>")
	wantDir(t, filepath.Join(top, "two"))
}

func TestChangeDirectoryCompletes(t *testing.T) {
	top := twoProjects(t)
	e := openTest(t)
	paths := pathCompleter()
	for line, want := range map[string]string{"cd ": "one/ two/", "cd one/": "sub/", "cd one/s": "sub/", "cd two/": "", "change-directory t": "two/", "cd " + top + "/on": "one/"} {
		from, items := e.completeTyped(line, paths, &gitWords{})
		if got := strings.Join(items, " "); got != want {
			t.Errorf("%q goes on as %q, want %q", line, got, want)
		}
		if len(items) > 0 && from != strings.LastIndexAny(line, " /")+1 {
			t.Errorf("%q goes on from %d", line, from)
		}
	}
}

func TestChangeDirectoryMovesExplorer(t *testing.T) {
	top := twoProjects(t)
	t.Chdir(filepath.Join(top, "one"))
	e := explorerTest(t, "a")
	wantTree(t, e, "top\n▸ sub/\n>  a")
	feed(t, e, ":cd sub<ret>")
	calm(t, e)
	wantTree(t, e, "top\n▸ sub/\n>  a") // it is the same project
	feed(t, e, ":cd "+top+"/two<ret>")
	calm(t, e)
	if !e.view.isExplorer() {
		t.Error("the explorer lost the keys")
	}
	wantTree(t, e, ">top\n  b")
	feed(t, e, "<C-w>l:cd ../one<ret>")
	calm(t, e)
	if e.view.isExplorer() {
		t.Error("the explorer took the keys")
	}
	checkViews(t, e)
	feed(t, e, " e e:cd ../two<ret>")
	if e.side != nil {
		t.Error("the explorer came back though it was hidden")
	}
}

// Each project keeps what was open in it last, and a session with a name stays the one in use.
func TestChangeDirectoryAndSessions(t *testing.T) {
	top := twoProjects(t)
	one, two := filepath.Join(top, "one"), filepath.Join(top, "two")
	dir := t.TempDir()
	t.Chdir(two)
	s := begin(t, dir)
	s.options.ProjectMarkers = []string{".git"}
	s.KeepsSession()
	feed(t, s.Editor, ":open b<ret>")
	s.KeepSession()
	s.close()

	// In the start menu it is about the project that one goes to.
	t.Chdir(one)
	s = begin(t, dir)
	s.options.ProjectMarkers = []string{".git"}
	s.KeepsSession()
	s.ShowStart()
	last := func() bool {
		items, _ := s.Start()
		return slices.ContainsFunc(items, func(it StartItem) bool { return it.Label == "Last session" })
	}
	if last() {
		t.Error("there is a session in a project without one")
	}
	feed(t, s.Editor, ":cd ../two<ret>")
	if !last() {
		t.Error("the start menu does not have the session of the other project")
	}
	feed(t, s.Editor, ":cd ../one<ret>:open a<ret>")
	feed(t, s.Editor, ":cd ../two<ret>")
	if s.SessionChanged() {
		t.Error("the session there is replaced before anything is done")
	}
	files := func(root string) (out []string) {
		t.Helper()
		for _, x := range s.store.Sessions(root) {
			if x.Name == "" && x.Here && !x.Before {
				for _, f := range x.Files {
					out = append(out, filepath.Base(f.Path))
				}
			}
		}
		return out
	}
	if a, b := files(one), files(two); !slices.Equal(a, []string{"a"}) || !slices.Equal(b, []string{"b"}) {
		t.Errorf("the sessions have %v and %v", a, b)
	}
	feed(t, s.Editor, ":session add bug<ret>:cd ../one/sub<ret>")
	if k := s.session; k.name != "bug" || k.root != two || k.dir != filepath.Join(one, "sub") {
		t.Errorf("the session is %+v", k)
	}
	s.close() // or the store could still be writing when the directory is removed
}
