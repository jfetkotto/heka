package git

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func stage(t *testing.T, name, text string) {
	t.Helper()
	if err := read(t, name).Stage(t.Context(), text); err != nil {
		t.Fatal(err)
	}
}

// Line endings go into the index as git would have put them there.
func TestStageLineEndings(t *testing.T) {
	repository(t)
	sh(t, "config", "core.autocrlf", "true")
	put(t, "a", "1\r\n2\r\n")
	sh(t, "add", "a")
	sh(t, "commit", "-qm", "x")
	put(t, "a", "1\r\nx\r\n")
	stage(t, "a", "1\r\nx\r\n")
	if got := sh(t, "cat-file", "blob", ":a"); got != "1\nx\n" {
		t.Errorf("staged is %q", got)
	}
	if got := sh(t, "diff", "--name-only"); got != "" {
		t.Errorf("git still sees changes in %s", got)
	}
}

func TestStageKeepsMode(t *testing.T) {
	repository(t)
	put(t, "a", "1\n")
	sh(t, "add", "a")
	sh(t, "update-index", "--chmod=+x", "a")
	stage(t, "a", "2\n")
	if got := sh(t, "ls-files", "-s"); !strings.HasPrefix(got, "100755 ") {
		t.Errorf("there is %s", got)
	}
}

func TestStageLocked(t *testing.T) {
	repository(t)
	put(t, "a", "1\n")
	sh(t, "add", "a")
	put(t, ".git/index.lock", "")
	if err := read(t, "a").Stage(t.Context(), "2\n"); err == nil || !strings.Contains(err.Error(), "index.lock") {
		t.Errorf("with the index locked it says %v", err)
	}
	if err := os.Remove(".git/index.lock"); err != nil {
		t.Fatal(err)
	}
	if f := read(t, "a"); f.Index.Text != "1\n" {
		t.Errorf("staged is %q", f.Index.Text)
	}
}

// Each worktree and each submodule has an index, and a message, of its own.
func TestStageElsewhere(t *testing.T) {
	dir := repository(t)
	put(t, "a", "1\n")
	sh(t, "add", "a")
	sh(t, "commit", "-qm", "x")
	tree, outer := t.TempDir()+"/tree", t.TempDir()
	sh(t, "worktree", "add", "-q", "-b", "other", tree)
	sh(t, "init", "-q", outer)
	sh(t, "-C", outer, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", dir, "sub")
	for _, in := range []string{tree, outer + "/sub"} {
		t.Chdir(in)
		stage(t, "a", "2\n")
		if got := sh(t, "show", ":a"); got != "2\n" {
			t.Errorf("in %s staged is %q", in, got)
		}
		r := read(t, "a").Repo
		if _, err := r.Draft(t.Context()); err != nil {
			t.Error(err)
		}
		if short, err := r.Commit(t.Context(), "there"); err != nil || !strings.HasSuffix(short, " there") {
			t.Errorf("in %s it commits %q, %v", in, short, err)
		}
	}
	t.Chdir(dir)
	if got := sh(t, "show", ":a") + sh(t, "log", "-1", "--format=%s"); got != "1\nx\n" {
		t.Errorf("the first has %q", got)
	}
}

func TestFirstCommit(t *testing.T) {
	repository(t)
	put(t, "a", "1\n")
	r := read(t, "a").Repo
	if _, err := r.Draft(t.Context()); !errors.Is(err, ErrNotStaged) {
		t.Errorf("with nothing staged it says %v", err)
	}
	stage(t, "a", "1\n")
	d, err := r.Draft(t.Context())
	if err != nil || !strings.Contains(d.Diff, "+1") || d.Message != "" {
		t.Errorf("there is %+v, %v", d, err)
	}
	if short, err := r.Commit(t.Context(), "first\n"); err != nil || !strings.HasSuffix(short, " first") {
		t.Errorf("it commits %q, %v", short, err)
	}
}

func TestNoGit(t *testing.T) {
	dir := repository(t)
	t.Setenv("PATH", t.TempDir())
	if _, err := Read(t.Context(), dir+"/a", nil); err == nil {
		t.Errorf("without git it says %v", err)
	}
}
