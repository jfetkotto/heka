package editor

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// waitParsed handles messages until nothing is being parsed.
func waitParsed(t *testing.T, e *Editor) {
	t.Helper()
	for e.view.doc.syntax.parsing {
		select {
		case m := <-e.Messages():
			e.Handle(m)
		case <-time.After(20 * time.Second):
			t.Fatal("parsing takes for ever")
		}
	}
}

// scopesOf returns the parts of the text that have a scope, or one in it.
func scopesOf(e *Editor, scope string) string {
	d := e.view.doc
	var out []string
	for _, s := range d.Highlights(0, d.text.Len()) {
		if strings.HasPrefix(s.Scope, scope) {
			out = append(out, d.text.Text(s.From, s.To))
		}
	}
	return strings.Join(out, " ")
}

func TestHighlightsFollowEdits(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.go")
	writeTestFile(t, file, "package a\n\n// note\nvar x = 12\n", 0o644)
	e := openTest(t, file)
	check := func(when, comment, number string) {
		t.Helper()
		if got := scopesOf(e, "comment"); got != comment {
			t.Errorf("%s: comments are %q, want %q", when, got, comment)
		}
		if got := scopesOf(e, "constant.numeric.integer"); got != number {
			t.Errorf("%s: numbers are %q, want %q", when, got, number)
		}
	}
	check("before parsing", "", "")
	waitParsed(t, e)
	check("parsed", "// note", "12")

	// Nothing is taken in of what the parser says, and it still fits.
	feed(t, e, "jjA more<esc>jglhi9")
	check("before parsing again", "// note more", "12")
	waitParsed(t, e)
	check("parsed again", "// note more", "912")
	feed(t, e, "<esc>%d")
	check("all deleted", "", "")
	waitParsed(t, e)
	feed(t, e, "u")
	waitParsed(t, e)
	check("undone", "// note more", "912")
}

func TestLanguageFollowsName(t *testing.T) {
	dir := t.TempDir()
	e := openTest(t)
	feed(t, e, "i{\"a\": 1}<esc>")
	e.fail(e.runTyped("w " + filepath.Join(dir, "x.json")))
	if got := e.view.doc.Language(); got != "json" {
		t.Fatalf("language is %q", got)
	}
	e.fail(e.runTyped("w " + filepath.Join(dir, "x.yaml"))) // while it parses
	waitParsed(t, e)
	if got := scopesOf(e, "constant.numeric.integer"); got != "1" {
		t.Errorf("numbers are %q", got)
	}
}
