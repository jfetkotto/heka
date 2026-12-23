package editor

import (
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// repository is project in a git repository with one commit, which has the files.
// Nothing of the user's settings has a say in it.
func repository(t *testing.T, files ...string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("there is no git")
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "Ann", "GIT_AUTHOR_EMAIL": "ann@example.com",
		"GIT_COMMITTER_NAME": "Ann", "GIT_COMMITTER_EMAIL": "ann@example.com",
		// Or git can still be packing objects when the directory is deleted.
		"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "maintenance.auto", "GIT_CONFIG_VALUE_0": "false",
	} {
		t.Setenv(k, v)
	}
	project(t, files...)
	runGit(t, "init", "-q", "-b", "main")
	runGit(t, "add", ".")
	runGit(t, "commit", "-q", "--allow-empty", "-m", "first")
}

func runGit(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// runGitFails is runGit for what is not to work.
func runGitFails(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", args...).CombinedOutput(); err == nil {
		t.Fatalf("git %v works\n%s", args, out)
	}
}

func gitTest(t *testing.T, name string) *Editor {
	t.Helper()
	e := newTest(t, "#[|]#")
	e.options.Git = true
	e.Resize(60, 30)
	if err := e.Open(name); err != nil {
		t.Fatal(err)
	}
	e.settle()
	compared(t, e)
	return e
}

// compared waits until what is known of git is of the text as it is.
func compared(t *testing.T, e *Editor) {
	t.Helper()
	until(t, e, "compared", func() bool {
		g := &e.view.doc.git
		return !g.busy && !g.stale && (g.file == nil || g.version == e.view.doc.version)
	})
}

// bars returns what the gutter has for each line: + for lines that are added, ~ for
// those that are changed and _ before what is gone, or p, c and d if it is staged.
func bars(e *Editor) string {
	var sb strings.Builder
	for line := range lastLine(e.view.doc.text) + 1 {
		c, ok := e.view.doc.GitChange(line, line)
		switch {
		case !ok:
			sb.WriteByte('.')
		case c.Staged:
			sb.WriteByte(" pcd"[c.Kind])
		default:
			sb.WriteByte(" +~_"[c.Kind])
		}
	}
	return sb.String()
}

func wantBars(t *testing.T, e *Editor, want string) {
	t.Helper()
	compared(t, e)
	if got := bars(e); got != want {
		t.Errorf("the gutter has %s, want %s for %q", got, want, e.view.doc.text.String())
	}
}

func TestGitGutter(t *testing.T) {
	repository(t, "a=1\n2\n3\n4\n5\n6\n", "new=x")
	e := gitTest(t, "a")
	wantBars(t, e, "......")
	if b := e.view.doc.Branch(); b != "main" {
		t.Errorf("it is on %q", b)
	}
	feed(t, e, "2Grx")
	wantBars(t, e, ".~....")
	feed(t, e, "4Gxd")
	wantBars(t, e, ".~_..")
	feed(t, e, "geonew<esc>")
	wantBars(t, e, ".~_..+")
	feed(t, e, "ggxd")
	wantBars(t, e, "~_..+")
	feed(t, e, "uuuu")
	wantBars(t, e, "......")
	feed(t, e, "ggxd")
	wantBars(t, e, "_....") // with no line before it
	feed(t, e, "u")

	// What is found moves at once, and what is typed in it belongs to it.
	feed(t, e, "3Grx")
	wantBars(t, e, "..~...")
	feed(t, e, "ggOnew<esc>")
	if got := bars(e); got != "...~..." {
		t.Errorf("until it is compared again it is %s", got)
	}
	wantBars(t, e, "+..~...")

	// Something else stages it, and then commits.
	feed(t, e, ":w<ret>")
	runGit(t, "add", "a")
	e.Focus()
	wantBars(t, e, "p..c...")
	feed(t, e, "ggJ") // on top of that
	wantBars(t, e, "~.c...")
	feed(t, e, "u")
	runGit(t, "commit", "-qm", "x")
	until(t, e, "seen by itself", func() bool { return bars(e) == "......." && !e.view.doc.git.busy })

	// A file that git does not have, and none at all.
	feed(t, e, ":open b<ret>ix<esc>:w<ret>")
	wantBars(t, e, ".")
	feed(t, e, "]g")
	wantStatus(t, e, "there is no other change")
	if err := e.Open(t.TempDir() + "/x"); err != nil {
		t.Fatal(err)
	}
	e.settle()
	compared(t, e)
	feed(t, e, "]g")
	wantError(t, e, "not in a git repository")
	if b := e.view.doc.Branch(); b != "" {
		t.Errorf("it is on %q", b)
	}
}

