package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// age makes all files below some directories look old.
func age(t *testing.T, by time.Duration, dirs ...string) {
	t.Helper()
	then := time.Now().Add(-by)
	for _, dir := range dirs {
		names, err := filepath.Glob(filepath.Join(dir, "*"))
		if err != nil || len(names) == 0 {
			t.Fatalf("nothing in %s: %v", dir, err)
		}
		for _, name := range names {
			if err := os.Chtimes(name, then, then); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func count(dir string) int {
	entries, _ := os.ReadDir(dir)
	return len(entries)
}

// prunes opens a store, which removes what is too old, and closes it.
func prunes(t *testing.T, dir string) {
	t.Helper()
	s := Open(dir)
	s.Sync()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestPruneRecovery(t *testing.T) {
	dir := t.TempDir()
	recovery, sessions := filepath.Join(dir, "recovery"), filepath.Join(dir, "sessions")
	a := Open(dir)
	a.Recovery(1, sample("/x", "one", 1), Found{})
	a.Recovery(2, sample("", "scratch", 1), Found{})
	a.Sync()

	age(t, keepFor+time.Hour, recovery, sessions)
	prunes(t, dir)
	if count(recovery) != 2 || count(sessions) != 1 {
		t.Fatalf("while it runs: %d files and %d marks are left", count(recovery), count(sessions))
	}

	crash(a)
	age(t, keepFor-time.Hour, recovery)
	prunes(t, dir)
	if count(recovery) != 2 || count(sessions) != 0 {
		t.Fatalf("just after a crash: %d files and %d marks are left", count(recovery), count(sessions))
	}

	age(t, keepFor+time.Hour, recovery)
	prunes(t, dir)
	if n := count(recovery); n != 0 {
		t.Errorf("long after a crash: %d files are left", n)
	}
}

// A mark that is new may not be locked yet, and a file that has no name may be about to
// get it.
func TestPruneLeft(t *testing.T) {
	dir := t.TempDir()
	dirs := []string{dir}
	for _, name := range []string{"files", "projects", "projects/named", "recovery", "sessions"} {
		dirs = append(dirs, filepath.Join(dir, name))
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, tmpPrefix+"1"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mark, named, other := filepath.Join(dir, "sessions", "1"), filepath.Join(dir, "projects/named", "work"), filepath.Join(dir, "marks.json")
	for _, name := range []string{mark, named, other} {
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	left := func() (n int) {
		for _, d := range dirs {
			if _, err := os.Stat(filepath.Join(d, tmpPrefix+"1")); err == nil {
				n++
			}
		}
		return n
	}
	prunes(t, dir)
	if _, err := os.Stat(mark); err != nil || left() != len(dirs) {
		t.Fatalf("new ones: %v, %d files", err, left())
	}
	age(t, 10*keepFor, dirs...)
	prunes(t, dir)
	if _, err := os.Stat(mark); err == nil || left() != 0 {
		t.Errorf("old ones: %v, %d files", err, left())
	}
	for _, name := range []string{named, other} {
		if _, err := os.Stat(name); err != nil {
			t.Error(err)
		}
	}
}
