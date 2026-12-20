package git

import (
	"os"
	"os/exec"
	"testing"
)

func TestSummary(t *testing.T) {
	repository(t)
	want := func(what string, want Summary) {
		t.Helper()
		r, _, err := Find(t.Context(), ".")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := r.Summary(t.Context()); err != nil || got != want {
			t.Errorf("%s: there is %+v, %v, want %+v", what, got, err, want)
		}
	}
	want("empty", Summary{})
	put(t, ".gitignore", "ignored\n")
	put(t, "a", "1\n2\n3\n")
	want("untracked", Summary{Dirty: true})
	sh(t, "add", ".")
	want("before the first commit", Summary{Added: 4, Dirty: true})
	sh(t, "commit", "-qm", "x")
	put(t, "ignored", "x\n")
	want("clean", Summary{})
	put(t, "a", "1\nx\n3\n4\n")
	want("changed", Summary{Added: 2, Removed: 1, Dirty: true})
	sh(t, "add", "a")
	want("staged", Summary{Added: 2, Removed: 1, Dirty: true})
	put(t, "a", "1\nx\n3\n4\n5\n")
	put(t, "sub/bin", "a\x00b")
	sh(t, "add", "sub")
	want("both, and a binary file", Summary{Added: 3, Removed: 1, Dirty: true})
	sh(t, "reset", "-q", "--hard")
	if err := os.Remove("a"); err != nil {
		t.Fatal(err)
	}
	want("deleted", Summary{Removed: 3, Dirty: true})

	sh(t, "reset", "-q", "--hard")
	sh(t, "checkout", "-qb", "other")
	put(t, "a", "other\n")
	sh(t, "commit", "-qam", "other")
	sh(t, "checkout", "-q", "main")
	put(t, "a", "main\n")
	sh(t, "commit", "-qam", "main")
	if exec.Command("git", "merge", "-q", "other").Run() == nil {
		t.Fatal("there is no conflict")
	}
	r, _, _ := Find(t.Context(), ".")
	if s, err := r.Summary(t.Context()); err != nil || !s.Dirty || s.Added == 0 {
		t.Errorf("in conflict there is %+v, %v", s, err)
	}
	sh(t, "merge", "--abort")
	tree := t.TempDir() + "/tree"
	sh(t, "worktree", "add", "-q", tree, "other")
	put(t, "a", "x\n")
	t.Chdir(tree)
	want("another worktree", Summary{})
}