func TestGotoAndResetHunk(t *testing.T) {
	const in = "1\n2\n3\n4\n5\n6\n7\n8"
	repository(t, "a="+in)
	e := gitTest(t, "a")
	feed(t, e, "2Grx4Gxd6Goa<ret>b<esc>gerz") // changes 2, deletes 4, adds two, changes the last
	const now = "1\nx\n3\n5\n6\n7\na\nb\nz"
	wantDoc(t, e, now)
	wantBars(t, e, ".~_...~~~")
	feed(t, e, "gg]g")
	wantAt(t, e, "a:2:1")
	feed(t, e, "]g")
	wantAt(t, e, "a:3:1")
	feed(t, e, "]g]g")
	wantStatus(t, e, "there is no other change")
	wantAt(t, e, "a:7:1")
	feed(t, e, "2[g")
	wantAt(t, e, "a:2:1")

	feed(t, e, " gr")
	wantDoc(t, e, strings.Replace(now, "x", "2", 1))
	feed(t, e, " gr")
	wantError(t, e, "no change here")
	feed(t, e, "3G gr")
	wantDoc(t, e, "1\n2\n3\n4\n5\n6\n7\na\nb\nz")
	feed(t, e, "ge gr")
	wantDoc(t, e, in) // without an end, as it was
	wantBars(t, e, "........")
	feed(t, e, "uuu")
	wantDoc(t, e, now)
	feed(t, e, "% gr") // all that is selected
	wantDoc(t, e, in)
}

// Text that is typed while git is asked counts too.
// git add would give a file the line ends that git has, so it is no change to have others.
func TestGitOtherLineEnds(t *testing.T) {
	for _, x := range []struct{ autocrlf, disk, other string }{{"input", "\r\n", "\n"}, {"true", "\n", "\r\n"}} {
		t.Run(x.autocrlf, func(t *testing.T) {
			repository(t, "x=1\n")
			runGit(t, "config", "core.autocrlf", x.autocrlf)
			as := func(s string) string { return strings.ReplaceAll(s, "\n", x.disk) }
			writeTestFile(t, "a", as("1\n2\n3\n4\n5\n"), 0o644)
			runGit(t, "add", ".")
			runGit(t, "commit", "-qm", "y")
			e := gitTest(t, "a")
			e.Resize(100, 40)
			wantBars(t, e, ".....")
			feed(t, e, " gd")
			until(t, e, "compared", func() bool { return e.status != "" })
			wantStatus(t, e, "nothing has changed since the last commit")

			writeTestFile(t, "a", as("1\nx\n3\ny\n")+"5"+x.other, 0o644)
			e = gitTest(t, "a")
			e.Resize(100, 40)
			wantBars(t, e, ".~.~.")
			feed(t, e, " gg")
			wantListed(t, e, ">a:2 +1 -1", "a:4 +1 -1")
			feed(t, e, "<esc>4ggv gs")
			until(t, e, "staged", func() bool { return e.status != "" })
			wantBars(t, e, ".~.c.")
			if got := runGit(t, "show", ":a"); got != "1\n2\n3\ny\n5\n" {
				t.Errorf("git has %q", got)
			}
			feed(t, e, "gg gd")
			until(t, e, "compared", func() bool { return e.view.compared != nil })
			if got := e.view.compared.cols[0].hunks; len(got) != 2 {
				t.Errorf("there are %v", got)
			}
			feed(t, e, "2gg gf")
			wantDoc(t, e, as("1\n2\n3\ny\n")+"5"+x.other)
			feed(t, e, "u gd2gg gr")
			wantDoc(t, e, as("1\n2\n3\ny\n")+"5"+x.other)
			wantBars(t, e, "...c.")
			feed(t, e, ":diff HEAD<ret>")
			until(t, e, "compared", func() bool { return e.view.compared != nil })
			if got := e.view.compared.cols[0].hunks; len(got) != 1 {
				t.Errorf("since HEAD there are %v", got)
			}
		})
	}
}

