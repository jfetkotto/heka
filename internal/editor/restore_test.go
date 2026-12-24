package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/state"
)

// session is a run of the editor on a file. Runs share the state directory.
type session struct {
	*Editor
	t     *testing.T
	store *state.Store
}

var allOn = Options{RestorePosition: true, PersistentUndo: true}

func start(t *testing.T, dir string, o Options, paths ...string) session {
	t.Helper()
	store := state.Open(dir)
	e := New(&fakeClipboard{}, store, o)
	e.Resize(85, 21)
	if len(paths) == 0 {
		e.RestoreScratch()
	}
	for _, p := range paths {
		if err := e.Open(p); err != nil {
			t.Fatal(err)
		}
	}
	return session{e, t, store}
}

// The line endings go with the text wherever it comes from, or what is typed after that would
// have others.
func TestLineEndingsAgain(t *testing.T) {
	dir, file := setup(t, "1\n2\n3\n")
	s := start(t, dir, allOn, file)
	feed(t, s.Editor, ":line-ending crlf<ret> u<down><ret>") // the tree of what can be undone
	s.want("1\n2\n3\n", false)
	if got := s.view.doc.LineEnding(); got != "lf" {
		t.Errorf("after the undo tree the lines end in %s", got)
	}
	feed(t, s.Editor, "ox<esc>")
	s.want("1\nx\n2\n3\n", true)
	feed(t, s.Editor, "u:line-ending crlf<ret>")
	s.crash()
	s = start(t, dir, allOn, file)
	s.want("1\n2\n3\n", false)
	feed(t, s.Editor, ":recover<ret>")
	if got := s.view.doc.LineEnding(); got != "crlf" {
		t.Errorf("what was recovered has lines that end in %s", got)
	}
	feed(t, s.Editor, "ox<esc>:w<ret>")
	wantFile(t, file, "1\r\nx\r\n2\r\n3\r\n")
	s.close()
}

func (s session) close() {
	s.t.Helper()
	s.Editor.Close()
	if err := s.store.Close(); err != nil {
		s.t.Error(err)
	}
}

// crash ends the session as a kill after the last timer would. Closing the
// store gives up its lock and leaves the recovery files.
func (s session) crash() {
	s.t.Helper()
	s.KeepRecovery()
	if err := s.store.Close(); err != nil {
		s.t.Error(err)
	}
}

func (s session) want(txt string, modified bool) {
	s.t.Helper()
	if got := s.view.doc.text.String(); got != txt || s.view.doc.Modified() != modified {
		s.t.Errorf("text %q, modified %v, want %q and %v", got, s.view.doc.Modified(), txt, modified)
	}
}

func (s session) says(part string) {
	s.t.Helper()
	if msg, _ := s.Status(); !strings.Contains(msg, part) || part == "" && msg != "" {
		s.t.Errorf("status is %q, want %q", msg, part)
	}
}

func setup(t *testing.T, s string) (dir, file string) {
	t.Helper()
	dir = t.TempDir()
	file = filepath.Join(dir, "file")
	writeTestFile(t, file, s, 0o644)
	return filepath.Join(dir, "state"), file
}

func TestRestorePosition(t *testing.T) {
	dir, file := setup(t, strings.Repeat("some line\n", 100))
	s := start(t, dir, allOn, file)
	feed(t, s.Editor, "50Gwzz")
	want, top := shown(s.Editor), s.view.top
	at := s.cursor(s.view)
	s.close()

	s = start(t, dir, allOn, file)
	if s.cursor(s.view) != at || s.view.top != top {
		t.Errorf("at %d with top %d, want %d and %d, from %q", s.cursor(s.view), s.view.top, at, top, want)
	}
	s.close()

	// Not by itself if it is turned off, but with a key.
	s = start(t, dir, Options{}, file)
	if s.cursor(s.view) != 0 || s.view.top != 0 {
		t.Errorf("at %d though turned off", s.cursor(s.view))
	}
	feed(t, s.Editor, "g'")
	if s.cursor(s.view) != at {
		t.Errorf("g ' goes to %d, want %d", s.cursor(s.view), at)
	}
	s.close()

	// The file can be shorter by now.
	writeTestFile(t, file, "漢\n", 0o644)
	s = start(t, dir, allOn, file)
	feed(t, s.Editor, "l")
	s.close()
}

