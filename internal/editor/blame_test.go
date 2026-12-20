package editor

import (
	"os"
	"strings"
	"testing"
)

// blamed asks about the line at the cursor, and returns what the box has.
func blamed(t *testing.T, e *Editor) string {
	t.Helper()
	feed(t, e, " gb")
	until(t, e, "blamed", func() bool { return e.hover != nil || e.statusErr })
	if e.hover == nil {
		msg, _ := e.Status()
		return "error: " + msg
	}
	var sb strings.Builder
	for _, l := range e.hover.lines {
		if l.Code != nil {
			sb.WriteString(l.Code.text.Text(l.From, l.To))
		}
		for _, s := range l.Spans {
			sb.WriteString(s.Text)
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

func wantBlamed(t *testing.T, e *Editor, want ...string) {
	t.Helper()
	got := blamed(t, e)
	for _, w := range want {
		if no, ok := strings.CutPrefix(w, "!"); ok == strings.Contains(got, no) {
			t.Errorf("wanted %q in\n%s", w, got)
		}
	}
}

func TestBlame(t *testing.T) {
	const name = `a "ü` + "\t.go"
	repository(t, "old=1\n2\n3\n")
	commit := func(message string) {
		runGit(t, "add", "-A")
		runGit(t, "commit", "-qm", message)
	}
	writeTestFile(t, "old", "1\ntwo\n3\n", 0o644)
	commit("Spell it\n\nAs numbers are hard.")
	if err := os.Rename("old", name); err != nil {
		t.Fatal(err)
	}
	commit("Move it")
	writeTestFile(t, name, "0\n1\n\tTWO\n3\n", 0o644)
	commit("Shout")
	e := gitTest(t, name)
	e.Resize(100, 40)
	feed(t, e, "ggOnew<esc>4G") // which is not written
	compared(t, e)

	wantBlamed(t, e, "Shout", "s ago", "-two\n+    TWO\n")
	wantBlamed(t, e, "Spell it\n\nAs numbers are hard.", "@@ -2,1 +2,1 @@\n-2\n+two\n", "!Shout")
	wantBlamed(t, e, "+2\n", "!Spell")
	wantBlamed(t, e, "+2\n")
	wantStatus(t, e, "nothing before it")
	feed(t, e, "<esc>") // which begins anew, and so does another line
	wantBlamed(t, e, "Shout")
	feed(t, e, "jk")
	wantBlamed(t, e, "Shout")
	feed(t, e, "<esc>2G")
	wantBlamed(t, e, "Shout", "@@ -0,0 +1,1 @@\n+0\n")
	wantBlamed(t, e, "Shout")
	wantStatus(t, e, "nothing before it")

	feed(t, e, "<esc>gg")
	wantBlamed(t, e, "not committed yet", "+new")
	feed(t, e, "<esc>4Grx")
	wantBlamed(t, e, "not committed yet", "-    TWO\n+x")
	wantBlamed(t, e, "Shout")

	// It is not shown once the user is elsewhere.
	feed(t, e, "<esc>5G gbk")
	settled := e.blamed
	if settled != nil || e.hover != nil {
		t.Error("it waits for what nobody looks at")
	}
}

func TestBlameNothing(t *testing.T) {
	repository(t, "a=1\n"+strings.Repeat("x\n", 50))
	writeTestFile(t, "new", "1\n", 0o644)
	e := gitTest(t, "new")
	e.Resize(100, 60)
	if got := blamed(t, e); got != "error: no commit has this file yet" {
		t.Errorf("it says %s", got)
	}
	feed(t, e, ":open a<ret>30G")
	compared(t, e)
	if got := blamed(t, e); strings.Count(got, "+x") != maxBlamed || strings.Count(got, "…") != 2 {
		t.Errorf("it shows\n%s", got)
	}
}
