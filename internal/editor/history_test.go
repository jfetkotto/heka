package editor

import (
	"os"
	"strings"
	"testing"
)

func historyShown(t *testing.T, e *Editor) string {
	t.Helper()
	until(t, e, "listed", func() bool { return e.picker == nil || !e.picker.loading })
	if e.picker == nil {
		msg, _ := e.Status()
		return "closed: " + msg
	}
	rows, chosen := e.picker.Rows()
	var out []string
	for i, r := range rows {
		who, _, _ := strings.Cut(r.Detail, ", ")
		s := strings.TrimRight(r.Graph, " ") + " " + r.Item
		if who == "here" {
			s += " here"
		}
		if i == chosen {
			s = ">" + s
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

func TestHistory(t *testing.T) {
	repository(t, "old=1\n2\n3\n4\n5\n6\n7\n8\n", "other=1\n")
	commit := func(message string) {
		t.Helper()
		runGit(t, "add", "-A")
		runGit(t, "commit", "-qm", message)
	}
	if err := os.Rename("old", "a.go"); err != nil {
		t.Fatal(err)
	}
	commit("Move it")
	runGit(t, "checkout", "-qb", "side")
	writeTestFile(t, "a.go", "x\n2\n3\n4\n5\n6\n7\n8\n", 0o644)
	commit("On the side\n\nFor a reason.")
	runGit(t, "checkout", "-q", "main")
	writeTestFile(t, "other", "2\n", 0o644)
	commit("Not about it")
	writeTestFile(t, "a.go", "1\n2\n3\n4\n5\n6\n7\ny\n", 0o644)
	commit("On main")
	runGit(t, "merge", "-q", "--no-edit", "side")
	runGit(t, "checkout", "-qb", "later")
	writeTestFile(t, "a.go", "z\n2\n3\n4\n5\n6\n7\ny\n", 0o644)
	commit("Not merged yet")
	runGit(t, "checkout", "-q", "main")

	e := gitTest(t, "a.go")
	e.Resize(140, 40)
	feed(t, e, "3G gh")
	got := historyShown(t, e)
	first := strings.Split(got, "\n")
	if len(first) != 6 || first[0] != "○ Not merged yet" || first[1] != ">●─╮ Merge branch 'side' here" || first[4] != "○─╯ Move it" || !strings.HasPrefix(first[5], "○ ") ||
		strings.Contains(got, "Not about it") {
		t.Fatalf("there is\n%s", got)
	}
	diff := func(of string) string {
		t.Helper()
		until(t, e, "compared", func() bool { lines, _ := e.picker.Diff(); return len(lines) > 1 })
		lines, _ := e.picker.Diff()
		var sb strings.Builder
		for _, l := range lines {
			sb.WriteString(map[DiffKind]string{DiffAdded: "+", DiffRemoved: "-", DiffGap: "~", DiffSame: " "}[l.Kind] + l.Text + "\n")
		}
		if s := sb.String(); strings.Contains(s, of) {
			return s
		}
		t.Errorf("there is no %q in\n%s", of, sb.String())
		return ""
	}
	// First how the text now differs from each.
	if s := diff("Merge"); !strings.Contains(s, "The text now is the same.") {
		t.Errorf("it shows\n%s", s)
	}
	feed(t, e, "Move it")
	if s := diff("Move it"); !strings.HasSuffix(s, "\n\n-1\n+x\n 2\n 3\n 4\n 5\n 6\n 7\n-8\n+y\n") {
		t.Errorf("until now it shows\n%s", s)
	}
	feed(t, e, "<C-u><A-c>")
	e.picker.chosen = 1
	e.settlePicker()
	diff("It merges")
	feed(t, e, "side")
	diff("For a reason.")
	feed(t, e, "<C-u>Move it")
	diff("from old.\n\nThe text is the same.")
	feed(t, e, "<C-u>On the")
	if s := diff("On the side"); !strings.HasSuffix(s, "\n\n-1\n+x\n 2\n 3\n 4\n") {
		t.Errorf("it shows\n%s", s)
	}

	feed(t, e, "<C-v>")
	until(t, e, "open", func() bool { return e.view.doc.path == "" })
	d := e.view.doc
	if !strings.HasPrefix(d.Name(), "a.go @ ") || d.text.String() != "x\n2\n3\n4\n5\n6\n7\n8\n" || d.Language() != "go" || d.Modified() || e.view.doc.text.Line(e.cursor(e.view)) != 2 {
		t.Errorf("%s has %q", d.Name(), d.text)
	}
	feed(t, e, " gh")
	wantError(t, e, "no file yet")
	feed(t, e, ":w<ret>")
	wantError(t, e, "no file name")
}

func TestHistoryNone(t *testing.T) {
	repository(t)
	writeTestFile(t, "a", "1\n", 0o644)
	e := gitTest(t, "a")
	feed(t, e, " gh")
	if got := historyShown(t, e); got != "closed: no commit has this file yet" {
		t.Errorf("it says %s", got)
	}
}

func TestHistoryMark(t *testing.T) {
	repository(t, "old=1\n2\n3\n")
	commit := func(message string) {
		t.Helper()
		runGit(t, "add", "-A")
		runGit(t, "commit", "-qm", message)
	}
	runGit(t, "mv", "old", "a.go")
	commit("Move it")
	for _, s := range []string{"x\n2\n3\n", "x\n2\ny\n", "1\n2\n3\n"} {
		writeTestFile(t, "a.go", s, 0o644)
		commit("Have " + strings.Join(strings.Fields(s), " "))
	}
	e := gitTest(t, "a.go")
	e.Resize(140, 40)
	feed(t, e, " gh")
	historyShown(t, e)
	shows := func(title, end string) {
		t.Helper()
		var got string
		until(t, e, "compared", func() bool { lines, _ := e.picker.Diff(); return len(lines) > 1 })
		lines, _ := e.picker.Diff()
		for _, l := range lines {
			got += map[DiffKind]string{DiffAdded: "+", DiffRemoved: "-", DiffSame: " "}[l.Kind] + l.Text + "\n"
		}
		if !strings.Contains(e.picker.Title, title) || !strings.HasSuffix(got, end) {
			t.Errorf("under %q there is\n%s\nwant %q and\n%s", e.picker.Title, got, title, end)
		}
	}
	marks := func() (out string) {
		rows, _ := e.picker.Rows()
		for _, r := range rows {
			out += r.Mark + "|"
		}
		return out
	}

	// From an old one to newer ones, and the other way round.
	feed(t, e, "<down><down><down>")
	if got := marks(); got != "|||||" {
		t.Errorf("without one the marks are %q", got)
	}
	feed(t, e, "<A-a>")
	if got := marks(); got != "  |  |  |a |  |" {
		t.Errorf("the marks are %q", got)
	}
	shows("alt-a: unmark", "The text is the same.\n")
	feed(t, e, "<up>")
	shows("alt-a: move a", "\n\n-1\n+x\n 2\n 3\n")
	feed(t, e, "<up>")
	shows("Changes from a ", "\n\n-1\n+x\n 2\n-3\n+y\n")
	feed(t, e, "<A-c>")
	shows("Changes in commit (alt-c: from a ", "\n\n x\n 2\n-3\n+y\n")
	feed(t, e, "<A-c>")
	shows("Changes from a ", "\n\n-1\n+x\n 2\n-3\n+y\n")
	feed(t, e, "<A-a><down><down>")
	shows("Changes from a ", "\n\n-x\n+1\n 2\n-y\n+3\n")
	feed(t, e, "<down>")
	shows("Changes from a ", "The file is a.go in a, and old here.\n\n-x\n+1\n 2\n-y\n+3\n")

	// Typing keeps the mark, and taking it away goes back to what there was.
	feed(t, e, "x 2 y")
	if got := marks(); got != "a |" {
		t.Errorf("of those that fit the marks are %q", got)
	}
	feed(t, e, "<A-a>")
	shows("Changes since commit", "\n\n-x\n+1\n 2\n-y\n+3\n")
	feed(t, e, "<A-c><A-a><A-a>")
	shows("Changes in commit (alt-c: since", "\n\n x\n 2\n-3\n+y\n")

	// Side by side.
	feed(t, e, "<A-a><C-u>Move<ret>")
	until(t, e, "side by side", func() bool { return len(e.views) == 2 })
	a, b := e.views[0].doc, e.views[1].doc
	if a.text.String() != "x\n2\ny\n" || b.text.String() != "1\n2\n3\n" || !a.fixed || !b.fixed || !strings.HasPrefix(b.Name(), "a.go @ ") {
		t.Errorf("%s has %q, and %s %q", a.Name(), a.text, b.Name(), b.text)
	}
	if !strings.HasPrefix(e.status, "from ") || !strings.HasSuffix(e.status, " Move it") {
		t.Errorf("it says %q", e.status)
	}
	feed(t, e, ":q<ret> gh")
	historyShown(t, e)
	feed(t, e, "<A-a>Move<ret>")
	until(t, e, "compared", func() bool { return strings.HasPrefix(e.status, "the text is the same in ") })
}