func TestPersistentUndo(t *testing.T) {
	dir, file := setup(t, "one two three\n")
	s := start(t, dir, allOn, file)
	feed(t, s.Editor, "wd:w<ret>wd:w<ret>")
	s.want("three\n", false)
	s.close()

	s = start(t, dir, allOn, file)
	s.want("three\n", false)
	s.says("")
	feed(t, s.Editor, "u")
	s.want("two three\n", true)
	feed(t, s.Editor, "u")
	s.want("one two three\n", true)
	feed(t, s.Editor, "UU")
	s.want("three\n", false)
	feed(t, s.Editor, "u:w<ret>") // writing an older state keeps the newer one
	s.close()

	s = start(t, dir, allOn, file)
	s.want("two three\n", false)
	feed(t, s.Editor, "U")
	s.want("three\n", true)
	feed(t, s.Editor, ":q!<ret>")
	s.close()

	s = start(t, dir, Options{RestorePosition: true}, file)
	feed(t, s.Editor, "u")
	s.want("two three\n", false)
	s.close()
}

// What :q! gives up can still be had back.
// To look at the bytes, and to close or write the file there, leaves the history of the text.
func TestPersistentUndoInHex(t *testing.T) {
	for _, keys := range []string{":xxd<ret>:q<ret>", ":xxd<ret>:w<ret>"} {
		dir, file := setup(t, "one\n")
		s := start(t, dir, allOn, file)
		feed(t, s.Editor, "ix<esc>:w<ret>"+keys)
		s.close()
		s = start(t, dir, allOn, file)
		feed(t, s.Editor, "u")
		if got := s.view.doc.text.String(); got != "one\n" {
			t.Errorf("after %s undo leads to %q", keys, got)
		}
		s.close()
	}

	// What is no text is never shown as one.
	dir, file := setup(t, "a\x00b\n")
	s := start(t, dir, allOn, file)
	feed(t, s.Editor, "lr2:w<ret>")
	s.close()
	for range 2 {
		s = start(t, dir, allOn, file)
		if n := s.view.doc.hex.side.history.Len(); n != 1 {
			t.Errorf("there are %d steps to undo, want 1", n)
		}
		s.close()
	}
}

func TestRedoWhatWasDiscarded(t *testing.T) {
	dir, file := setup(t, "one\n")
	s := start(t, dir, allOn, file)
	feed(t, s.Editor, "ix<esc>:q!<ret>")
	s.close()
	s = start(t, dir, allOn, file)
	s.want("one\n", false)
	s.says("")
	feed(t, s.Editor, "U")
	s.want("xone\n", true)
	s.close()
}

func TestUndoAfterChangeElsewhere(t *testing.T) {
	dir, file := setup(t, "one\nline\n")
	s := start(t, dir, allOn, file)
	feed(t, s.Editor, "ix<esc>:w<ret>j")
	s.close()
	writeTestFile(t, file, "new\nxone\nline\n", 0o644)
	s = start(t, dir, allOn, file)
	s.want("new\nxone\nline\n", false)
	if line := s.view.doc.text.Line(s.cursor(s.view)); line != 2 {
		t.Errorf("the cursor did not move along: it is on line %d", line+1)
	}
	feed(t, s.Editor, "u")
	s.want("xone\nline\n", true)
	feed(t, s.Editor, "u")
	s.want("one\nline\n", true)
	s.close()
}

func TestReopenInSession(t *testing.T) {
	dir, file := setup(t, "one\n")
	s := start(t, dir, allOn, file)
	feed(t, s.Editor, "ix<esc>:w<ret>:bc<ret>")
	if err := s.Open(file); err != nil {
		t.Fatal(err)
	}
	feed(t, s.Editor, "u")
	s.want("one\n", true)
	s.close()
}

