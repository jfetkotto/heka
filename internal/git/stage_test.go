package git

import (
	"errors"
	"os"
	"os/exec"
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

// What is staged is what git add makes of the file, also where the index has line ends that
// the settings would not give it now.
func TestStageLikeAdd(t *testing.T) {
	texts := map[string]string{"lf": "1\n2\n3\n", "crlf": "1\r\n2\r\n3\r\n", "mixed": "1\r\n2\n3\r\n"}
	repository(t)
	index := func(id string) { sh(t, "update-index", "--add", "--cacheinfo", "100644,"+id+",a") }
	staged := func() string { return sh(t, "cat-file", "blob", ":a") }
	for _, c := range []struct{ attr, autocrlf, was, now string }{
		{"text=auto", "false", "crlf", "crlf"},
		{"text=auto", "false", "crlf", "mixed"},
		{"text=auto", "false", "mixed", "crlf"},
		{"text=auto", "false", "lf", "crlf"},
		{"text=auto eol=lf", "false", "crlf", "crlf"},
		{"", "true", "crlf", "crlf"},
		{"", "input", "crlf", "crlf"},
		{"", "input", "lf", "crlf"},
		{"", "false", "crlf", "crlf"},
		{"text", "false", "crlf", "crlf"},
		{"-text", "true", "lf", "crlf"},
		{"text=auto filter=none", "false", "crlf", "crlf"},
	} {
		put(t, ".gitattributes", "a "+c.attr+"\n")
		sh(t, "config", "core.autocrlf", c.autocrlf)
		put(t, "a", texts[c.was])
		was := strings.TrimSpace(sh(t, "hash-object", "-w", "--no-filters", "a"))
		index(was)
		text := strings.Replace(texts[c.now], "2", "x", 1)
		put(t, "a", text)
		sh(t, "add", "a")
		want := staged()
		index(was)
		stage(t, "a", text)
		if got := staged(); got != want {
			t.Errorf("with %+v staged is %q, want %q", c, got, want)
		}
	}

	// The line ends alone cannot be left out of what a filter does.
	put(t, ".gitattributes", "a text=auto ident\n")
	put(t, "a", "1\r\n$Id$\r\n")
	was := strings.TrimSpace(sh(t, "hash-object", "-w", "--no-filters", "a"))
	index(was)
	err := read(t, "a").Stage(t.Context(), "1\r\n$Id: 1 $\r\n")
	if err == nil || !strings.Contains(err.Error(), "goes through a filter") || staged() != "1\r\n$Id$\r\n" {
		t.Errorf("with a filter it says %v, and staged is %q", err, staged())
	}
}

// Another repository in this one is staged as the commit that it is at.
func TestStageRepository(t *testing.T) {
	repository(t)
	put(t, "sub/s", "1\n")
	put(t, "bare/s", "1\n")
	for _, name := range []string{"sub", "bare"} {
		sh(t, "-C", name, "init", "-q")
	}
	sh(t, "-C", "sub", "add", ".")
	sh(t, "-C", "sub", "commit", "-q", "-m", "x")
	repo, _, err := Find(t.Context(), ".")
	if err != nil {
		t.Fatal(err)
	}
	files, err := repo.Status(t.Context())
	if err != nil || len(files) != 2 {
		t.Fatalf("git has %v, %v", files, err)
	}
	if err := files[0].Add(t.Context()); err == nil || !strings.Contains(err.Error(), "bare") {
		t.Errorf("without a commit there is nothing to stage, and the error is %v", err)
	}
	if err := files[1].Add(t.Context()); err != nil {
		t.Error(err)
	}
	id := sh(t, "-C", "sub", "rev-parse", "HEAD")
	if got := sh(t, "ls-files", "-s"); got != "160000 "+strings.TrimSpace(id)+" 0\tsub\n" {
		t.Errorf("staged is %q", got)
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

// What git begins a message with is there, and not what it says to the user in it.
func TestDraftBegun(t *testing.T) {
	for _, c := range []struct{ mark, args, want string }{
		{"", "merge other", "Merge branch 'other'"},
		{"", "merge --squash other", "Squashed commit of the following:"},
		{";", "merge other", "Merge branch 'other'"},
		{"auto", "merge other", "Merge branch 'other'"},
	} {
		merging(t, map[string][3]string{"a": {"1\n", "2\n", "3\n"}})
		sh(t, "merge", "--abort")
		if c.mark != "" {
			sh(t, "config", "core.commentChar", c.mark)
		}
		if out, err := exec.Command("git", strings.Fields(c.args)...).CombinedOutput(); err == nil {
			t.Fatalf("there is no conflict: %s", out)
		}
		put(t, "a", "4\n")
		sh(t, "add", "a")
		d, err := read(t, "a").Repo.Draft(t.Context())
		if err != nil || !strings.HasPrefix(d.Message, c.want) || strings.Contains(d.Message, "Conflicts") {
			t.Errorf("git %s begins with %q, %v (comments with %q)", c.args, d.Message, err, c.mark)
		}
	}
}

func TestNoGit(t *testing.T) {
	dir := repository(t)
	t.Setenv("PATH", t.TempDir())
	if _, err := Read(t.Context(), dir+"/a", nil); err == nil {
		t.Errorf("without git it says %v", err)
	}
}
