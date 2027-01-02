package editor

import (
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/diff"
)

// mergeTest shows a text with conflicts between its sides.
func mergeTest(t *testing.T, s string, w, h int) *Editor {
	t.Helper()
	e := newTest(t, "#[|]#"+s)
	e.Resize(w, h)
	feed(t, e, " gm")
	comparing(t, e)
	if e.view.compared == nil {
		t.Fatalf("there is no merge view: %s", e.status)
	}
	return e
}

func columnsOf(e *Editor) string {
	var out []string
	for _, x := range e.view.compared.cols {
		out = append(out, strings.TrimRight(strings.Join(side(x.view), " "), " "))
	}
	return strings.Join(out, "\n")
}

func TestMergeView(t *testing.T) {
	const s = "1\n<<<<<<< x\na\nb\n=======\nc\n>>>>>>> y\n2\n<<<<<<< x\n=======\nd\n>>>>>>> y\n3\n"
	e := mergeTest(t, s, 130, 20)
	want := func(want string) {
		t.Helper()
		if got := columnsOf(e); got != want {
			t.Errorf("there is\n%s\nwant\n%s", got, want)
		}
	}
	want("1 / a b / / / 2 / / / / 3\n" +
		"1 <<<<<<< x a b ======= c >>>>>>> y 2 <<<<<<< x ======= d >>>>>>> y 3\n" +
		"1 / / / / c / 2 / / d / 3")
	c := e.view.compared
	if c.cols[0].doc.Name() != "ours: x" || c.cols[2].doc.Name() != "theirs: y" {
		t.Errorf("the sides are %s and %s", c.cols[0].doc.Name(), c.cols[2].doc.Name())
	}
	// From a side, also one that has nothing there.
	feed(t, e, "<C-w>h]x]x gt")
	wantStatus(t, e, "1 conflict left")
	want("1 / a b / / / 2 / 3\n1 <<<<<<< x a b ======= c >>>>>>> y 2 d 3\n1 / / / / c / 2 d 3")
	feed(t, e, "<C-w>l<C-w>l[x gp")
	wantStatus(t, e, "no conflicts left")
	want("1 a b 2 / 3\n1 c / 2 d 3\n1 c / 2 d 3")
	feed(t, e, "<C-w>h gm")
	if len(e.views) != 1 || len(e.docs) != 1 || e.view.doc.text.String() != "1\nc\n2\nd\n3\n" {
		t.Errorf("then there are %d views and %d documents with %q", len(e.views), len(e.docs), e.view.doc.text.String())
	}
	feed(t, e, "uu")
	if got := e.view.doc.text.String(); got != s {
		t.Errorf("undone it is %q", got)
	}
}

func TestMergeViewEnds(t *testing.T) {
	for _, keys := range []string{" gm", ":q<ret>", "<C-w>o", "<C-w>h<C-w>q", "<C-w>l:bc<ret>", "<C-w>l<C-w>o", "<C-w>h gd"} {
		e := mergeTest(t, conflictA, 130, 20)
		feed(t, e, keys)
		if len(e.views) != 1 || len(e.docs) != 1 || e.view.doc.text.String() != conflictA || e.view.fillers != nil || e.quit {
			t.Errorf("after %s there are %d views, %d documents and %q", keys, len(e.views), len(e.docs), e.view.doc.text.String())
		}
	}
	e := newTest(t, "#[|]#"+conflictA)
	e.Resize(100, 20)
	feed(t, e, " gm")
	until(t, e, "answered", func() bool { return e.status != "" })
	wantStatus(t, e, "too narrow")
	if len(e.views) != 1 {
		t.Errorf("there are %d views", len(e.views))
	}
}

