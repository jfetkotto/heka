package editor

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// ran waits for what git was typed to do.
func ran(t *testing.T, e *Editor) {
	t.Helper()
	until(t, e, "run", func() bool { return len(e.gitRuns) == 0 })
}

func TestSplitArgs(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "  a  b ": "a|b", `commit -m "a 'b' c"`: "commit|-m|a 'b' c", `'a "b"'c`: `a "b"c`, `a\ b`: "a b",
		`""`: "", `x "" y`: "x||y", `"a\"b\n"`: `a"b\n`, `'a\b'`: `a\b`, `a\`: `a\`, "é 'ü x'": "é|ü x",
	} {
		got, err := splitArgs(in)
		if err != nil || strings.Join(got, "|") != want {
			t.Errorf("%s gives %q, %v, want %s", in, got, err, want)
		}
	}
	if _, err := splitArgs(`a "b`); err == nil {
		t.Error("one quote is enough")
	}
	for _, s := range []string{"a", "a b", `it's "x"\`} {
		if got, err := splitArgs(quoted(s)); err != nil || len(got) != 1 || got[0] != s {
			t.Errorf("%q quoted is %q, %v", s, got, err)
		}
	}
}

func TestTypedGit(t *testing.T) {
	repository(t, "a=1\n2\n3\n", "b=b\n")
	e := gitTest(t, "a")
	e.Resize(100, 30)
	typed := func(line string) {
		t.Helper()
		feed(t, e, ":"+line+"<ret>")
		ran(t, e)
	}
	typed("git branch other")
	wantStatus(t, e, "git branch: done")
	typed("git rev-parse --abbrev-ref HEAD")
	wantStatus(t, e, "main")
	typed("git no-such-thing")
	wantError(t, e, "not a git command")
	typed("git diff --no-such-flag") // which it has a lot to say about
	if !e.statusErr || !e.view.doc.output {
		t.Errorf("what fails says %q", e.status)
	}
	feed(t, e, ":q<ret>")
	if len(e.views) != 1 || len(e.docs) != 1 {
		t.Errorf("there are %d views and %d documents left", len(e.views), len(e.docs))
	}
	typed("git checkout nowhere")
	wantError(t, e, "pathspec 'nowhere'")

	feed(t, e, "2Grx:w<ret>")
	typed(`git commit -m "with space" %`)
	if got := runGit(t, "log", "-1", "--format=%s"); got != "with space\n" {
		t.Errorf("the last commit is %q", got)
	}
	for e.view.doc.output {
		feed(t, e, ":q<ret>")
	}

	// What it says stays in one view.
	typed("git show")
	if d := e.view.doc; !d.output || d.Language() != "diff" || !strings.Contains(d.text.String(), "\n+x\n") || len(e.views) != 2 {
		t.Errorf("%s in %s has\n%s", d.Name(), d.Language(), d.text)
	}
	typed("git log")
	if d := e.view.doc; d.Name() != "[git log]" || len(e.views) != 2 || len(e.docs) != 2 {
		t.Errorf("after another there are %d views and %d documents", len(e.views), len(e.docs))
	}
	feed(t, e, "xd")
	wantError(t, e, "what git has")
	feed(t, e, "<C-w>q")
	if len(e.docs) != 1 {
		t.Errorf("%d documents are left", len(e.docs))
	}

	// Files that it changes are read again.
	typed("git switch other")
	if got := e.view.doc.text.String(); got != "1\n2\n3\n" || e.view.doc.Modified() {
		t.Errorf("the text is %q", got)
	}
	feed(t, e, "u")
	if got := e.view.doc.text.String(); got != "1\nx\n3\n" {
		t.Errorf("undone it is %q", got)
	}
	feed(t, e, "U")
	if e.view.doc.Modified() {
		t.Error("it has changes after it was undone and done again")
	}
	feed(t, e, "ggry")
	typed("git switch main")
	wantError(t, e, "not read again, as there are changes that are not written: a")
	if got := e.view.doc.text.String(); got != "y\n2\n3\n" {
		t.Errorf("what was not written is %q", got)
	}
	feed(t, e, ":w<ret>")
	wantError(t, e, "changed on disk")
	feed(t, e, ":reload!<ret>")

	feed(t, e, ":git<ret>")
	if e.picker == nil || e.picker.changes == nil {
		t.Error("git alone does not show the changes")
	}
	feed(t, e, "<esc>:git blame<ret>")
	until(t, e, "blamed", func() bool { return e.hover != nil || e.statusErr })
	if e.hover == nil {
		t.Error(e.status)
	}
}

func TestTypedGitWaits(t *testing.T) {
	repository(t, "a=1\n")
	runGit(t, "config", "alias.slow", "!sleep 60")
	runGit(t, "config", "alias.many", "!printf '1\\n2\\n'")
	e := gitTest(t, "a")
	e.Resize(100, 30)
	began := time.Now()
	feed(t, e, ":git slow<ret>:git tag after<ret>:q<ret>")
	wantError(t, e, "git slow is still running")
	feed(t, e, ":git-stop<ret>")
	ran(t, e)
	if time.Since(began) > 20*time.Second {
		t.Error("it did not stop")
	}
	if got := runGit(t, "tag"); got != "after\n" {
		t.Errorf("what waited made %q", got)
	}
	feed(t, e, ":git-stop<ret>")
	wantError(t, e, "not running")

	// Nothing to type in, and nothing that hangs.
	feed(t, e, ":git commit --amend<ret>")
	ran(t, e)
	if !e.statusErr || time.Since(began) > 20*time.Second {
		t.Errorf("what wants an editor says %q", e.status)
	}
	wantError(t, e, "git commit needs the terminal")
	for e.view.doc.output {
		feed(t, e, ":q<ret>")
	}
	// Who is typing goes on.
	feed(t, e, ":git many<ret>i")
	ran(t, e)
	feed(t, e, "x")
	if e.mode != Insert || e.view.doc.Name() != "a" || len(e.views) != 2 || !strings.HasPrefix(e.view.doc.text.String(), "x1") {
		t.Errorf("after that it is in %s with %q", e.view.doc.Name(), e.view.doc.text)
	}
}

// A command that waits runs where it was typed, wherever :cd has gone by then: with the same
// name of a file, or none, it would do its work in another repository.
func TestTypedGitAfterCd(t *testing.T) {
	for _, c := range []struct{ open, line string }{
		{"", "git reset --hard"}, {"a", "git reset --hard"}, {"", "git checkout -- a"}, {"a", "git checkout -- %"}, {"", "git! checkout -- a"},
	} {
		repository(t, "a=one\n")
		runGit(t, "init", "-q", "other") // of which this one knows nothing
		writeTestFile(t, "other/a", "one\n", 0o644)
		runGit(t, "-C", "other", "add", ".")
		runGit(t, "-C", "other", "commit", "-q", "-m", "first")
		runGit(t, "config", "alias.wait", "!while [ ! -e go ]; do sleep 0.01; done")
		for _, name := range []string{"a", "other/a"} {
			writeTestFile(t, name, "changed\n", 0o644)
		}
		top, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		e := openTest(t)
		if c.open != "" {
			e = openTest(t, c.open)
		}
		if strings.HasPrefix(c.line, "git!") {
			// It does not wait for long, and not at all for another that was typed.
			before := make(chan struct{})
			e.gitLast = before
			feed(t, e, ":"+c.line+"<ret>:cd other<ret>")
			close(before)
			until(t, e, "its turn", func() bool { return !e.toTerminal })
			if err := e.TakeTerminalRun().Cmd.Run(); err != nil {
				t.Fatal(err)
			}
		} else {
			feed(t, e, ":git wait<ret>:"+c.line+"<ret>:cd other<ret>")
			writeTestFile(t, filepath.Join(top, "go"), "", 0o644)
			ran(t, e)
		}
		wantDir(t, filepath.Join(top, "other"))
		wantFile(t, filepath.Join(top, "a"), "one\n")
		wantFile(t, filepath.Join(top, "other", "a"), "changed\n")
	}
}

// Keys can give git more to do while a command waits for the terminal.
func TestTerminalAfterGit(t *testing.T) {
	repository(t, "a=1\n")
	e := gitTest(t, "a")
	first, second := make(chan struct{}), make(chan struct{})
	e.gitLast = first
	feed(t, e, ":git! status<ret>")
	e.gitDo(func(context.Context) (string, error) { <-second; return "staged", nil })
	close(first)
	for late := time.After(200 * time.Millisecond); late != nil; {
		select {
		case m := <-e.messages:
			e.Handle(m)
		case <-late:
			late = nil
		}
		if e.terminalRun != nil {
			t.Fatal("it has the terminal while git changes the index")
		}
	}
	close(second)
	until(t, e, "its turn", func() bool { return e.TakeTerminalRun() != nil })

	e.gitLast = make(chan struct{})
	forTerminal{by: time.Now()}.apply(e)
	wantError(t, e, "git is still busy")
	if e.toTerminal || e.TakeTerminalRun() != nil {
		t.Error("it waits for longer")
	}
}

func TestCompleteGit(t *testing.T) {
	repository(t, "a=1\n", "dir/with space=1\n")
	runGit(t, "config", "alias.mine", "log")
	runGit(t, "branch", "feature/one")
	runGit(t, "tag", "v1")
	runGit(t, "remote", "add", "origin", ".")
	runGit(t, "update-ref", "refs/remotes/origin/theirs", "HEAD")
	e := gitTest(t, "a")
	menu := func(line string) []string {
		t.Helper()
		feed(t, e, ":"+line)
		p := e.prompt
		time.Sleep(10 * time.Millisecond)
		until(t, e, "known", func() bool { items, _ := p.Menu(); return len(items) > 0 || strings.Contains(line, " --f") })
		items, _ := p.Menu()
		feed(t, e, "<esc>")
		return items
	}
	for line, want := range map[string]string{
		"git swi": "switch", "git min": "mine", "git switch feat": "feature/one", "git switch the": "theirs",
		"git merge the": "origin/theirs", "git checkout v": "v1", "git push o": "origin", "git push origin ma": "main",
		"git add d": "dir/", "git add dir/w": "'dir/with space'", "git add 'dir/w": "'dir/with space'", "git checkout -- a": "a", "git stash po": "pop",
	} {
		if items := menu(line); !slices.Contains(items, want) {
			t.Errorf("%s goes on with %q, want %s", line, items, want)
		}
	}
	if items := menu("git push --f"); len(items) != 0 {
		t.Errorf("a flag goes on with %q", items)
	}
}

func TestGitAliases(t *testing.T) {
	repository(t, "a=1\n", "b=1\n")
	e := gitTest(t, "a")
	e.Resize(100, 30)
	e.options.GitAliases = map[string]string{"gss": "status -s", "gst": "status", "gsw": "switch", "gn": "", "gm": `commit --allow-empty -m "two words"`, "w": "push"}
	writeTestFile(t, "b", "2\n", 0o644)
	writeTestFile(t, "new", "2\n", 0o644)
	feed(t, e, ":gss<ret>")
	ran(t, e)
	if got := e.view.doc.text.String(); got != " M b\n?? new\n" {
		t.Errorf("it says %q", got)
	}
	feed(t, e, ":q<ret>:gss -uno<ret>")
	ran(t, e)
	wantStatus(t, e, "M b")
	feed(t, e, ":gst<ret>")
	if e.picker == nil {
		t.Error("status is not the list of changes")
	}
	feed(t, e, "<esc>:gm<ret>")
	ran(t, e)
	if got := runGit(t, "log", "-1", "--format=%s"); got != "two words\n" {
		t.Errorf("it commits %q", got)
	}
	feed(t, e, ":gn<ret>")
	wantError(t, e, "no such command")
	feed(t, e, ":gss! -b<ret>")
	feed(t, e, ":gss!<ret>")
	wantError(t, e, "git is still busy")
	until(t, e, "ready", func() bool { return e.terminalRun != nil })
	if r := e.TakeTerminalRun(); r == nil || !slices.Equal(r.Cmd.Args, []string{"git", "status", "-s", "-b"}) {
		t.Errorf("the terminal is for %v", r)
	} else {
		writeTestFile(t, "a", "from there\n", 0o644)
		e.RanIn(r, r.Cmd.Run())
		wantStatus(t, e, "git status: done")
		if got := e.view.doc.text.String(); got != "from there\n" {
			t.Errorf("the text is %q", got)
		}
	}
	if e.TakeTerminalRun() != nil {
		t.Error("it runs twice")
	}
	feed(t, e, ":git!<ret>")
	wantError(t, e, "what is git to do")

	feed(t, e, ":gs")
	items, _ := e.prompt.Menu()
	if want := []string{"gss  git status -s", "gst  git status", "gsw  git switch"}; !slices.Equal(items[len(items)-3:], want) {
		t.Errorf("there is %q", items)
	}
	feed(t, e, "w ma")
	until(t, e, "known", func() bool { items, _ := e.prompt.Menu(); return slices.Contains(items, "main") })
	feed(t, e, "<tab>")
	if line, _ := e.prompt.Line(); line != "gsw main" {
		t.Errorf("the line is %q", line)
	}
	feed(t, e, "<esc>:")
	if items, _ := e.prompt.Menu(); slices.ContainsFunc(items, func(s string) bool { return strings.HasPrefix(s, "gs") }) {
		t.Error("all aliases show before anything is typed")
	}
	feed(t, e, "<esc>")

	for name, what := range map[string]string{"w": "already", "g x": "cannot be", "1": "cannot be"} {
		if err := CheckAliases(map[string]string{name: "log"}); err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("%q gives %v", name, err)
		}
	}
	if err := CheckAliases(map[string]string{"gx": `log "`}); err == nil {
		t.Error("one quote is enough")
	}
	if err := CheckAliases(map[string]string{"w": "", "gx": "log"}); err != nil {
		t.Error(err)
	}
}