func TestRecover(t *testing.T) {
	dir, file := setup(t, "one\n")
	s := start(t, dir, allOn, file)
	feed(t, s.Editor, "ia<esc>:w<ret>ib<esc>")
	if !s.NeedsRecovery() {
		t.Error("nothing to keep")
	}
	s.KeepRecovery()
	if s.NeedsRecovery() {
		t.Error("still something to keep")
	}
	feed(t, s.Editor, "ic") // in the middle of inserting
	s.crash()

	// It is offered until something is done about it.
	for range 2 {
		s = start(t, dir, allOn, file)
		s.want("aone\n", false)
		s.says(":recover")
		s.close()
	}
	s = start(t, dir, allOn, file)
	feed(t, s.Editor, ":recover<ret>")
	s.want("abcone\n", true)
	s.crash() // before it is written

	s = start(t, dir, allOn, file)
	s.says(":recover")
	feed(t, s.Editor, ":recover<ret>u")
	s.want("abone\n", true)
	feed(t, s.Editor, "uu")
	s.want("one\n", true)
	feed(t, s.Editor, "UUU:w<ret>")
	wantFile(t, file, "abcone\n")
	s.close()

	s = start(t, dir, allOn, file)
	s.says("")
	feed(t, s.Editor, ":recover<ret>")
	wantError(t, s.Editor, "nothing to recover")
	s.close()
}

// The file was changed, and worked on elsewhere, after the crash.
func TestRecoverWhenFileChanged(t *testing.T) {
	for _, o := range []Options{allOn, {}} {
		dir, file := setup(t, "one\n")
		s := start(t, dir, o, file)
		feed(t, s.Editor, "ilost <esc>")
		s.crash()
		writeTestFile(t, file, "other\n", 0o644)
		s = start(t, dir, o, file)
		s.want("other\n", false)
		feed(t, s.Editor, ":recover<ret>")
		s.want("lost one\n", true)
		feed(t, s.Editor, ":q!<ret>")
		s.close()
		s = start(t, dir, o, file)
		s.want("other\n", false)
		s.says("")
		s.close()
	}
}

func TestTwoLost(t *testing.T) {
	dir, file := setup(t, "one\n")
	a, b := start(t, dir, allOn, file), start(t, dir, allOn, file)
	a.now = func() time.Time { return time.Unix(100, 0) }
	b.now = func() time.Time { return time.Unix(200, 0) }
	feed(t, a.Editor, "ia<esc>")
	feed(t, b.Editor, "ib<esc>")
	a.KeepRecovery()
	a.store.Sync()
	c := start(t, dir, allOn, file)
	c.says("another heka")
	c.close()
	a.crash()
	b.crash()

	s := start(t, dir, allOn, file)
	feed(t, s.Editor, ":recover<ret>")
	s.want("bone\n", true)
	feed(t, s.Editor, "<A-U>")
	s.want("aone\n", true)
	s.close()
}

// What was lost stays until the user has decided about it, whatever is written before that.
func TestRecoverAfterWriting(t *testing.T) {
	for _, o := range []Options{allOn, {}} {
		lose := func(t *testing.T) (dir, file string) {
			dir, file = setup(t, "one\n")
			s := start(t, dir, o, file)
			feed(t, s.Editor, "ilost <esc>")
			s.crash()
			return dir, file
		}
		t.Run("the file", func(t *testing.T) {
			dir, file := lose(t)
			for i := range 4 {
				s := start(t, dir, o, file)
				s.says(":recover")
				want := i + 1 // what was lost, and an x for each time
				if !o.PersistentUndo {
					want = min(want, 2) // and what is on the disk by now
				}
				if n := s.view.doc.history.Len(); n != want {
					t.Errorf("the history has %d steps, want %d", n, want)
				}
				feed(t, s.Editor, "ix<esc>:w<ret>")
				s.close()
			}
			s := start(t, dir, o, file)
			feed(t, s.Editor, "iy<esc>:w<ret>:recover<ret>")
			s.says("recovered")
			s.want("lost one\n", true)
			feed(t, s.Editor, ":w<ret>")
			s.close()
			s = start(t, dir, o, file)
			s.want("lost one\n", false)
			s.says("")
			if n := recoveryFiles(t, s, dir); n != 0 {
				t.Errorf("%d files are left", n)
			}
			s.close()
		})
		t.Run("a copy", func(t *testing.T) {
			dir, file := lose(t)
			s := start(t, dir, o, file)
			feed(t, s.Editor, ":w "+file+"2<ret>:recover<ret>")
			s.want("lost one\n", true) // it can be had here as well
			feed(t, s.Editor, ":w<ret>")
			wantFile(t, file, "one\n")
			wantFile(t, file+"2", "lost one\n")
			s.close()
			s = start(t, dir, o, file+"2")
			s.says("")
			s.close()
			s = start(t, dir, o, file)
			feed(t, s.Editor, ":w "+file+"3<ret>:recover!<ret>")
			s.close()
			s = start(t, dir, o, file)
			s.says(":recover")
			feed(t, s.Editor, ":recover<ret>")
			s.want("lost one\n", true)
			s.close()
		})
		t.Run("another name", func(t *testing.T) {
			dir, file := lose(t)
			s := start(t, dir, o, file)
			feed(t, s.Editor, ":move "+file+"2<ret>")
			s.close()
			for i := range 2 {
				s = start(t, dir, o, file+"2")
				s.says(":recover")
				if n := s.view.doc.history.Len(); n != 1 {
					t.Errorf("the history has %d steps", n)
				}
				if i == 0 {
					s.close()
				}
			}
			feed(t, s.Editor, ":recover<ret>:w<ret>")
			wantFile(t, file+"2", "lost one\n")
			if n := recoveryFiles(t, s, dir); n != 0 {
				t.Errorf("%d files are left", n)
			}
			s.close()
		})
		t.Run("not wanted", func(t *testing.T) {
			dir, file := lose(t)
			s := start(t, dir, o, file)
			feed(t, s.Editor, ":recover!<ret>")
			s.says("dropped")
			s.want("one\n", false)
			feed(t, s.Editor, ":recover<ret>")
			wantError(t, s.Editor, "nothing to recover")
			feed(t, s.Editor, "U")
			s.want("lost one\n", true)
			s.close()
			s = start(t, dir, o, file)
			s.want("one\n", false)
			s.says("")
			s.close()
		})
	}
}

