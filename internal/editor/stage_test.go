package editor

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
)

// gitKeys types keys that have git do something, and waits until that shows.
func gitKeys(t *testing.T, e *Editor, keys string) {
	t.Helper()
	feed(t, e, keys)
	if e.gitLast != nil {
		last := e.gitLast
		until(t, e, "done", func() bool {
			select {
			case <-last:
				return e.status != ""
			default:
				return false
			}
		})
	}
	compared(t, e)
}

func wantIndex(t *testing.T, name, want string) {
	t.Helper()
	if got := runGit(t, "show", ":"+name); got != want {
		t.Errorf("staged is %q, want %q", got, want)
	}
}

func TestStageHunks(t *testing.T) {
	const in = "1\n2\n3\n4\n5\n6\n7\n8\n"
	repository(t, "a="+in, "new=x")
	e := gitTest(t, "a")
	feed(t, e, "2Grx4Gxdgeonew<esc>")
	wantBars(t, e, ".~_...."+"+")
	gitKeys(t, e, "2G gs")
	wantStatus(t, e, "1 change staged, but the file itself is not written yet")
	wantBars(t, e, ".c_....+")
	wantIndex(t, "a", strings.Replace(in, "2", "x", 1))
	if got := onDisk(t, "a"); got != in {
		t.Errorf("the file has %q", got)
	}
	gitKeys(t, e, " gs")
	wantError(t, e, "staged already")
	gitKeys(t, e, "gg gs")
	wantError(t, e, "no change here")
	gitKeys(t, e, " gu")
	wantError(t, e, "nothing staged here")

	// One after another, without waiting for the first.
	feed(t, e, ":w<ret>3G gs")
	gitKeys(t, e, "ge gs")
	wantBars(t, e, ".cd....p")
	wantIndex(t, "a", onDisk(t, "a"))
	gitKeys(t, e, "3G gu")
	wantStatus(t, e, "1 change unstaged")
	wantBars(t, e, ".c_....p")
	gitKeys(t, e, "% gu")
	wantIndex(t, "a", in)
	gitKeys(t, e, "v% gs")
	wantStatus(t, e, "3 changes staged")
	if e.mode != Normal {
		t.Error("it is still selecting")
	}

	// More of it changes after it was staged.
	feed(t, e, "2GrY")
	wantBars(t, e, ".~d....p")
	gitKeys(t, e, " gu") // what is staged there goes, and the text stays
	wantBars(t, e, ".~d....p")
	if s := runGit(t, "show", ":a"); !strings.HasPrefix(s, "1\n2\n3\n") {
		t.Errorf("staged is %q", s)
	}
}

func TestStageNewFile(t *testing.T) {
	repository(t)
	if err := os.WriteFile("b, c [x]", []byte("1\r\n2"), 0o755); err != nil {
		t.Fatal(err)
	}
	e := gitTest(t, "b, c [x]")
	gitKeys(t, e, " gs")
	wantBars(t, e, "pp")
	if got := runGit(t, "ls-files", "-s"); !strings.HasPrefix(got, "100755 ") {
		t.Errorf("there is %s", got)
	}
	wantIndex(t, "b, c [x]", "1\r\n2")
	gitKeys(t, e, " gu")
	wantBars(t, e, "..")
	if got := runGit(t, "ls-files", "-s"); got != "" {
		t.Errorf("there still is %s", got)
	}
	feed(t, e, ":open "+t.TempDir()+"/x<ret>")
	compared(t, e)
	feed(t, e, " gs")
	wantError(t, e, "not in a git repository")
}

func TestStageConflict(t *testing.T) {
	repository(t, "a=1\n")
	runGit(t, "checkout", "-qb", "other")
	write := func(s string) {
		writeTestFile(t, "a", s, 0o644)
		runGit(t, "commit", "-qam", "x")
	}
	write("2\n")
	runGit(t, "checkout", "-q", "main")
	write("3\n")
	runGitFails(t, "merge", "other")
	e := gitTest(t, "a")
	gitKeys(t, e, "% gs")
	wantError(t, e, "there still are conflicts in a")
}