// Whatever there is, all three have as many rows, and what is the same is side by side.
func TestMergeAtRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	some := func(what string) string {
		var sb strings.Builder
		for range r.IntN(6) {
			sb.WriteString(what + string(rune('a'+r.IntN(4))) + "\n")
		}
		return sb.String()
	}
	for round := range 60 {
		var sb strings.Builder
		for range 1 + r.IntN(8) {
			sb.WriteString(some("s") + "<<<<<<< x\n" + some(""))
			if r.IntN(2) == 0 {
				sb.WriteString("||||||| b\n" + some(""))
			}
			sb.WriteString("=======\n" + some("") + ">>>>>>> y\n")
		}
		e := mergeTest(t, sb.String()+"end\n", 130, 8+r.IntN(30))
		c := e.view.compared
		file := c.cols[1].doc
		check := func(after string) {
			t.Helper()
			ends := map[int]bool{}
			for _, x := range c.cols {
				ends[x.view.rowIn(x.doc.text.Lines()-1)] = true
			}
			if len(ends) != 1 {
				t.Fatalf("round %d, after %s they end on the rows %v\n%s", round, after, ends, columnsOf(e))
			}
			for _, x := range []*column{c.cols[0], c.cols[2]} {
				a, b := 0, 0
				for _, h := range append(x.hunks, diff.Hunk{A: len(x.lines), B: len(c.cols[1].lines)}) {
					for ; a < h.A; a, b = a+1, b+1 {
						if x.lines[a] != c.cols[1].lines[b] || x.view.rowIn(a) != c.cols[1].view.rowIn(b) {
							t.Fatalf("round %d, after %s line %d is not beside %d\n%s", round, after, a, b, columnsOf(e))
						}
					}
					if b != h.B {
						t.Fatalf("round %d, after %s the changes are %v", round, after, x.hunks)
					}
					a, b = h.AEnd, h.BEnd
				}
			}
		}
		check("opening it")
		for range 30 {
			key := []string{"j", "9j", "k", "]x", "[x", "]g", "<C-w>w", "<C-d>", "<C-u>", " go", " gt", " ga", " gn", " gp", "u", "U", "gg", "ge"}[r.IntN(18)]
			n := len(file.Conflicts())
			feed(t, e, key)
			check(key)
			if strings.HasPrefix(key, " g") && len(file.Conflicts()) < n-1 {
				t.Fatalf("round %d: %s solves %d at once", round, key, n-len(file.Conflicts()))
			}
			if e.view.compared != c {
				t.Fatalf("round %d: %s ends it", round, key)
			}
		}
	}
}

// All of a side is all conflicts, also those that the side has nothing in.
func TestSolveAllFromSide(t *testing.T) {
	const empty = "<<<<<<< x\n=======\nb\n>>>>>>> y\n"
	for _, s := range []string{empty + "1\n" + empty + empty + conflictA + empty + "2\n" + empty, "1\n" + empty + "2\n"} {
		for _, keys := range []string{"<C-w>h% go", "<C-w>l% go", "% go"} {
			e := mergeTest(t, s, 130, 40)
			feed(t, e, keys)
			wantStatus(t, e, "no conflicts left")
		}
	}
}

func TestCarry(t *testing.T) {
	const was, now = "1\n2\n3\n4\n5", "0\n1\nx\ny\n3\n5\n6\n"
	start := func() (*Editor, *comparison) {
		e := openTest(t)
		e.Resize(90, 20)
		a, b := fixedDocument("was", "was", was), fixedDocument("now", "now", now)
		a.fixed, b.fixed = false, false
		if err := e.compare(a, b); err != nil {
			t.Fatal(err)
		}
		e.settle()
		return e, e.view.compared
	}
	for _, x := range []struct{ keys, was, now, says string }{
		{"gg gp", "0\n1\n2\n3\n4\n5", now, "1 change put into was"},
		{"gg gf", was, "1\nx\ny\n3\n5\n6\n", "1 change taken from was"},
		{"3G gf", was, "0\n1\n2\n3\n5\n6\n", "1 change taken"},
		{"<C-w>h2G gp", was, "0\n1\n2\n3\n5\n6\n", "1 change put into now"},
		{"<C-w>h2G gf", "1\nx\ny\n3\n4\n5", now, "1 change taken from now"},
		{"% gp", now, now, "3 changes put into was"},
		{"% gf", was, was, "3 changes taken from was"},
		{"2G gp", was, now, "there is no change here"},
		{"gg gp<C-w>hu", was, now, ""},
	} {
		e, c := start()
		feed(t, e, x.keys)
		if a, b := c.cols[0].doc.text.String(), c.cols[1].doc.text.String(); a != x.was || b != x.now {
			t.Errorf("%s: %q and %q, want %q and %q", x.keys, a, b, x.was, x.now)
		}
		if !strings.Contains(e.status, x.says) {
			t.Errorf("%s: it says %q", x.keys, e.status)
		}
	}
	e, c := start()
	c.cols[0].doc.fixed = true
	feed(t, e, "gg gp")
	wantError(t, e, "what git has")
	feed(t, e, " gd gp")
	wantError(t, e, "nothing beside this")
}