// A file can be opened for a change to it, and not shown. When it is, the user is told.
// After a panic in the middle of a change the selection can be outside of the text. That is not
// to cost the changes, of this file and of those after it.
func TestRecoverAfterPanic(t *testing.T) {
	for _, keys := range []string{"%", "%<A-;>"} { // with the cursor at the end, and at the start
		dir, file := setup(t, "one\n")
		other := filepath.Join(filepath.Dir(file), "other")
		writeTestFile(t, other, "two\n", 0o644)
		s := start(t, dir, allOn, file, other)
		feed(t, s.Editor, "ix<esc>gnia lot of work <esc>")
		if s.view.doc.path != file {
			t.Fatalf("%s is in view", s.view.doc.path)
		}
		s.KeepRecovery()
		feed(t, s.Editor, keys)
		s.view.doc.servers = []*server{nil} // which panics when it is told of the change
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			feed(t, s.Editor, "d")
		}()
		s.view.doc.servers = nil
		s.crash()

		for path, want := range map[string]string{file: "a lot of work one\n", other: "xtwo\n"} {
			s = start(t, dir, allOn, path)
			s.says(":recover")
			feed(t, s.Editor, ":recover<ret>")
			if path == file {
				wantDoc(t, s.Editor, "")
				feed(t, s.Editor, "u")
			}
			wantDoc(t, s.Editor, want)
			feed(t, s.Editor, ":w<ret>")
			s.close()
		}
	}
}

func TestRecoverOpenedBehind(t *testing.T) {
	project(t, "a=a\n", "b=foo\n")
	dir := t.TempDir()
	s := start(t, dir, allOn, "b")
	feed(t, s.Editor, "ilost <esc>")
	s.crash()
	s = start(t, dir, allOn, "a")
	s.Resize(120, 30)
	feed(t, s.Editor, ":replace foo bar<ret>")
	until(t, s.Editor, "listed", func() bool { return !s.picker.loading })
	feed(t, s.Editor, "<ret>:wa<ret>")
	wantFile(t, "b", "bar\n")
	feed(t, s.Editor, ":open b<ret>")
	s.says(":recover")
	feed(t, s.Editor, ":open a<ret>:open b<ret>")
	s.says("") // once
	feed(t, s.Editor, ":recover<ret>")
	s.want("lost foo\n", true)
	s.close()
}

