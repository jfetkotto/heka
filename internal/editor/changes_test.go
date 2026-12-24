package editor

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// changesShown returns the rows of the picker of changes, after it has all of them.
func changesShown(t *testing.T, e *Editor) string {
	t.Helper()
	until(t, e, "listed", func() bool { return e.picker == nil || !e.picker.loading && len(e.picker.changes.queued) == 0 })
	if e.picker == nil {
		msg, _ := e.Status()
		return "closed: " + msg
	}
	var out []string
	rows, chosen := e.picker.Rows()
	for i, r := range rows {
		s := r.Item + " " + r.Detail
		if i == chosen {
			s = ">" + s
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

func wantListed(t *testing.T, e *Editor, want ...string) {
	t.Helper()
	if got := changesShown(t, e); got != strings.Join(want, "\n") {
		t.Errorf("there is\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

func TestChanges(t *testing.T) {
	repository(t, "a=1\n2\n3\n4\n5\n6\n", "b=1\n2\n", "gone=x\ny\n", "dir/c=1\n", "same=1\n")
	if err := os.Remove("gone"); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, "b", "1\nx\n", 0o644)
	writeTestFile(t, "new one", "1\n2\n", 0o644)
	writeTestFile(t, "bin", "a\x00b", 0o644)
	e := gitTest(t, "a")
	e.Resize(120, 40)
	feed(t, e, "2Grx5Gxd ") // which is not written
	feed(t, e, "gg")
	wantListed(t, e, ">a:2 +1 -1", "a:4 +0 -1", "b:2 +1 -1", "bin new", "gone deleted", "new one new")
	if lines, ok := e.picker.Diff(); !ok || showDiff(lines) != " 1\n-2\n+x\n 3\n 4\n 5\n" {
		t.Errorf("it shows %q", showDiff(lines))
	}
	feed(t, e, "<down><A-s>")
	wantListed(t, e, "a:4 staged  +0 -1", "a:2 +1 -1", ">b:2 +1 -1", "bin new", "gone deleted", "new one new")
	wantIndex(t, "a", "1\n2\n3\n4\n6\n")
	// Those that are typed while it is being done are for what is chosen then.
	feed(t, e, "<A-s><A-s><A-s>")
	wantListed(t, e, "a:4 staged  +0 -1", "b:2 staged  +1 -1", "bin staged  new", "gone staged  deleted", "a:2 +1 -1", ">new one new")
	feed(t, e, "<A-u>")
	wantStatus(t, e, "not staged")
	feed(t, e, "<up><up><A-s>")
	wantStatus(t, e, "staged already")
	feed(t, e, "<A-u>") // gone
	wantListed(t, e, "a:4 staged  +0 -1", "b:2 staged  +1 -1", ">bin staged  new", "a:2 +1 -1", "gone deleted", "new one new")
	feed(t, e, "<A-u><A-u><A-u>")
	wantListed(t, e, ">a:2 +1 -1", "a:4 +0 -1", "b:2 +1 -1", "bin new", "gone deleted", "new one new")
	if got := runGit(t, "diff", "--cached"); got != "" {
		t.Errorf("there still is staged\n%s", got)
	}
	feed(t, e, "<A-S>") // all of a file, as it is here
	wantListed(t, e, "a:2 staged  +1 -1", "a:4 staged  +0 -1", ">b:2 +1 -1", "bin new", "gone deleted", "new one new")
	wantIndex(t, "a", "1\nx\n3\n4\n6\n")
	feed(t, e, "<up><A-U>")
	wantListed(t, e, ">a:2 +1 -1", "a:4 +0 -1", "b:2 +1 -1", "bin new", "gone deleted", "new one new")

	feed(t, e, "b:<ret>")
	wantAt(t, e, "b:2:1")
	feed(t, e, " gg")
	changesShown(t, e)
	feed(t, e, "gone<ret>")
	wantError(t, e, "gone is not there any more")
}

// Whether a file can be run is not in its lines, but git keeps it as well.
func TestChangesOfMode(t *testing.T) {
	repository(t, "a=1\n2\n", "b=1\n")
	writeTestFile(t, "a", "1\nx\n", 0o755)
	writeTestFile(t, "b", "1\n", 0o755)
	e := gitTest(t, "a")
	e.Resize(100, 40)
	index := func(want string) {
		t.Helper()
		if got := strings.Join(strings.Fields(runGit(t, "status", "--porcelain")+runGit(t, "ls-files", "--format=%(objectmode)")), " "); got != want {
			t.Errorf("git has %q, want %q", got, want)
		}
	}
	feed(t, e, " gg")
	wantListed(t, e, ">a:2 +1 -1", "a now executable", "b now executable")
	feed(t, e, "<down><A-s>")
	wantListed(t, e, "a staged  now executable", "a:2 +1 -1", ">b now executable")
	index("MM a M b 100755 100644")
	feed(t, e, "<up><up><A-u>")
	wantListed(t, e, ">a:2 +1 -1", "a now executable", "b now executable")
	index("M a M b 100644 100644")
	feed(t, e, "<A-S>")
	wantListed(t, e, "a:2 staged  +1 -1", "a staged  now executable", ">b now executable")
	index("M a M b 100755 100644")
	feed(t, e, "<A-s>")
	wantListed(t, e, ">a:2 staged  +1 -1", "a staged  now executable", "b staged  now executable")
	index("M a M b 100755 100755")
	if err := os.Chmod("a", 0o644); err != nil {
		t.Fatal(err)
	}
	feed(t, e, "<esc> gg")
	wantListed(t, e, ">a:2 staged  +1 -1", "a staged  now executable", "b staged  now executable", "a no longer executable")
	feed(t, e, "<A-U>")
	wantListed(t, e, ">b staged  now executable", "a:2 +1 -1")

	// Where git is told not to look at it there is nothing to say of it.
	runGit(t, "config", "core.fileMode", "false")
	if err := os.Chmod("a", 0o755); err != nil {
		t.Fatal(err)
	}
	feed(t, e, "<esc> gg")
	wantListed(t, e, ">b staged  now executable", "a:2 +1 -1")
	feed(t, e, "<down><A-S>")
	wantListed(t, e, ">a:2 staged  +1 -1", "b staged  now executable")
	index("M a M b 100644 100755")
}

func TestNoChanges(t *testing.T) {
	repository(t, "a=1\n")
	e := gitTest(t, "a")
	feed(t, e, " gg")
	wantListed(t, e, "closed: nothing has changed since the last commit")
	feed(t, e, " gc")
	until(t, e, "answered", func() bool { return e.status != "" })
	wantError(t, e, "nothing is staged")
	t.Chdir(t.TempDir())
	feed(t, e, ":new<ret> gg")
	wantListed(t, e, "closed: this is not in a git repository")
}

// What the list shows of a file that is not written is what is in the editor, and that is staged.
func TestStageUnwritten(t *testing.T) {
	repository(t, "a=1\n")
	writeTestFile(t, "new", "1\n", 0o755)
	e := gitTest(t, "new")
	e.Resize(100, 40)
	stage := func(row string) {
		t.Helper()
		feed(t, e, " gg")
		wantListed(t, e, row)
		e.status = ""
		feed(t, e, "<A-s>")
		until(t, e, "staged", func() bool { return e.status != "" })
		wantStatus(t, e, "new staged, but the file itself is not written yet")
		feed(t, e, "<esc>")
	}
	feed(t, e, "ggotwo<esc>")
	stage(">new new")
	wantIndex(t, "new", "1\ntwo\n")
	if got := runGit(t, "ls-files", "-s", "new"); !strings.HasPrefix(got, "100755 ") {
		t.Errorf("it is staged as %s", got)
	}
	wantFile(t, "new", "1\n")

	conflicted(t)
	e = gitTest(t, "a")
	e.Resize(100, 40)
	feed(t, e, "]x gt gg")
	wantListed(t, e, ">a conflicts solved")
	feed(t, e, "<A-s>")
	until(t, e, "staged", func() bool { return e.status != "" && e.status != "no conflicts left: space g s stages the file" })
	wantStatus(t, e, "a staged, but the file itself is not written yet")
	wantIndex(t, "a", "1\ntheirs\n3\n")
}

func writing(t *testing.T, e *Editor) {
	t.Helper()
	until(t, e, "there to write", func() bool { return e.view.doc.commit != nil })
}

func committing(t *testing.T, e *Editor) {
	t.Helper()
	until(t, e, "committed", func() bool { return e.committing == 0 })
}

func TestCommit(t *testing.T) {
	repository(t, "a=1\n2\n3\n4\n", "b=1\n")
	writeTestFile(t, "b", "2\n", 0o644)
	runGit(t, "add", "b")
	e := gitTest(t, "a")
	e.Resize(100, 40)
	feed(t, e, "ggrx4Gry:w<ret>")
	gitKeys(t, e, "gg gs")
	feed(t, e, " gc")
	writing(t, e)
	if s := e.view.doc.text.String(); !strings.HasPrefix(s, "\n"+scissors+"\n") || !strings.Contains(s, "\n+x\n") || strings.Contains(s, "\n+y\n") {
		t.Errorf("the message begins as\n%s", s)
	}
	if e.mode != Insert || len(e.views) != 2 {
		t.Error("it is not there to type in")
	}
	feed(t, e, "#1 subject<ret><ret>body<esc>:q<ret>")
	wantError(t, e, "the message is not written")
	feed(t, e, ":qa<ret>")
	wantError(t, e, "a commit message open")
	feed(t, e, ":wq<ret>")
	committing(t, e)
	wantStatus(t, e, "#1 subject")
	if got := runGit(t, "log", "-1", "--format=%B"); got != "#1 subject\n\nbody\n\n" {
		t.Errorf("the message is %q", got)
	}
	if got := runGit(t, "show", "--format=", "--unified=0", "HEAD"); !strings.Contains(got, "+x") || !strings.Contains(got, "+2") || strings.Contains(got, "+y") {
		t.Errorf("it has\n%s", got)
	}
	wantBars(t, e, "...~")
	if len(e.views) != 1 || len(e.docs) != 1 {
		t.Errorf("there are %d views and %d documents", len(e.views), len(e.docs))
	}

	// Given up, or with nothing in it.
	gitKeys(t, e, "4G gs")
	for _, keys := range []string{"x<esc>:q!<ret>", "<esc>:wq<ret>", "<esc>:q<ret>", "x<esc>:w<ret>:bc!<ret>"} {
		feed(t, e, " gc")
		writing(t, e)
		feed(t, e, keys)
		wantStatus(t, e, "nothing was committed")
		if got := runGit(t, "rev-list", "--count", "HEAD"); got != "2\n" || e.committing > 0 {
			t.Fatalf("after %s there are %s commits", keys, got)
		}
	}
	// Without the line that ends it there is no telling what it is.
	feed(t, e, " gc")
	writing(t, e)
	feed(t, e, "x<esc>2Gxd:wq<ret>")
	wantError(t, e, "the line with >8 is gone")
	feed(t, e, "u:wq<ret>")
	committing(t, e)
	wantStatus(t, e, " x")
}

// The message shows all that is committed, also what the keys right before it stage.
func TestCommitRightAfterStage(t *testing.T) {
	for _, keys := range []string{"5G gs gc", " gg<down><A-s><A-c>", ":git add a<ret> gc"} {
		repository(t, "a=1\n2\n3\n4\n5\n")
		writeTestFile(t, "a", "x\n2\n3\n4\ny\n", 0o644)
		e := gitTest(t, "a")
		e.Resize(100, 40)
		gitKeys(t, e, "gg gs")
		if list, rest, ok := strings.Cut(keys, "<down>"); ok {
			feed(t, e, list)
			wantListed(t, e, ">a:1 staged  +1 -1", "a:5 +1 -1")
			keys = "<down>" + rest
		}
		busy := make(chan struct{})
		e.gitLast = busy
		time.AfterFunc(100*time.Millisecond, func() { close(busy) })
		feed(t, e, keys)
		writing(t, e)
		if s := e.view.doc.text.String(); !strings.Contains(s, "\n+x\n") || !strings.Contains(s, "\n+y\n") {
			t.Errorf("after %s the message begins as\n%s", keys, s)
		}
	}
}

func TestCommitHook(t *testing.T) {
	repository(t, "a=1\n")
	const hook = ".git/hooks/pre-commit"
	if err := os.MkdirAll(".git/hooks", 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, hook, "#!/bin/sh\necho not like this\necho and why >&2\nexit 1\n", 0o755)
	writeTestFile(t, "a", "2\n", 0o644)
	runGit(t, "add", "a")
	runGit(t, "config", "commit.template", ".template")
	writeTestFile(t, ".template", "# say why\nTicket:\n", 0o644)
	e := gitTest(t, "a")
	e.Resize(100, 40)
	feed(t, e, " gc")
	writing(t, e)
	feed(t, e, ":wq<ret>") // no more than the template
	wantStatus(t, e, "nothing was committed")
	feed(t, e, " gc")
	writing(t, e)
	feed(t, e, "geggA 12<esc>:wq<ret>")
	writing(t, e)
	wantError(t, e, "git did not commit: not like this")
	if s := e.view.doc.text.String(); !strings.HasPrefix(s, "Ticket: 12\n"+scissors+"\n# git: not like this\n# git: and why\n") {
		t.Errorf("it goes on with\n%s", s)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	feed(t, e, ":wq<ret>")
	committing(t, e)
	wantStatus(t, e, "Ticket: 12")
}

func TestCommitMerge(t *testing.T) {
	repository(t, "a=1\n2\n3\n", "b=1\n")
	runGit(t, "checkout", "-qb", "other")
	writeTestFile(t, "a", "x\n2\n3\n", 0o644)
	runGit(t, "commit", "-qam", "x")
	runGit(t, "checkout", "-q", "main")
	writeTestFile(t, "a", "y\n2\n3\n", 0o644)
	runGit(t, "commit", "-qam", "y")
	_ = exec.Command("git", "merge", "other").Run()
	e := gitTest(t, "b")
	e.Resize(100, 40)
	feed(t, e, " gg")
	wantListed(t, e, ">a 1 conflict")
	feed(t, e, "<A-s>")
	until(t, e, "refused", func() bool { return e.statusErr })
	wantError(t, e, "there still are conflicts")
	writeTestFile(t, "a", "xy\n2\n3\n", 0o644)
	changesShown(t, e)
	feed(t, e, "<A-s>")
	wantListed(t, e, ">a:1 staged  +1 -1")
	feed(t, e, "<A-c>")
	writing(t, e)
	feed(t, e, ":wq<ret>")
	committing(t, e)
	wantStatus(t, e, "Merge branch 'other'")
}

// A hook can take long, and to open the message then would take the keys of what is being done.
func TestCommitRefusedLater(t *testing.T) {
	repository(t, "a=1\n", "b=1\n")
	if err := os.MkdirAll(".git/hooks", 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, ".git/hooks/pre-commit", "#!/bin/sh\necho not like this\nexit 1\n", 0o755)
	writeTestFile(t, "a", "2\n", 0o644)
	runGit(t, "add", "a")
	e := gitTest(t, "b")
	e.Resize(100, 40)
	feed(t, e, " gc")
	writing(t, e)
	feed(t, e, "message<esc>:wq<ret>iab")
	committing(t, e)
	feed(t, e, "c")
	if d := e.view.doc; d.Name() != "b" || e.mode != Insert || d.text.String() != "abc1\n" {
		t.Errorf("typing goes on in %s with %q", d.Name(), d.text.String())
	}
	wantError(t, e, "git did not commit: not like this: space g c opens the message")
	feed(t, e, "<esc>u:q<ret>")
	wantError(t, e, "git did not commit")
	feed(t, e, " gc")
	writing(t, e)
	if s := e.view.doc.text.String(); !strings.HasPrefix(s, "message\n"+scissors+"\n# git: not like this\n") {
		t.Errorf("it goes on with\n%s", s)
	}
	feed(t, e, ":q!<ret>")
	if m, _ := e.Status(); m != "nothing was committed" {
		t.Errorf("it says %q", m)
	}
	feed(t, e, "l")
	if m, _ := e.Status(); m != "" {
		t.Errorf("it still says %q", m)
	}
}

// What git refused can be committed in a terminal, without the hook. It must not keep heka open.
func TestCommitMadeElsewhere(t *testing.T) {
	for _, c := range []struct {
		name   string
		git    []string
		opens  bool // the message, as it is still wanted
		watch  bool // whether heka finds out by itself
		status string
	}{
		{"asked", []string{"commit", "-q", "--no-verify", "-m", "x"}, false, false, "the commit that git refused has been made elsewhere"},
		{"seen", []string{"commit", "-q", "--no-verify", "-m", "x"}, false, true, "the commit that git refused has been made elsewhere"},
		{"unstaged", []string{"reset", "-q"}, true, false, "git did not commit: not like this"},
	} {
		t.Run(c.name, func(t *testing.T) {
			repository(t, "a=1\n", "b=1\n")
			if err := os.MkdirAll(".git/hooks", 0o755); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, ".git/hooks/pre-commit", "#!/bin/sh\necho not like this\nexit 1\n", 0o755)
			writeTestFile(t, "a", "2\n", 0o644)
			runGit(t, "add", "a")
			e := gitTest(t, "b")
			e.Resize(100, 40)
			feed(t, e, " gc")
			writing(t, e)
			feed(t, e, "message<esc>:wq<ret>l")
			committing(t, e)
			feed(t, e, "l:q<ret>")
			wantError(t, e, "git did not commit: not like this: space g c opens the message")
			runGit(t, c.git...)
			e.status = ""
			if c.watch {
				until(t, e, "seen", func() bool { return e.status != "" })
			} else {
				feed(t, e, " gc")
				until(t, e, "answered", func() bool { return e.status != "" })
			}
			if msg, _ := e.Status(); msg != c.status {
				t.Errorf("it says %q", msg)
			}
			if c.opens {
				if s := e.view.doc.text.String(); !strings.HasPrefix(s, "message\n"+scissors+"\n# git: not like this\n# git: nothing is staged any more\n") {
					t.Errorf("the message is\n%s", s)
				}
				feed(t, e, ":q!<ret>")
			}
			if feed(t, e, ":q<ret>"); !e.quit {
				msg, _ := e.Status()
				t.Errorf("it does not end: %s", msg)
			}
		})
	}
}

// To ask for the message again must not lose what is in it.
func TestCommitAskedAgain(t *testing.T) {
	repository(t, "a=1\n", "b=1\n")
	writeTestFile(t, "a", "2\n", 0o644)
	runGit(t, "add", "a")
	e := gitTest(t, "a")
	e.Resize(100, 40)
	again := func() {
		t.Helper()
		e.status = ""
		feed(t, e, " gc")
		until(t, e, "answered", func() bool { return e.status != "" })
	}
	feed(t, e, " gc")
	writing(t, e)
	d := e.view.doc
	feed(t, e, "mine<esc>")
	again()
	feed(t, e, "<C-w>w")
	if e.view.doc == d {
		t.Fatal("there is no other view")
	}
	again()
	wantStatus(t, e, "the message that was begun")
	if e.view.doc != d || !strings.HasPrefix(d.text.String(), "mine\n") || len(e.views) != 2 {
		t.Errorf("in view is %s with %q", e.view.doc.Name(), e.view.doc.text.String())
	}
	feed(t, e, ":wq<ret>")
	committing(t, e)
	wantStatus(t, e, "mine")

	// The file is looked at, and changed, without being a message.
	writeTestFile(t, "a", "3\n", 0o644)
	runGit(t, "add", "a")
	feed(t, e, ":open .git/COMMIT_EDITMSG<ret>ggOby hand<esc>:open a<ret>")
	again()
	wantError(t, e, "where the message goes")
	if s := e.view.doc.text.String(); !strings.HasPrefix(s, "by hand\n") {
		t.Errorf("there is %q now", s)
	}
}

// Two repositories do not share what git refused.
func TestCommitRefusedInTwo(t *testing.T) {
	repository(t, "one/a=1\n", "two/a=1\n")
	for _, dir := range []string{"one", "two"} {
		runGit(t, "-C", dir, "init", "-q")
		writeTestFile(t, dir+"/.git/hooks/pre-commit", "#!/bin/sh\necho not in "+dir+"\nexit 1\n", 0o755)
		runGit(t, "-C", dir, "add", "a")
	}
	e := gitTest(t, "one/a")
	e.Resize(100, 40)
	for _, dir := range []string{"one", "two"} {
		feed(t, e, ":open "+dir+"/a<ret> gc")
		writing(t, e)
		feed(t, e, "of "+dir+"<esc>:wq<ret>l") // so that the message is not opened by itself
		committing(t, e)
	}
	feed(t, e, "l")
	wantError(t, e, "not in one: space g c in one opens the message")
	for _, dir := range []string{"one", "two"} {
		feed(t, e, ":open "+dir+"/a<ret> gc")
		writing(t, e)
		if s := e.view.doc.text.String(); !strings.HasPrefix(s, "of "+dir+"\n"+scissors+"\n# git: not in "+dir+"\n") {
			t.Errorf("in %s it goes on with\n%s", dir, s)
		}
		feed(t, e, ":q!<ret>")
	}
	feed(t, e, "l")
	wantStatus(t, e, "")
}

// What is staged can be in any encoding, and the message still is in UTF-8.
func TestCommitOtherEncoding(t *testing.T) {
	repository(t, "a=caf\xe9\n", "b=1\n")
	writeTestFile(t, "a", "th\xe9\n", 0o644)
	writeTestFile(t, "b", "漢\n", 0o644)
	runGit(t, "add", "a", "b")
	e := gitTest(t, "b")
	e.Resize(100, 40)
	feed(t, e, " gc")
	writing(t, e)
	if s := e.view.doc.text.String(); !strings.Contains(s, "\n-café\n+thé\n") || !strings.Contains(s, "\n+漢\n") {
		t.Errorf("it shows\n%s", s)
	}
	feed(t, e, "résumé<esc>:wq<ret>")
	committing(t, e)
	if got := runGit(t, "log", "-1", "--format=%B"); got != "résumé\n\n" {
		t.Errorf("the message is %q", got)
	}
}

// An answer that was on its way when the list was asked for again is of what was.
func TestChangesListedLate(t *testing.T) {
	repository(t, "a=1\n2\n")
	writeTestFile(t, "a", "1\nx\n", 0o644)
	e := gitTest(t, "a")
	feed(t, e, " gg")
	wantListed(t, e, ">a:2 +1 -1")
	c := e.picker.changes
	late := changesListed{c: c, run: c.run}
	e.listChanges(c)
	e.Handle(late)
	if e.picker == nil || !e.picker.loading {
		t.Fatal("the answer to the question before that counts")
	}
	wantListed(t, e, ">a:2 +1 -1")
}

func TestSenderEnds(t *testing.T) {
	e := newTest(t, "#[a|]#")
	ctx, cancel := context.WithCancel(t.Context())
	send := e.sender(ctx)
	cancel()
	for range 20 {
		send(changesListed{})
	}
	if n := len(e.messages); n > 0 {
		t.Errorf("%d are sent all the same", n)
	}
}

// Each repository can have a commit that takes its time, and heka does not end before the last.
func TestTwoCommits(t *testing.T) {
	repository(t, "one/a=1\n", "two/a=1\n")
	for _, dir := range []string{"one", "two"} {
		runGit(t, "-C", dir, "init", "-q")
		runGit(t, "-C", dir, "add", "a")
	}
	if err := os.MkdirAll("two/.git/hooks", 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, "two/.git/hooks/pre-commit", "#!/bin/sh\nuntil [ -e ../go ]; do sleep 0.01; done\n", 0o755)
	e := gitTest(t, "two/a")
	e.Resize(100, 40)
	feed(t, e, " gc")
	writing(t, e)
	second := e.view.doc
	feed(t, e, "of two<esc><C-w>w:open one/a<ret> gc")
	until(t, e, "there to write", func() bool { return e.view.doc.commit != nil && e.view.doc != second })
	feed(t, e, "of one<esc>:wq<ret>")
	e.show(second)
	feed(t, e, ":wq<ret>")
	until(t, e, "the first is made", func() bool { return strings.HasSuffix(e.status, "of one") })
	feed(t, e, ":qa<ret>")
	wantError(t, e, "git is still committing")
	writeTestFile(t, "go", "", 0o644)
	committing(t, e)
	wantStatus(t, e, "of two")
	if feed(t, e, ":qa<ret>"); !e.quit {
		t.Errorf("it does not end: %s", e.status)
	}
}

// What :wq is for is the file that it was typed in, and not a message that comes up while that is
// formatted: it would be committed with, unseen.
func TestWriteQuitBeforeCommit(t *testing.T) {
	repository(t, "a=1\n", "b=2\n")
	runGit(t, "checkout", "-q", "-b", "other")
	writeTestFile(t, "b", "3\n", 0o644)
	runGit(t, "commit", "-q", "-a", "-m", "theirs")
	runGit(t, "checkout", "-q", "main")
	runGit(t, "merge", "-q", "--no-commit", "--no-ff", "other") // which has a message from the start
	head := runGit(t, "rev-parse", "HEAD")
	const formatter = "until grep -q 'Above is the message' .git/COMMIT_EDITMSG; do sleep 0.01; done; cat"
	for _, h := range []int{21, 5} { // with room for two views, and without
		e := gitTest(t, "a")
		e.Resize(85, h)
		e.options.Languages = map[string]LanguageOptions{"": {FormatOnSave: true, Formatter: []string{"sh", "-c", formatter}}}
		feed(t, e, "ix<esc>")
		e.startCommit()
		feed(t, e, ":wq<ret>")
		if e.view.doc.commit == nil || e.quit || e.committing > 0 || !strings.HasPrefix(e.status, "a written, but not closed: ") {
			t.Errorf("%s is in view, and it quits: %v, %s", e.view.doc.Name(), e.quit, e.status)
		}
		if got := runGit(t, "rev-parse", "HEAD"); got != head {
			t.Fatal("it is committed")
		}
		feed(t, e, ":q!<ret>")
		os.Remove(".git/COMMIT_EDITMSG")
	}
	if got, _ := os.ReadFile("a"); string(got) != "xx1\n" {
		t.Errorf("a has %q", got)
	}
}