func TestMergeOfGit(t *testing.T) {
	conflicted(t)
	e := gitTest(t, "b")
	e.Resize(140, 20)
	feed(t, e, " gg")
	changesShown(t, e)
	if got := e.picker.details[0]; got != "1 conflict" {
		t.Errorf("the list has %q", got)
	}
	feed(t, e, "<ret>")
	comparing(t, e)
	c := e.view.compared
	if c == nil || !c.merge || c.cols[0].doc.Name() != "ours: main" || c.cols[2].doc.Name() != "theirs: other" {
		t.Fatalf("there is no merge view: %s", e.status)
	}
	feed(t, e, "<C-w>l gt:w<ret>")
	wantError(t, e, "") // a side has no file
	feed(t, e, " gs")
	until(t, e, "staged", func() bool { return strings.Contains(e.status, "staged") })
	wantStatus(t, e, "not written yet")
	feed(t, e, ":w<ret> gm")
	if got := runGit(t, "status", "--porcelain"); got != "M  a\n" {
		t.Errorf("the status is %q", got)
	}
}

// After a rebase stops, ours is what git says, which is not what the user wrote.
// A title can be underlined as the middle of a conflict is written. What git has of both sides
// tells them apart, and where it says nothing no guess is taken.
func TestMergeWithTitle(t *testing.T) {
	const ours, theirs = "a\n\nLicense\n=======\n\nMIT\n", "a\n\nBSD\n"
	for _, style := range []string{"merge", "diff3", "zdiff3"} {
		repository(t, "a=a\n\nold\n")
		runGit(t, "config", "merge.conflictStyle", style)
		runGit(t, "checkout", "-q", "-b", "other")
		writeTestFile(t, "a", theirs, 0o644)
		runGit(t, "commit", "-q", "-a", "-m", "theirs")
		runGit(t, "checkout", "-q", "main")
		writeTestFile(t, "a", ours, 0o644)
		runGit(t, "commit", "-q", "-a", "-m", "ours")
		runGitFails(t, "merge", "other")
		data, err := os.ReadFile("a")
		if err != nil {
			t.Fatal(err)
		}
		conflicted := string(data)
		for keys, want := range map[string]string{" go": ours, " gt": theirs, " ga": ours + "BSD\n", " gn": "a\n\n"} {
			e := gitTest(t, "a")
			feed(t, e, "]x"+keys)
			wantStatus(t, e, "no conflicts left: space g s stages the file")
			if got := e.view.doc.text.String(); got != want {
				t.Errorf("%s: %s makes %q, want %q", style, keys, got, want)
			}
			feed(t, e, "u")
			if got := e.view.doc.text.String(); got != conflicted || len(e.view.doc.Conflicts()) != 1 {
				t.Errorf("%s: undone it is %q", style, got)
			}

			// Without git there is no telling, but all of it can go.
			e = newTest(t, "#[|]#"+conflicted)
			feed(t, e, "]x"+keys)
			if keys == " gn" {
				wantStatus(t, e, "no conflicts left")
			} else if wantError(t, e, "could be the middle"); e.view.doc.text.String() != conflicted {
				t.Errorf("%s: %s takes a guess: %q", style, keys, e.view.doc.text.String())
			}
		}

		// Beside its sides, and for git mergetool.
		e := gitTest(t, "a")
		e.Resize(130, 20)
		feed(t, e, " gm")
		until(t, e, "beside its sides", func() bool { return e.view.compared != nil })
		feed(t, e, "<C-w>h]x gp")
		if got := e.view.compared.cols[1].doc.text.String(); got != ours {
			t.Errorf("%s: taken from ours it is %q", style, got)
		}
		writeTestFile(t, "ours", ours, 0o644)
		writeTestFile(t, "theirs", theirs, 0o644)
		m, err := FindMerge("ours", "theirs", "a")
		if err != nil {
			t.Fatal(err)
		}
		e = New(&fakeClipboard{}, nil, Options{})
		e.Resize(85, 21)
		if err := e.ShowMerge(m); err != nil {
			t.Fatal(err)
		}
		feed(t, e, " go:wq<ret>")
		if got, _ := os.ReadFile("a"); !e.quit || m.Solved() != nil || string(got) != ours {
			t.Errorf("%s: for git it is %q: %v, %v", style, got, e.quit, m.Solved())
		}
	}

	// Of several, those that are sure are solved, and the other is left.
	const sure, unsure = "<<<<<<< x\n1\n=======\n2\n>>>>>>> y\n", "<<<<<<< x\n1\n=======\n2\n=======\n3\n>>>>>>> y\n"
	e := newTest(t, "#[|]#"+sure+unsure+sure)
	feed(t, e, "% go")
	wantStatus(t, e, "1 conflict left")
	if got := e.view.doc.text.String(); got != "1\n"+unsure+"1\n" {
		t.Errorf("there is %q", got)
	}
}

