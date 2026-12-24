package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repository makes one that nothing of the user's settings has a say in, and goes to it.
func repository(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("there is no git")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "Ann", "GIT_AUTHOR_EMAIL": "ann@example.com",
		"GIT_COMMITTER_NAME": "Ann", "GIT_COMMITTER_EMAIL": "ann@example.com",
		// Or git can still be packing objects when the directory is deleted.
		"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "maintenance.auto", "GIT_CONFIG_VALUE_0": "false",
	} {
		t.Setenv(k, v)
	}
	t.Chdir(dir)
	sh(t, "init", "-q", "-b", "main")
	return dir
}

func sh(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func put(t *testing.T, name, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, name string) *File {
	t.Helper()
	path, err := filepath.Abs(name)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Read(t.Context(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestRead(t *testing.T) {
	dir := repository(t)
	put(t, "in here/a [1].txt", "one\n")
	const name = "in here/a [1].txt"
	if f := read(t, name); f.Index.Exists() || f.Head.Exists() || f.Path != name || f.Repo.Root != dir || f.Repo.Branch(t.Context()) != "main" {
		t.Errorf("before it is added there is %+v", f)
	}
	sh(t, "add", ".")
	if f := read(t, name); f.Index.Text != "one\n" || f.Head.Exists() {
		t.Errorf("before the first commit there is %+v", f)
	}
	sh(t, "commit", "-qm", "x")
	put(t, name, "two\n")
	sh(t, "add", ".")
	if f := read(t, name); f.Index.Text != "two\n" || f.Head.Text != "one\n" || f.Head.Mode != "100644" {
		t.Errorf("with one staged there is %+v", f)
	}
	sh(t, "checkout", "-q", "--detach")
	if f := read(t, name); len(f.Repo.Branch(t.Context())) < 4 {
		t.Errorf("without a branch it is on %q", f.Repo.Branch(t.Context()))
	}

	// Another checkout, and a file that is reached by a link.
	sh(t, "worktree", "add", "-q", "-b", "other", "../"+filepath.Base(dir)+"-w")
	w := dir + "-w"
	t.Cleanup(func() { os.RemoveAll(w) })
	if f := read(t, filepath.Join(w, name)); f.Repo.Root != w || f.Repo.Branch(t.Context()) != "other" || f.Head.Text != "one\n" {
		t.Errorf("in a worktree there is %+v", f)
	}
	if err := os.Symlink(name, "link"); err != nil {
		t.Fatal(err)
	}
	if f := read(t, "link"); f.Path != name {
		t.Errorf("the link leads to %s", f.Path)
	}

	if _, err := Read(t.Context(), filepath.Join(t.TempDir(), "x"), nil); !errors.Is(err, ErrNone) {
		t.Errorf("outside it gives %v", err)
	}
	if _, err := Read(t.Context(), filepath.Join(dir, ".git", "HEAD"), nil); !errors.Is(err, ErrNone) {
		t.Errorf("in .git it gives %v", err)
	}
}

// What git has is compared with the file as it is on disk.
// Most disks of macOS take readme for README, and é in two parts for é in one. It is the file that
// the index has then, and not another one.
func TestOtherNames(t *testing.T) {
	repository(t)
	if err := os.MkdirAll("Dir/readme.d", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Dir/README", "Dir/readme.d/x", "Dir/e\u0301", "[a]"} {
		put(t, name, "1\n")
	}
	sh(t, "add", ".")
	sh(t, "commit", "-qm", "x")
	put(t, "[A] new", "1\n")
	before := sh(t, "ls-files")
	accent := "Dir/\u00e9"
	if _, err := os.Stat(accent); err != nil {
		accent = "Dir/e\u0301" // git leaves it as it is where the disk tells the two apart
	}
	for name, want := range map[string]string{"dir/readme": "Dir/README", "DIR/README": "Dir/README", "dir/README.D/X": "Dir/readme.d/x",
		"Dir/\u00e9": accent, "Dir/e\u0301": accent, "[A]": "[a]", "[a] NEW": "[a] NEW"} {
		if _, err := os.Stat(name); err != nil {
			t.Logf("%q is another file here", name)
			continue
		}
		f := read(t, name)
		if f.Path != want && !strings.HasSuffix(want, "NEW") || f.Index.Exists() != !strings.HasSuffix(want, "NEW") || f.Head.Exists() != f.Index.Exists() {
			t.Errorf("%q is %q in the index, want %q: %+v", name, f.Path, want, f.Index)
		}
		if !f.Index.Exists() {
			continue
		}
		if err := f.Stage(t.Context(), "2\n"); err != nil {
			t.Error(err)
		}
		if got := sh(t, "ls-files"); got != before {
			t.Errorf("with %q staged the index has\n%s", name, got)
		}
	}
}

// A name can have a line end in it, and git has no NUL after each of those that it gives.
func TestNamesWithLineEnds(t *testing.T) {
	top := repository(t)
	root := filepath.Join(top, "a\nb")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	sh(t, "init", "-q", "-b", "main")
	put(t, "c\nd/was\nx", "1\n2\n3\n")
	sh(t, "add", ".")
	sh(t, "commit", "-qm", "one")
	sh(t, "mv", "c\nd/was\nx", "c\nd/is\nx")
	sh(t, "commit", "-qm", "two")
	put(t, "c\nd/is\nx", "1\n2\n3\n4\n")

	f := read(t, "c\nd/is\nx")
	if want := (Repo{Root: root, Dir: root + "/.git", Common: root + "/.git"}); f.Repo.Root != want.Root || f.Repo.Dir != want.Dir || f.Repo.Common != want.Common {
		t.Errorf("the repository is %q, %q and %q", f.Repo.Root, f.Repo.Dir, f.Repo.Common)
	}
	if f.Path != "c\nd/is\nx" || f.Head.Text != "1\n2\n3\n" {
		t.Errorf("it is %q with %q", f.Path, f.Head.Text)
	}
	h, err := f.History(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Commits) != 2 {
		t.Errorf("its history has %d commits, want 2", len(h.Commits))
	}
	if f := read(t, "../a\nb/c\nd/is\nx"); f.Repo.Root != root {
		t.Errorf("by another path the repository is %q", f.Repo.Root)
	}
	put(t, "at top", "")
	if f := read(t, "at top"); f.Path != "at top" {
		t.Errorf("at the top the path is %q", f.Path)
	}
}

func TestReadLineEndings(t *testing.T) {
	repository(t)
	sh(t, "config", "core.autocrlf", "true")
	put(t, "a.txt", "one\r\ntwo\r\n")
	sh(t, "add", "a.txt")
	if f := read(t, "a.txt"); f.Index.Text != "one\r\ntwo\r\n" {
		t.Errorf("it is %q", f.Index.Text)
	}
}

func TestReadConflict(t *testing.T) {
	repository(t)
	put(t, "a", "one\n")
	sh(t, "add", ".")
	sh(t, "commit", "-qm", "x")
	sh(t, "checkout", "-qb", "other")
	put(t, "a", "two\n")
	sh(t, "commit", "-qam", "y")
	sh(t, "checkout", "-q", "main")
	put(t, "a", "three\n")
	sh(t, "commit", "-qam", "z")
	_ = exec.Command("git", "merge", "other").Run() // which fails
	if f := read(t, "a"); !f.Conflict || f.Head.Text != "three\n" {
		t.Errorf("there is %+v", f)
	}
}

func TestStamp(t *testing.T) {
	for _, format := range []string{"files", "reftable"} {
		t.Run(format, func(t *testing.T) {
			t.Setenv("GIT_DEFAULT_REF_FORMAT", format)
			repository(t)
			if out, err := exec.Command("git", "rev-parse", "--show-ref-format").Output(); err != nil || string(out) != format+"\n" {
				t.Skipf("this git has %q, %v", out, err)
			}
			put(t, "a", "one\n")
			sh(t, "add", "a")
			sh(t, "commit", "-qm", "x")
			tree := filepath.Join(t.TempDir(), "tree")
			sh(t, "worktree", "add", "-q", tree)
			for name, dir := range map[string]string{"main": ".", "side": tree} {
				t.Chdir(dir)
				r := read(t, "a").Repo
				last := r.Stamp()
				for _, do := range []string{"checkout -qb new-" + name, "commit -q --allow-empty -m y", "reset -q --soft HEAD~1", "branch -m newer-" + name} {
					sh(t, strings.Fields(do)...)
					if s := r.Stamp(); s == last {
						t.Errorf("in %s %s does not change it", name, do)
					} else {
						last = s
					}
				}
				put(t, "a", "two\n")
				sh(t, "add", "a")
				if s := r.Stamp(); s == last {
					t.Error("what is staged does not change it")
				} else {
					last = s
				}
				read(t, "a")
				if r.Stamp() != last {
					t.Error("looking changes it")
				}
			}
		})
	}
}
