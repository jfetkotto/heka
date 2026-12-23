package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// merging is a repository with a merge that stopped. Each file has what both came from,
// ours and theirs, and "" for what is not there.
func merging(t *testing.T, files map[string][3]string) {
	t.Helper()
	repository(t)
	commit := func(i int) {
		for name, s := range files {
			if s[i] == "" {
				os.Remove(name)
			} else {
				put(t, name, s[i])
			}
		}
		sh(t, "add", "-A")
		sh(t, "commit", "-q", "--allow-empty", "-m", "x")
	}
	commit(0)
	sh(t, "checkout", "-qb", "other")
	commit(2)
	sh(t, "checkout", "-q", "-")
	commit(1)
	if out, err := exec.Command("git", "merge", "other").CombinedOutput(); err == nil {
		t.Fatalf("there is no conflict: %s", out)
	}
}

func TestSides(t *testing.T) {
	merging(t, map[string][3]string{"both": {"1\n", "2\n", "3\n"}, "new": {"", "2\n", "3\n"}, "gone": {"1\n", "2\n", ""}, "lost": {"1\n", "", "3\n"}})
	files, err := read(t, "both").Repo.Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]*File{}
	for _, f := range files {
		status[f.Path] = f
	}
	for name, want := range map[string]struct {
		texts    string
		oneSided bool
	}{"both": {"1 2 3", false}, "new": {" 2 3", false}, "gone": {"1 2 ", true}, "lost": {"1  3", true}} {
		for how, f := range map[string]*File{"status": status[name], "ls-files": read(t, name)} {
			s, err := f.Sides(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.ReplaceAll(s.Base.Text+" "+s.Ours.Text+" "+s.Theirs.Text, "\n", ""); got != want.texts || f.OneSided() != want.oneSided || !f.Conflict {
				t.Errorf("%s from %s has %q, one-sided: %v", name, how, got, f.OneSided())
			}
		}
	}
	if d := read(t, "both").Repo.Doing(); d != "merge" {
		t.Errorf("it is doing %q", d)
	}
	for _, x := range []struct {
		name   string
		theirs bool
		want   string
	}{{"gone", true, ""}, {"lost", true, "3\n"}, {"both", false, "2\n"}} {
		if err := status[x.name].SolveWith(t.Context(), x.theirs); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(x.name); string(got) != x.want {
			t.Errorf("%s has %q", x.name, got)
		}
	}
	if left, err := status["new"].Repo.Conflicted(t.Context()); err != nil || !left {
		t.Errorf("there are none left: %v", err)
	}
	if err := read(t, "new").Solve(t.Context(), "23\n"); err != nil {
		t.Fatal(err)
	}
	if left, err := status["new"].Repo.Conflicted(t.Context()); err != nil || left {
		t.Errorf("there are some left: %v", err)
	}
	if got := sh(t, "show", ":new"); got != "23\n" {
		t.Errorf("git has %q", got)
	}

	// By now git has something else than was looked at.
	put(t, "gone", "solved\n")
	sh(t, "add", "gone")
	if err := status["gone"].SolveWith(t.Context(), true); err == nil || err.Error() != "the conflict in gone was solved meanwhile" {
		t.Errorf("for one that is solved it says %v", err)
	}
	sh(t, "rm", "-q", "--cached", "lost")
	put(t, "lost", "4\n")
	id := strings.TrimSpace(sh(t, "hash-object", "-w", "lost"))
	cmd := exec.Command("git", "update-index", "--index-info")
	cmd.Stdin = strings.NewReader("100644 " + id + " 3\tlost\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := status["lost"].SolveWith(t.Context(), false); err == nil || err.Error() != "there is another conflict in lost by now" {
		t.Errorf("for one with another side it says %v", err)
	}
	for name, want := range map[string]string{"gone": "solved\n", "lost": "4\n"} {
		if got, _ := os.ReadFile(name); string(got) != want {
			t.Errorf("%s has %q", name, got)
		}
	}
}

// If one side makes a file one to run, the solved one is as well.
func TestMarkSize(t *testing.T) {
	repository(t)
	put(t, ".gitattributes", "ten conflict-marker-size=10\nset conflict-marker-size\nunset -conflict-marker-size\nodd conflict-marker-size=x\nless conflict-marker-size=-3\nsub/* conflict-marker-size=32\n")
	for name, want := range map[string]int{"ten": 10, "set": 0, "unset": 0, "odd": 0, "less": 0, "other": 0, "sub/a b": 32} {
		put(t, name, "a\n")
		f, err := At(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.MarkSize(t.Context()); got != want {
			t.Errorf("%s has marks of %d, want %d", name, got, want)
		}
	}
}

func TestSolveMode(t *testing.T) {
	for _, c := range []struct{ base, ours, theirs, want string }{
		{"a", "a", "x", "x"}, {"a", "x", "a", "x"}, {"x", "a", "x", "a"}, {"", "x", "x", "x"}, {"a", "a", "a", "a"},
	} {
		e := func(m string) Entry {
			if m == "" {
				return Entry{}
			}
			return Entry{Mode: m, ID: "1"}
		}
		if got := (Sides{e(c.base), e(c.ours), e(c.theirs)}).mode(); got != c.want {
			t.Errorf("%v: %s", c, got)
		}
	}
}

// In a worktree git keeps what it is doing elsewhere than in .git.
func TestDoingInWorktree(t *testing.T) {
	merging(t, map[string][3]string{"a": {"1\n", "2\n", "3\n"}})
	sh(t, "merge", "--abort")
	if d := read(t, "a").Repo.Doing(); d != "" {
		t.Errorf("it is doing %q", d)
	}
	dir := filepath.Join(t.TempDir(), "w")
	sh(t, "worktree", "add", "-q", "--detach", dir)
	t.Chdir(dir)
	for _, c := range [][]string{{"cherry-pick", "other"}, {"rebase", "other"}} {
		if out, err := exec.Command("git", c...).CombinedOutput(); err == nil {
			t.Fatalf("%s works: %s", c, out)
		}
		if d := read(t, "a").Repo.Doing(); d != c[0] {
			t.Errorf("it is doing %q, want %s", d, c[0])
		}
		sh(t, c[0], "--abort")
	}
}