// Of two versions one is taken, and the other stays until that is decided about as well, also
// where the history does not outlast the session.
func TestRecoverOneOfTwo(t *testing.T) {
	large := strings.Repeat("some line of it\n", 33<<20/16)
	for _, c := range []struct {
		name, text string
		o          Options
		crash      bool
	}{
		{"with undo", "one\n", allOn, false}, {"with undo, and a crash", "one\n", allOn, true}, {"without undo", "one\n", Options{}, false},
		{"without undo, and a crash", "one\n", Options{}, true}, {"large", large, allOn, false}, {"large, and a crash", large, allOn, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, file := setup(t, c.text)
			a, b := start(t, dir, c.o, file), start(t, dir, c.o, file)
			now := time.Now()
			a.now = func() time.Time { return now.Add(-2 * time.Hour) }
			b.now = func() time.Time { return now.Add(-time.Hour) }
			feed(t, a.Editor, "iolder <esc>")
			feed(t, b.Editor, "inewer <esc>")
			a.crash()
			b.crash()
			begins := func(s session, want string) {
				t.Helper()
				if got := s.view.doc.text.Text(0, len(want)); got != want {
					t.Errorf("it begins with %q, want %q", got, want)
				}
			}

			s := start(t, dir, c.o, file)
			s.says("and 1 older")
			feed(t, s.Editor, ":recover<ret>")
			begins(s, "newer ")
			s.says(":recover goes on to the one from")
			if c.crash {
				s.crash()
				s = start(t, dir, c.o, file)
				feed(t, s.Editor, ":recover<ret>")
				begins(s, "newer ")
			}
			for range 2 { // of the large file each version is there by itself until it is written
				if len(s.view.doc.unsaved) > 1 {
					feed(t, s.Editor, ":recover<ret>")
				}
			}
			feed(t, s.Editor, ":w<ret>")
			s.close()

			s = start(t, dir, c.o, file)
			s.says(":recover takes")
			feed(t, s.Editor, ":recover<ret>")
			begins(s, "older ")
			feed(t, s.Editor, ":w<ret>")
			if n := recoveryFiles(t, s, dir); n != 0 {
				t.Errorf("%d files are left", n)
			}
			s.close()
			s = start(t, dir, c.o, file)
			s.says("")
			begins(s, "older ")
			s.close()
		})
	}
}

func TestRecoverScratch(t *testing.T) {
	dir := t.TempDir()
	s := start(t, dir, allOn)
	feed(t, s.Editor, "inotes<esc>")
	s.crash()
	s = start(t, dir, allOn)
	s.says(":recover")
	feed(t, s.Editor, ":recover<ret>")
	s.want("notes", true)
	s.close()
	s = start(t, dir, allOn)
	s.says("")
	s.close()
}

func TestCommitMessageKeepsNothing(t *testing.T) {
	for _, name := range []string{".git/COMMIT_EDITMSG", ".git/x", "bare/worktrees/x/COMMIT_EDITMSG"} {
		dir := t.TempDir()
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, file, "a\nb\nc\n", 0o644)
		s := start(t, filepath.Join(dir, "state"), allOn, file)
		feed(t, s.Editor, "jd:w<ret>")
		s.close()
		s = start(t, filepath.Join(dir, "state"), allOn, file)
		if s.cursor(s.view) != 0 || s.view.doc.history.Len() != 0 {
			t.Errorf("something was kept of %s", name)
		}
		feed(t, s.Editor, "ilost<esc>")
		s.crash()
		s = start(t, filepath.Join(dir, "state"), allOn, file)
		s.says(":recover")
		s.close()
	}
}

// The next message can be begun with one that was lost, and says so.
func TestRecoverCommitMessage(t *testing.T) {
	repository(t, "a=1\n")
	writeTestFile(t, "a", "2\n", 0o644)
	runGit(t, "add", "a")
	dir := t.TempDir()
	message := func() session {
		s := start(t, dir, allOn, "a")
		s.options.Git = true
		feed(t, s.Editor, " gc")
		writing(t, s.Editor)
		return s
	}
	s := message()
	s.says("write the message: :wq commits, and :q! gives up")
	feed(t, s.Editor, "mine")
	s.crash()
	s = message()
	s.says(":recover brings back the one from ")
	feed(t, s.Editor, "<esc>:recover<ret>")
	if got := s.view.doc.text.String(); !strings.HasPrefix(got, "mine\n") {
		t.Errorf("it brings back %q", got)
	}
	feed(t, s.Editor, ":wq<ret>")
	committing(t, s.Editor)
	if got := runGit(t, "log", "-1", "--format=%s"); got != "mine\n" {
		t.Errorf("committed is %q", got)
	}
	s.close()
}