// However hunks are staged and unstaged, all of them staged is the text, and none is
// what there was. That is also what git itself has to say.
func TestStageAtRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for round := range 3 {
		some := func(s []string) []string {
			var out []string
			for _, l := range s {
				switch r.IntN(6) {
				case 0:
				case 1:
					out = append(out, l, fmt.Sprintf("new %d\n", r.IntN(9)))
				case 2:
					out = append(out, fmt.Sprintf("changed %d\n", r.IntN(9)))
				default:
					out = append(out, l)
				}
			}
			return append(out, "end")
		}
		var lines []string
		for i := range 25 {
			lines = append(lines, fmt.Sprintf("%d\n", i%7))
		}
		head, now := strings.Join(lines, ""), strings.Join(some(lines), "")
		repository(t, "a="+head)
		writeTestFile(t, "a", now, 0o644)
		e := gitTest(t, "a")
		for range 12 {
			line := 1 + r.IntN(lastLine(e.view.doc.text)+1)
			gitKeys(t, e, fmt.Sprintf("%dG g%c", line, "su"[r.IntN(2)]))
		}
		for n := 0; n < 60 && strings.ContainsAny(bars(e), "+~_"); n++ {
			gitKeys(t, e, fmt.Sprintf("%dG gs", 1+strings.IndexAny(bars(e), "+~_")))
		}
		wantIndex(t, "a", now)
		if got := runGit(t, "diff"); got != "" {
			t.Errorf("round %d: git still has\n%s", round, got)
		}
		for n := 0; n < 60 && strings.ContainsAny(bars(e), "pcd"); n++ {
			gitKeys(t, e, fmt.Sprintf("%dG gu", 1+strings.IndexAny(bars(e), "pcd")))
			if strings.ContainsAny(bars(e), "+~_") && n%3 == 0 {
				gitKeys(t, e, "% gu")
			}
		}
		wantIndex(t, "a", head)
		if got := runGit(t, "diff", "--cached"); got != "" {
			t.Errorf("round %d: git still has\n%s", round, got)
		}
	}
}

func TestGitHint(t *testing.T) {
	e := openTest(t)
	e.options.KeyHints = true
	feed(t, e, " ")
	_, hints := e.Hints()
	if !slices.Contains(hints, Hint{"g", "Git"}) {
		t.Errorf("there is no git in %v", hints)
	}
}

// A file whose filter does not run is not compared, and it is said why.
func TestStageWithoutFilter(t *testing.T) {
	repository(t, "a=1\n", "b=1\n", ".gitattributes=a filter=up\n")
	runGit(t, "config", "filter.up.clean", "touch ran; cat")
	writeTestFile(t, "a", "2\n", 0o644)
	e := gitTest(t, "a")
	if got := e.view.doc.git.changes; len(got) > 0 {
		t.Errorf("there are changes %v", got)
	}
	for _, keys := range []string{" gs", " gu", " gr"} {
		e.status = ""
		feed(t, e, keys)
		until(t, e, "answered", func() bool { return e.status != "" })
		wantError(t, e, `a needs the filter "up", which the repository has a say in: add it to trusted-repositories`)
	}
	// Nor is what git has put beside it, from where it could be taken into the file.
	for _, keys := range []string{" gd", " gb"} {
		e.status = ""
		feed(t, e, keys)
		until(t, e, "answered", func() bool { return e.status != "" })
		if wantError(t, e, `a needs the filter "up"`); len(e.views) != 1 {
			t.Errorf("after%s there are %d views", keys, len(e.views))
		}
	}
	e.Resize(100, 30) // or there is no room for a preview
	feed(t, e, " gg")
	changesShown(t, e)
	if lines, _ := e.Picker().Diff(); len(lines) != 1 || !strings.Contains(lines[0].Text, `a needs the filter "up"`) {
		t.Errorf("the list of changes shows %+v", lines)
	}
	if _, err := os.Stat("ran"); err == nil {
		t.Error("it was run")
	}
}

// To discard goes back to what the index has once git is done with what it was given.
func TestResetAfterStage(t *testing.T) {
	repository(t, "a=1\n2\n3\n")
	e := gitTest(t, "a")
	feed(t, e, "2Grx gs") // while x is being staged
	feed(t, e, " gr")
	until(t, e, "answered", func() bool { return e.statusErr })
	wantError(t, e, "no change here")
	if got := e.view.doc.text.String(); got != "1\nx\n3\n" {
		t.Errorf("there is %q", got)
	}
	wantIndex(t, "a", "1\nx\n3\n")

	compared(t, e)
	feed(t, e, "ry gsrz gr") // it is y that comes back
	until(t, e, "reset", func() bool { return e.view.doc.text.String() == "1\ny\n3\n" })
	compared(t, e)

	feed(t, e, "rz") // with a text that goes on changing it is not done
	e.view.doc.git.stale = true
	feed(t, e, " grix")
	until(t, e, "answered", func() bool { return e.statusErr })
	wantError(t, e, errMeanwhile.Error())
	if got := e.view.doc.text.String(); got != "1\nxz\n3\n" {
		t.Errorf("there is %q", got)
	}
}