// The attributes of a file that is about conflicts can ask for longer marks: then only those
// count, and what looks like the usual ones is text.
func TestMergeWithLongMarks(t *testing.T) {
	const example = "<<<<<<< a\n1\n=======\n2\n>>>>>>> b\n"
	repository(t, "a="+example+"old\n", ".gitattributes=a conflict-marker-size=10\n")
	runGit(t, "checkout", "-q", "-b", "other")
	writeTestFile(t, "a", example+"theirs\n", 0o644)
	runGit(t, "commit", "-q", "-a", "-m", "theirs")
	runGit(t, "checkout", "-q", "main")
	writeTestFile(t, "a", example+"ours\n", 0o644)
	runGit(t, "commit", "-q", "-a", "-m", "ours")
	runGitFails(t, "merge", "other")
	still := func(how string) {
		t.Helper()
		if runGit(t, "ls-files", "-u") == "" {
			t.Fatalf("%s stages it with the conflict", how)
		}
	}

	e := gitTest(t, "a")
	if list := e.view.doc.Conflicts(); len(list) != 1 || list[0].Start != 5 {
		t.Fatalf("there are %v", list)
	}
	gitKeys(t, e, " gs")
	wantError(t, e, "there still are conflicts in a")
	still("space g s")
	feed(t, e, " gg")
	until(t, e, "a list", func() bool { return e.picker != nil && len(e.picker.matches) == 1 })
	if r := e.picker.changes.rows[0]; r.what != "1 conflict" || r.line != 5 {
		t.Errorf("the list has %q at line %d", r.what, r.line)
	}
	gitKeys(t, e, "<A-s>")
	still("the list")
	feed(t, e, "<esc>")

	writeTestFile(t, "ours", example+"ours\n", 0o644)
	writeTestFile(t, "theirs", example+"theirs\n", 0o644)
	m, err := FindMerge("ours", "theirs", "a")
	if err != nil {
		t.Fatal(err)
	}
	if m.Solved() == nil {
		t.Error("for git mergetool it is solved from the start")
	}
	feed(t, e, "]x gt:w<ret>")
	if got, _ := os.ReadFile("a"); string(got) != example+"theirs\n" || m.Solved() != nil {
		t.Errorf("with theirs taken it is %q: %v", got, m.Solved())
	}
	gitKeys(t, e, " gs")
	if got := runGit(t, "show", ":a"); got != example+"theirs\n" || e.statusErr {
		t.Errorf("staged is %q: %s", got, e.status)
	}
}

func TestMergeInRebase(t *testing.T) {
	conflicted(t)
	runGit(t, "merge", "--abort")
	runGitFails(t, "rebase", "other")
	e := gitTest(t, "a")
	e.Resize(140, 20)
	feed(t, e, " gm")
	comparing(t, e)
	if e.view.compared == nil {
		t.Fatal(e.status)
	}
	if a, b := e.view.compared.cols[0].doc.Name(), e.view.compared.cols[2].doc.Name(); a != "ours (rebasing onto)" || !strings.HasPrefix(b, "theirs (your commit): ") {
		t.Errorf("the sides are %q and %q", a, b)
	}
	feed(t, e, "% gt:w<ret> gs")
	until(t, e, "staged", func() bool { return strings.Contains(e.status, "staged") })
	wantStatus(t, e, "a staged, no conflicts left: :git! rebase --continue goes on")
	t.Setenv("GIT_EDITOR", "true")
	runGit(t, "rebase", "--continue")
}

func TestPickSide(t *testing.T) {
	setup := func() *Editor {
		repository(t, "a=1\n", "b=b\n")
		runGit(t, "switch", "-qc", "other")
		runGit(t, "rm", "-q", "a")
		runGit(t, "commit", "-qm", "gone")
		runGit(t, "switch", "-q", "main")
		writeTestFile(t, "a", "2\n", 0o644)
		runGit(t, "commit", "-qam", "ours")
		runGitFails(t, "merge", "other")
		e := gitTest(t, "a")
		feed(t, e, " gm")
		until(t, e, "asked", func() bool { return e.picker != nil })
		if got := e.picker.Title; got != "Theirs deleted it: a" {
			t.Errorf("it asks %q", got)
		}
		return e
	}
	e := setup()
	feed(t, e, "<ret>")
	until(t, e, "staged", func() bool { return e.status != "" })
	wantStatus(t, e, "a staged, no conflicts left: space g c commits the merge")
	if got, _ := os.ReadFile("a"); string(got) != "2\n" {
		t.Errorf("ours left %q", got)
	}
	e = setup()
	feed(t, e, "<down><ret>")
	until(t, e, "staged", func() bool { return e.status != "" })
	if _, err := os.Stat("a"); err == nil || runGit(t, "ls-files", "-u") != "" {
		t.Error("theirs did not delete it")
	}
	e = setup()
	feed(t, e, "<down><down><ret>")
	if runGit(t, "ls-files", "-u") == "" {
		t.Error("to leave it solves it")
	}
}

