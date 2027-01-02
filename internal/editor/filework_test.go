package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// By the time that a new name is typed something else can have taken the file away.
func TestMoveWhatIsGone(t *testing.T) {
	project(t, "a=a\n", "d/b=b\n", "d/c=c\n")
	e := explorerTest(t, "d/c")
	feed(t, e, "/a<ret>r<C-u>new")
	if err := os.Remove("a"); err != nil {
		t.Fatal(err)
	}
	feed(t, e, "<ret>")
	wantError(t, e, "a is not there any more")

	// What is open has a name of its own, whether there is a file or not.
	feed(t, e, "<C-w>l:open none<ret>ix<esc>:move other<ret>")
	wantStatus(t, e, "none is now other")
	feed(t, e, ":open d/c<ret>")
	if err := os.RemoveAll("d"); err != nil {
		t.Fatal(err)
	}
	if err := e.movePath(abs(t, "d"), abs(t, "e"), false); err == nil || !strings.Contains(err.Error(), "d is not there any more") {
		t.Errorf("moving a directory that is gone says %v", err)
	}
	feed(t, e, ":move c<ret>")
	wantStatus(t, e, "d/c is now c")
}

// Marks, jumps and the quicklist lead to files that have another name by now, open or not.
func TestMovedPlaces(t *testing.T) {
	project(t, "d/a=one\ntwo\n", "d/b=one\ntwo\n", "da=one\ntwo\n")
	e := openTest(t, "d/a", "d/b", "da")
	feed(t, e, ":open d/a<ret>jMa:bc<ret>:open d/b<ret>jMb:open da<ret>jMd:bc<ret>")
	if err := e.movePath(abs(t, "d"), abs(t, "e"), false); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a": "e/a", "b": "e/b", "d": "da"} {
		feed(t, e, "gg'"+name)
		if got := e.view.doc.Name(); got != want || e.view.doc.text.Line(e.cursor(e.view)) != 1 {
			msg, _ := e.Status()
			t.Errorf("mark %s leads to %s, want %s (it says %q)", name, got, want, msg)
		}
	}

	// So they do in the next session.
	dir := t.TempDir()
	s := start(t, dir, allOn, "e/a")
	feed(t, s.Editor, "jMa:open da<ret>:bc e/a<ret>")
	if len(s.docs) != 1 {
		t.Fatalf("%d are open", len(s.docs))
	}
	if err := s.movePath(abs(t, "e"), abs(t, "f"), false); err != nil {
		t.Fatal(err)
	}
	s.crash()
	s = start(t, dir, allOn, "da")
	feed(t, s.Editor, "'a")
	if got := at(s.Editor); got != "f/a:2:1" {
		msg, _ := s.Status()
		t.Errorf("the mark of the last session leads to %s, and it says %q", got, msg)
	}
	s.close()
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
	link := &deleted{}
	if err := link.add(abs(t, "dir/link"), false); err != nil {
		t.Fatal(err)
	}
	if err := e.deletePlanned(link); err != nil {
		t.Error(err)
	}
	os.Symlink("../out", "dir/link")
	dir := &deleted{said: "it is gone"}
	if err := dir.add(abs(t, "dir"), true); err != nil {
		t.Fatal(err)
	}
	if err := e.deletePlanned(dir); err != nil {
		t.Error(err)
	}
	until(t, e, "gone", func() bool { s, _ := e.Status(); return s == "it is gone" })
	if isDir("dir") {
		t.Error("the directory stays")
	}
	wantFile(t, "out/keep", "1\n")
	if len(e.docs) != 1 || e.docs[0].path != "" {
		t.Errorf("%d documents are left open", len(e.docs))
	}
}

// What is typed while a directory is being deleted is not lost with it.
func TestTypedWhileDeleting(t *testing.T) {
	project(t, "dir/a=a\n", "dir/b=b\n")
	e := openTest(t, "dir/b", "dir/a")
	m := &deleted{said: "it is gone"}
	if err := m.add(abs(t, "dir"), true); err != nil {
		t.Fatal(err)
	}
	if err := m.add(abs(t, "dir/a"), false); err != nil {
		t.Fatal(err)
	}
	if err := e.deletePlanned(m); err != nil {
		t.Fatal(err)
	}
	feed(t, e, "ix<esc>")
	until(t, e, "gone", func() bool { s, _ := e.Status(); return strings.HasPrefix(s, "it is gone") })
	wantError(t, e, "changes that are not written")
	if len(e.docs) != 1 || e.view.doc.text.String() != "xa\n" || isDir("dir") {
		t.Errorf("%d documents, with %q", len(e.docs), e.view.doc.text.String())
	}
}

type toldMeanwhile func(e *Editor)

func (f toldMeanwhile) apply(e *Editor) { f(e) }

// Messages are taken in while a program lays out a text, and it does not undo what they change.
func TestFormatterMeanwhile(t *testing.T) {
	e := newTest(t, "#[a|]#b\n")
	e.options.Languages = map[string]LanguageOptions{"": {Formatter: []string{"sh", "-c", "while ! [ -e seen ]; do sleep 0.01; done; tr b c"}}}
	t.Chdir(t.TempDir())
	e.messages <- toldMeanwhile(func(*Editor) { writeTestFile(t, "seen", "", 0o644) })
	if err := e.format(e.view.doc, 10*time.Second); err != nil {
		t.Error(err)
	}
	wantDoc(t, e, "ac\n")
	os.Remove("seen")
	e.messages <- toldMeanwhile(func(e *Editor) {
		feed(t, e, "rx")
		writeTestFile(t, "seen", "", 0o644)
	})
	if err := e.format(e.view.doc, 10*time.Second); err != errMeanwhile {
		t.Errorf("it gives %v", err)
	}
	wantDoc(t, e, "xc\n")
}

// A document that is open shows even if its file cannot be read any more.
func TestOpenUnreadable(t *testing.T) {
	project(t, "a=a\n", "b=b\n")
	e := openTest(t, "a", "b")
	os.Remove("a")
	os.Mkdir("a", 0o755)
	if err := e.Open("a"); err != nil || e.view.doc.path != abs(t, "a") {
		t.Errorf("%s shows: %v", e.view.doc.path, err)
	}
}

func TestDeleteFileReplacedByDirectory(t *testing.T) {
	project(t, "a=old", "replacement/keep=keep")
	e := openTest(t, "a")
	if err := os.Rename("a", "original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename("replacement", "a"); err != nil {
		t.Fatal(err)
	}
	feed(t, e, ":delete!<ret>")
	until(t, e, "delete", func() bool { return e.deleting == 0 })
	wantFile(t, "a/keep", "keep")
	wantError(t, e, "changed")
}

func TestExplorerDeleteReplacement(t *testing.T) {
	project(t, "a/file=old", "b/keep=keep")
	e := explorerTest(t, "a/file")
	feed(t, e, "ggjd")
	if e.Picker() == nil {
		t.Fatal("no confirmation")
	}
	if err := os.Rename("a", "original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename("b", "a"); err != nil {
		t.Fatal(err)
	}
	feed(t, e, "<down><ret>")
	until(t, e, "delete", func() bool { return e.deleting == 0 })
	wantFile(t, "a/keep", "keep")
	wantError(t, e, "changed")
}
