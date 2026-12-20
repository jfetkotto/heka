package editor

import (
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/diff"
)

const (
	conflictA = "<<<<<<< HEAD\nours 1\nours 2\n=======\ntheirs\n>>>>>>> other\n"
	conflictB = "<<<<<<< HEAD\nOURS\n||||||| base\nBASE\n=======\nTHEIRS\n>>>>>>> other\n"
)

func TestSolve(t *testing.T) {
	both := "a\n" + conflictA + "b\n" + conflictB + "c\n"
	for _, c := range []struct{ name, keys, want, says string }{
		{"ours", "]x<space>go", "a\nours 1\nours 2\nb\n" + conflictB + "c\n", "1 conflict left"},
		{"theirs", "]x<space>gt", "a\ntheirs\nb\n" + conflictB + "c\n", "1 conflict left"},
		{"both", "]x<space>ga", "a\nours 1\nours 2\ntheirs\nb\n" + conflictB + "c\n", "1 conflict left"},
		{"neither", "]x<space>gn", "a\nb\n" + conflictB + "c\n", "1 conflict left"},
		{"from within theirs", "5jj<space>go", "a\nours 1\nours 2\nb\n" + conflictB + "c\n", "1 conflict left"},
		{"with a base, ours", "]x]x<space>go", "a\n" + conflictA + "b\nOURS\nc\n", "1 conflict left"},
		{"with a base, both", "2]x<space>ga", "a\n" + conflictA + "b\nOURS\nTHEIRS\nc\n", "1 conflict left"},
		{"with a base, theirs", "ge[x<space>gt", "a\n" + conflictA + "b\nTHEIRS\nc\n", "1 conflict left"},
		{"all", "%<space>gt", "a\ntheirs\nb\nTHEIRS\nc\n", "no conflicts left"},
		{"elsewhere", "<space>go", both, "there is no conflict here: ] x goes to the next one"},
		{"undone", "%<space>gou", both, ""},
		{"again", "]x<space>go]x.", "a\nours 1\nours 2\nb\nOURS\nc\n", "no conflicts left"},
		{"none more", "]x]x]x", both, "there is no other conflict"},
	} {
		e := newTest(t, "#[|]#"+both)
		feed(t, e, strings.ReplaceAll(c.keys, "<space>", " "))
		if got := e.view.doc.text.String(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if c.says != "" && e.status != c.says {
			t.Errorf("%s: it says %q", c.name, e.status)
		}
	}
	e := newTest(t, "#[|]#a\n")
	feed(t, e, " go")
	if e.status != errNoConflicts.Error() {
		t.Errorf("without conflicts it says %q", e.status)
	}
}

func TestConflictAt(t *testing.T) {
	e := newTest(t, "#[|]#a\n"+conflictB+conflictA)
	got := ""
	for line := range lastLine(e.view.doc.text) + 1 {
		got += string(".m<|>"[e.view.doc.ConflictAt(line)])
	}
	if want := ".m<m|m>mm<<m>m"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
}

// Whatever is taken, what is around the conflicts stays, and so do the other conflicts.
func TestSolveAtRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	lines := func(of string) string {
		var sb strings.Builder
		for range r.IntN(4) {
			sb.WriteString(of + string(rune('a'+r.IntN(3))) + "\n")
		}
		return sb.String()
	}
	for range 500 {
		var all, want strings.Builder
		which := r.IntN(4)
		for range r.IntN(5) {
			same, ours, base, theirs := lines(""), lines("o"), lines("b"), lines("t")
			all.WriteString(same + "<<<<<<< x\n" + ours)
			if r.IntN(2) == 0 {
				all.WriteString("||||||| z\n" + base)
			}
			all.WriteString("=======\n" + theirs + ">>>>>>> y\n")
			want.WriteString(same + []string{ours, theirs, ours + theirs, ""}[which])
		}
		e := newTest(t, "#[|]#"+all.String())
		feed(t, e, "% g"+string("otan"[which]))
		if got := e.view.doc.text.String(); got != want.String() {
			t.Fatalf("%q became %q, want %q", all.String(), got, want.String())
		}
	}
}

func TestConflictHints(t *testing.T) {
	has := func(e *Editor) bool {
		e.options.KeyHints = true
		feed(t, e, " g")
		_, hints := e.Hints()
		for _, h := range hints {
			if h.Doc == "Take ours" {
				return true
			}
		}
		return false
	}
	if has(newTest(t, "#[|]#a\n")) {
		t.Error("there is a hint without a conflict")
	}
	if !has(newTest(t, "#[|]#"+conflictA)) {
		t.Error("there is no hint with a conflict")
	}
}

// Spaces at the end of a line stay as both sides have them until it is decided.
func TestSaveWithConflict(t *testing.T) {
	project(t, "a=x  \n"+conflictA)
	e := newTest(t, "#[|]#")
	e.options.TrimWhitespace = true
	if err := e.Open("a"); err != nil {
		t.Fatal(err)
	}
	feed(t, e, ":w!<ret>")
	if got, _ := os.ReadFile("a"); !strings.HasPrefix(string(got), "x  \n<<") {
		t.Errorf("written with a conflict: %q", got)
	}
	feed(t, e, "% go:w<ret>")
	if got, _ := os.ReadFile("a"); string(got) != "x\nours 1\nours 2\n" {
		t.Errorf("written without: %q", got)
	}
}

// conflicted is a repository with a merge that stopped, with a conflict in a.
func conflicted(t *testing.T) {
	t.Helper()
	repository(t, "a=1\n2\n3\n", "b=b\n")
	runGit(t, "switch", "-qc", "other")
	writeTestFile(t, "a", "1\ntheirs\n3\n", 0o644)
	runGit(t, "commit", "-qam", "theirs")
	runGit(t, "switch", "-q", "main")
	writeTestFile(t, "a", "1\nours\n3\n", 0o644)
	runGit(t, "commit", "-qam", "ours")
	runGitFails(t, "merge", "other")
}

func TestStageSolved(t *testing.T) {
	conflicted(t)
	e := gitTest(t, "a")
	staged := func(want string) {
		t.Helper()
		feed(t, e, " gs")
		until(t, e, want, func() bool { return strings.Contains(e.status, want) })
		compared(t, e)
	}
	staged("there still are conflicts in a")
	feed(t, e, "]x gt")
	if e.status != "no conflicts left: space g s stages the file" {
		t.Errorf("it says %q", e.status)
	}
	staged("a staged, its conflicts are solved, but the file itself is not written yet")
	if got := runGit(t, "ls-files", "-u"); got != "" {
		t.Errorf("git still has conflicts: %s", got)
	}
	if got := runGit(t, "show", ":a"); got != "1\ntheirs\n3\n" {
		t.Errorf("git has %q", got)
	}
	feed(t, e, ":w<ret>")
	if got := runGit(t, "status", "--porcelain"); got != "M  a\n" {
		t.Errorf("the status is %q", got)
	}
	if diff.Marked(e.view.doc.text.String()) {
		t.Error("there are marks left")
	}
}