func TestMergeForGit(t *testing.T) {
	project(t, "ours.go=1\nours 1\nours 2\n", "theirs.go=1\ntheirs\n", "a.go=1\n"+conflictA, "bin=\x00")
	start := func(width int) (*Editor, *Merge) {
		t.Helper()
		m, err := FindMerge("ours.go", "theirs.go", "a.go")
		if err != nil {
			t.Fatal(err)
		}
		e := openTest(t)
		e.Resize(width, 20)
		if err := e.ShowMerge(m); err != nil {
			t.Fatal(err)
		}
		until(t, e, "shown", func() bool { return e.view.compared != nil || strings.Contains(e.status, "too narrow") })
		return e, m
	}
	for _, width := range []int{130, 80} {
		writeTestFile(t, "a.go", "1\n"+conflictA, 0o644)
		e, m := start(width)
		feed(t, e, ":q<ret>")
		wantError(t, e, "1 conflict left: :q! leaves all of the file for later")
		feed(t, e, ":q!<ret>")
		if !e.quit || m.Solved() == nil {
			t.Errorf("at %d: giving up leaves: %v, %v", width, e.quit, m.Solved())
		}
		e, m = start(width)
		feed(t, e, " gt")
		wantStatus(t, e, "no conflicts left: :wq gives it back to git")
		feed(t, e, ":q<ret>")
		wantError(t, e, "not written")
		feed(t, e, ":wq<ret>")
		if got, _ := os.ReadFile("a.go"); !e.quit || m.Solved() != nil || string(got) != "1\ntheirs\n" {
			t.Errorf("at %d: left: %v, %v with %q", width, e.quit, m.Solved(), got)
		}
	}
	if _, err := FindMerge("ours.go", "theirs.go", "bin"); err == nil {
		t.Error("it merges what is not text")
	}
	if _, err := FindMerge("ours.go", "nothing", "a.go"); err == nil {
		t.Error("it merges what is not there")
	}
}

func TestMergeTargetAfterChangingDirectory(t *testing.T) {
	project(t, "ours=left\n", "theirs=right\n", "a=<<<<<<< HEAD\nleft\n=======\nright\n>>>>>>> other\n", "sub/a=unrelated\n")
	m, err := FindMerge("ours", "theirs", "a")
	if err != nil {
		t.Fatal(err)
	}
	e := openTest(t)
	if err := e.ShowMerge(m); err != nil {
		t.Fatal(err)
	}
	feed(t, e, ":cd sub<ret>:qa!<ret>")
	if !e.Quit() || onDisk(t, "a") != "unrelated\n" {
		t.Fatal("expected to quit from sub")
	}
	if m.Solved() == nil {
		t.Error("the original file still has conflicts")
	}
	writeTestFile(t, "../a", "resolved\n", 0o644)
	if err := m.Solved(); err != nil {
		t.Fatal(err)
	}
}

func TestMergeTargetThroughParentOfLink(t *testing.T) {
	const conflict = "<<<<<<< HEAD\nleft\n=======\nright\n>>>>>>> other\n"
	project(t, "ours=left\n", "theirs=right\n", "a=unrelated\n", "sub/a="+conflict, "sub/deep/file=")
	if err := os.Symlink("sub/deep", "link"); err != nil {
		t.Fatal(err)
	}
	m, err := FindMerge("ours", "theirs", "link/../a")
	if err != nil {
		t.Fatal(err)
	}
	if m.Solved() == nil {
		t.Error("the target under sub still has conflicts")
	}
	e := openTest(t)
	if err := e.ShowMerge(m); err != nil {
		t.Fatal(err)
	}
	if got := e.view.doc.text.String(); got != conflict {
		t.Fatalf("opened %q instead of the conflict", got)
	}
	feed(t, e, ":cd sub<ret>")
	writeTestFile(t, "a", "resolved\n", 0o644)
	if err := m.Solved(); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "../a", "unrelated\n")
}