// unwritable has nothing written for recovery until it is called.
func unwritable(t *testing.T, s session, dir string) (mend func()) {
	t.Helper()
	s.store.Sync()
	marks := filepath.Join(dir, "sessions")
	if err := os.RemoveAll(marks); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, marks, "", 0o600)
	return func() {
		if err := os.Remove(marks); err != nil {
			t.Fatal(err)
		}
	}
}

func recoveryFiles(t *testing.T, s session, dir string) int {
	t.Helper()
	s.store.Sync()
	files, err := os.ReadDir(filepath.Join(dir, "recovery"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return len(files)
}

func TestRecoveryIsTriedAgain(t *testing.T) {
	dir, file := setup(t, "one\n")
	s := start(t, dir, allOn, file)
	mend := unwritable(t, s, dir)
	feed(t, s.Editor, "inew <esc>")
	s.KeepRecovery()
	if s.store.Sync(); !s.NeedsRecovery() {
		t.Error("it takes what failed for written")
	}
	s.KeepRecovery()
	s.says("changes cannot be kept for recovery")
	mend()
	s.KeepRecovery()
	if n := recoveryFiles(t, s, dir); n != 1 || s.NeedsRecovery() || s.KeepRecovery() {
		t.Errorf("there are %d files, and needs recovery is %v", n, s.NeedsRecovery())
	}
	s.crash()
	s = start(t, dir, allOn, file)
	feed(t, s.Editor, ":recover<ret>")
	s.want("new one\n", true)
	s.close()
}

// What was found stays where it is until it is kept elsewhere.
func TestRecoverWithoutRoom(t *testing.T) {
	dir, file := setup(t, "one\n")
	s := start(t, dir, allOn, file)
	feed(t, s.Editor, "inew <esc>")
	s.crash()

	s = start(t, dir, allOn, file)
	mend := unwritable(t, s, dir)
	feed(t, s.Editor, ":recover<ret>")
	if n := recoveryFiles(t, s, dir); n != 1 {
		t.Errorf("there are %d files after a failure, want the old one", n)
	}
	mend()
	s.KeepRecovery()
	if n := recoveryFiles(t, s, dir); n != 1 {
		t.Errorf("there are %d files, want the new one", n)
	}
	s.crash()
	s = start(t, dir, allOn, file)
	s.says(":recover")
	feed(t, s.Editor, ":recover<ret>:w<ret>")
	if n := recoveryFiles(t, s, dir); n != 0 {
		t.Errorf("there are %d files after all is written", n)
	}
	s.close()
}

// Writing something else must not lose it either, if there is no history that has it.
func TestLostWithoutHistory(t *testing.T) {
	dir := t.TempDir()
	message := filepath.Join(dir, ".git", "COMMIT_EDITMSG")
	if err := os.Mkdir(filepath.Dir(message), 0o755); err != nil {
		t.Fatal(err)
	}
	for file, text := range map[string]string{message: "a\n", filepath.Join(dir, "large"): strings.Repeat("some line of it\n", 33<<20/16)} {
		writeTestFile(t, file, text, 0o644)
		s := start(t, filepath.Join(dir, "state"), allOn, file)
		feed(t, s.Editor, "iLOST<esc>")
		s.crash()
		s = start(t, filepath.Join(dir, "state"), allOn, file)
		s.says(":recover")
		feed(t, s.Editor, "iother<esc>:w<ret>")
		s.close()
		s = start(t, filepath.Join(dir, "state"), allOn, file)
		s.says(":recover")
		feed(t, s.Editor, ":recover<ret>")
		if got := s.view.doc.text.Text(0, 4); got != "LOST" {
			t.Errorf("%s: %q is recovered", filepath.Base(file), got)
		}
		feed(t, s.Editor, ":w<ret>")
		s.close()
		s = start(t, filepath.Join(dir, "state"), allOn, file)
		s.says("")
		s.close()
	}
}

// A file that gets another name is looked for by that.
func TestRecoverMoved(t *testing.T) {
	dir, file := setup(t, "one\n")
	s := start(t, dir, allOn, file)
	feed(t, s.Editor, "inew <esc>")
	s.KeepRecovery()
	other := filepath.Join(filepath.Dir(file), "other")
	feed(t, s.Editor, ":move "+strings.ReplaceAll(other, "-", "<minus>")+"<ret>")
	if !s.NeedsRecovery() {
		t.Error("it is only kept by the old name")
	}
	s.crash()
	s = start(t, dir, allOn, other)
	feed(t, s.Editor, ":recover<ret>")
	s.want("new one\n", true)
	s.close()
}

// What is written after all is what would have been written.
func TestRecoverEncoding(t *testing.T) {
	for _, c := range []struct{ name, file, keys, want, undone string }{
		{"bytes", "abc\n", ":xxd<ret>iff<esc>", "\xffabc\n", "abc\n"},
		{"chosen", "caf\xe9\n", ":encoding utf-8<ret>i漢<esc>", "漢café\n", "café\n"},
		{"kept", "caf\xe9\n", "ié<esc>", "\xe9caf\xe9\n", "caf\xe9\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, file := setup(t, c.file)
			s := start(t, dir, allOn, file)
			feed(t, s.Editor, c.keys)
			s.crash()
			s = start(t, dir, allOn, file)
			feed(t, s.Editor, ":recover<ret>:w<ret>")
			wantFile(t, file, c.want)
			feed(t, s.Editor, "u:w<ret>")
			wantFile(t, file, c.undone)
			s.close()
		})
	}
}

// The encoding is a change too if it is the only one.
func TestRecoverOnlyEncoding(t *testing.T) {
	for _, c := range []struct{ name, keys, elsewhere, want string }{
		{"nothing else", ":encoding utf-8<ret>", "", "café\n"},
		{"after what was written", "ix<esc>:w<ret>:encoding utf-8<ret>", "", "xcafé\n"},
		{"after a text that was kept", "ix<esc>:w<ret>", "", "xcafé\n"},
		{"the file has changed", ":encoding utf-8<ret>", "caf\xe9s\n", "café\n"}, // as a lost text would be: u goes back to the other,
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, file := setup(t, "caf\xe9\n")
			s := start(t, dir, allOn, file)
			feed(t, s.Editor, c.keys)
			if c.name == "after a text that was kept" {
				feed(t, s.Editor, "iy<esc>")
				s.KeepRecovery()
				feed(t, s.Editor, ":encoding utf-8<ret>")
				if !s.NeedsRecovery() {
					t.Error("it takes the encoding for kept")
				}
				feed(t, s.Editor, "u")
			}
			s.crash()
			if c.elsewhere != "" {
				writeTestFile(t, file, c.elsewhere, 0o644)
			}
			s = start(t, dir, allOn, file)
			s.says(":recover")
			feed(t, s.Editor, ":recover<ret>")
			if c.elsewhere == "" {
				s.says("writes the file in utf-8")
			}
			feed(t, s.Editor, ":w<ret>")
			wantFile(t, file, c.want)
			s.close()
			s = start(t, dir, allOn, file)
			s.says("")
			s.close()
		})
	}
}