// A file can be open by a name in another case than git has it.
func TestGitOtherCase(t *testing.T) {
	repository(t, "README=1\n2\n3\n")
	if _, err := os.Stat("readme"); err != nil {
		t.Skip("names differ by case here")
	}
	writeTestFile(t, "README", "1\nx\n3\n", 0o644)
	e := gitTest(t, "readme")
	e.Resize(100, 40)
	wantBars(t, e, ".~.")
	feed(t, e, "rz gg") // which is not written yet
	wantListed(t, e, ">README:1 +2 -2")
	feed(t, e, "<ret>")
	if len(e.docs) != 1 || e.view.doc.Name() != "readme" {
		t.Errorf("there are %d open, and %s is in view", len(e.docs), e.view.doc.Name())
	}
	feed(t, e, "u gg<A-s>")
	wantListed(t, e, ">README:2 staged  +1 -1")
	if got := runGit(t, "status", "--porcelain"); got != "M  README\n" {
		t.Errorf("git has %q", got)
	}
}

func TestGitWhileTyping(t *testing.T) {
	repository(t, "a=1\n2\n3\n")
	e := gitTest(t, "a")
	feed(t, e, "2Gix")
	for enough := time.After(3 * gitDelay); enough != nil; {
		select {
		case m := <-e.Messages():
			feed(t, e, "y")
			e.Handle(m)
		case <-enough:
			enough = nil
		}
	}
	wantBars(t, e, ".~.")
}

// Git is asked about a file before any key, and what asks it anew need not wait for that.
func TestGitAtOnce(t *testing.T) {
	repository(t, "a=1\n2\n")
	writeTestFile(t, "a", "x\n2\n", 0o644)
	e := openTest(t, "a")
	e.options.Git = true
	e.Resize(100, 20)
	until(t, e, "asked", func() bool { return e.view.doc.git.file != nil })

	e = openTest(t, "a")
	e.options.Git = true
	feed(t, e, " gd")
	until(t, e, "compared", func() bool { return e.view.compared != nil || e.statusErr })
	if e.view.compared == nil {
		t.Error(e.status)
	}
}

// A repository is only looked at while something of it is open.
func TestForgetGit(t *testing.T) {
	repository(t, "a=1\n")
	e := gitTest(t, "a")
	compared(t, e)
	first := e.view.doc.git.file.Repo.Root
	repository(t, "b=1\n")
	if err := e.Open("b"); err != nil {
		t.Fatal(err)
	}
	compared(t, e)
	until(t, e, "summed up", func() bool { return len(e.branches) == 2 })
	watched := func() []string {
		e.gitWatcher.mu.Lock()
		defer e.gitWatcher.mu.Unlock()
		return slices.Collect(maps.Keys(e.gitWatcher.repos))
	}
	if got := watched(); len(got) != 2 {
		t.Fatalf("it looks at %q", got)
	}
	second := e.view.doc.git.file.Repo.Root
	feed(t, e, ":bn<ret>:bc<ret>")
	if e.view.doc.path == "" || first == second {
		t.Fatal("nothing is left to look at")
	}
	if got := watched(); !slices.Equal(got, []string{second}) || len(e.branches) != 1 {
		t.Errorf("it looks at %q, and knows of %d", got, len(e.branches))
	}
}
