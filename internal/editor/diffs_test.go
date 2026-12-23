package editor

import (
	"os"
	"strings"
	"testing"
)

// diffTest does what heka diff does with some arguments.
func diffTest(t *testing.T, args string) *Editor {
	t.Helper()
	e := openTest(t)
	e.options.Git = true
	e.Resize(100, 20)
	d, err := FindDiff(t.Context(), ".", strings.Fields(args))
	if err != nil {
		t.Fatal(err)
	}
	d.Alone = true
	if err := e.ShowDiff(d); err != nil {
		t.Fatal(err)
	}
	return e
}

func sidesOf(e *Editor) string {
	var out []string
	for _, x := range e.view.compared.cols {
		out = append(out, x.doc.Name()+"="+x.doc.text.String())
	}
	return strings.Join(out, " | ")
}

func TestDiffFiles(t *testing.T) {
	project(t, "a=1\n2\n", "b=1\n3\n", "same=1\n2\n", "bin=\x00")
	e := diffTest(t, "a b")
	if got := sidesOf(e); got != "a=1\n2\n | b=1\n3\n" {
		t.Errorf("there is %s", got)
	}
	if line := e.view.doc.text.Line(e.cursor(e.view)); line != 1 {
		t.Errorf("it is at line %d", line)
	}
	feed(t, e, " gp:q<ret>")
	wantError(t, e, "not written: a")
	if e.quit {
		t.Fatal("it left")
	}
	feed(t, e, "<C-w>h:w<ret>:q<ret>")
	if got, _ := os.ReadFile("a"); string(got) != "1\n3\n" || !e.quit {
		t.Errorf("a has %q, left: %v", got, e.quit)
	}

	// git has this for a file that is not there.
	e = diffTest(t, os.DevNull+" b")
	if got := sidesOf(e); got != os.DevNull+"= | b=1\n3\n" {
		t.Errorf("there is %s", got)
	}
	feed(t, e, ":q<ret>")
	if !e.quit {
		t.Error("it is still there")
	}
	e = diffTest(t, "a "+os.DevNull)
	if got := sidesOf(e); !strings.HasSuffix(got, "| "+os.DevNull+"=") {
		t.Errorf("there is %s", got)
	}

	writeTestFile(t, "same", "1\n3\n", 0o644)
	diffTest(t, "b same")
	if _, err := FindDiff(t.Context(), ".", []string{"a", "./a"}); err == nil {
		t.Error("a file is compared to itself")
	}
	if _, err := FindDiff(t.Context(), ".", []string{".", t.TempDir()}); err == nil || !strings.Contains(err.Error(), "not directories") {
		t.Errorf("directories give %v", err)
	}
	d, err := FindDiff(t.Context(), ".", []string{"a", "bin"})
	if err != nil {
		t.Fatal(err)
	}
	e = openTest(t)
	if err := e.ShowDiff(d); err != nil || e.view.doc.hex == nil {
		t.Errorf("what is not text gives %v", err)
	}
}

func TestDiffVersions(t *testing.T) {
	repository(t, "a=1\n2\n", "b=b\n", "gone=g\n")
	runGit(t, "tag", "v1")
	writeTestFile(t, "a", "1\n3\n", 0o644)
	runGit(t, "commit", "-qam", "two")

	e := diffTest(t, "v1 HEAD") // the only one that differs
	comparing(t, e)
	if got := sidesOf(e); got != "a @ v1=1\n2\n | a @ HEAD=1\n3\n" {
		t.Errorf("there is %s", got)
	}
	feed(t, e, " gp")
	wantError(t, e, "what git has")
	feed(t, e, ":q<ret>")
	if !e.quit {
		t.Error("it is still there")
	}

	os.Remove("gone")
	writeTestFile(t, "b", "B\n", 0o644)
	e = diffTest(t, "v1")
	p := e.picker
	if p == nil || strings.Join(p.items, " ") != "a b gone" || strings.Join(p.details, ", ") != "+1 -1, +1 -1, deleted  +0 -1" {
		t.Fatalf("the list is %v", p)
	}
	until(t, e, "shown", func() bool { return len(p.diff(0)) == 3 })
	feed(t, e, "<ret>")
	comparing(t, e)
	// Now is the file itself.
	if got := sidesOf(e); got != "a @ v1=1\n2\n | a=1\n3\n" {
		t.Errorf("there is %s", got)
	}
	feed(t, e, " gf:w<ret>:q<ret>")
	if got, _ := os.ReadFile("a"); string(got) != "1\n2\n" || e.quit || len(e.views) != 1 {
		t.Errorf("a has %q, left: %v", got, e.quit)
	}
	listed := func() *Picker {
		t.Helper()
		until(t, e, "listed", func() bool { return e.picker != nil || e.statusErr })
		if e.picker == nil {
			t.Fatal(e.status)
		}
		return e.picker
	}
	feed(t, e, ":diff<ret>") // the same once more, of which less is left
	if got := strings.Join(listed().items, " "); got != "b gone" {
		t.Errorf("the list is %s", got)
	}
	feed(t, e, "<down><ret>")
	comparing(t, e)
	if got := sidesOf(e); got != "gone @ v1=g\n | gone @ now (not there)=" {
		t.Errorf("there is %s", got)
	}
	feed(t, e, ":q<ret>")
	feed(t, e, ":diff v1 -- a<ret>")
	until(t, e, "answered", func() bool { return strings.Contains(e.status, "nothing") })
	wantStatus(t, e, "nothing differs between now and v1")
	feed(t, e, ":diff nope<ret>")
	until(t, e, "answered", func() bool { return e.statusErr })
	wantError(t, e, "there is no file, branch, tag or commit nope")
	feed(t, e, ":diff a b<ret>")
	comparing(t, e)
	if got := sidesOf(e); got != "a=1\n2\n | b=B\n" {
		t.Errorf("there is %s", got)
	}
	feed(t, e, ":q<ret>")
	if e.quit || len(e.views) != 1 {
		t.Error("closing it did not just close it")
	}
}

// Going through the list reads one file at a time, and at the end the one that is chosen.
func TestDiffsOneAtATime(t *testing.T) {
	repository(t, "a=1\n", "b=1\n", "c=1\n", "d=1\n")
	runGit(t, "tag", "v1")
	for _, f := range []string{"a", "b", "c", "d"} {
		writeTestFile(t, f, "2\n", 0o644)
	}
	e := diffTest(t, "v1")
	p := e.picker
	if p == nil || len(p.items) != 4 {
		t.Fatalf("the list is %v", p)
	}
	feed(t, e, "<down><down><down>")
	until(t, e, "shown", func() bool { return len(p.diff(3)) == 2 })
	if got := p.diff(1); len(got) != 1 || got[0].Text != "" {
		t.Errorf("one that was gone past is read too: %v", got)
	}
	feed(t, e, "<up><up>")
	until(t, e, "shown", func() bool { return len(p.diff(1)) == 2 })
}