// To have gone back to before what was written is a change, even to the very start.
func TestRecoverUndone(t *testing.T) {
	dir, file := setup(t, "one\n")
	s := start(t, dir, allOn, file)
	feed(t, s.Editor, "ix<esc>:w<ret>u")
	s.crash()
	s = start(t, dir, allOn, file)
	s.says(":recover")
	feed(t, s.Editor, ":recover<ret>")
	s.want("one\n", true)
	s.close()
}

// To undo in a later session gives back the encoding too.
func TestUndoEncodingLater(t *testing.T) {
	dir, file := setup(t, "\xc3\xa9x\n")
	s := start(t, dir, allOn, file)
	feed(t, s.Editor, ":xxd<ret>vld:w<ret>")
	wantFile(t, file, "\xa9x\n")
	s.close()

	writeTestFile(t, file, "\xe9\xe8x\n", 0o644) // by something else, in another encoding
	s = start(t, dir, allOn, file)
	feed(t, s.Editor, "u:w<ret>")
	wantFile(t, file, "\xa9x\n")
	feed(t, s.Editor, "u:w<ret>")
	wantFile(t, file, "éx\n")
	feed(t, s.Editor, "UU:w<ret>")
	wantFile(t, file, "\xe9\xe8x\n")
	s.close()
}
