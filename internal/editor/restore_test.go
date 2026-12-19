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
	e.Resize(80, 20)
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
	dir := t.TempDir()
	file := filepath.Join(dir, ".git", "COMMIT_EDITMSG")
	if err := os.Mkdir(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, file, "a\nb\nc\n", 0o644)
	s := start(t, filepath.Join(dir, "state"), allOn, file)
	feed(t, s.Editor, "jd:w<ret>")
	s.close()
	s = start(t, filepath.Join(dir, "state"), allOn, file)
	if s.cursor(s.view) != 0 || s.view.doc.history.Len() != 0 {
		t.Error("something was kept")
	}
	feed(t, s.Editor, "ilost<esc>")
	s.crash()
	s = start(t, filepath.Join(dir, "state"), allOn, file)
	s.says(":recover")
	s.close()
}
