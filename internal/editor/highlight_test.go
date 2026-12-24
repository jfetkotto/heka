package editor

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/syntax"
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

// A command that needs the structure takes what is being parsed already, if that is of the text
// as it is.
func TestStructureWaits(t *testing.T) {
	e := newTestIn(t, "go", "package a\nfunc f() {\n\tx(#[1|]#)\n}\n")
	d := e.view.doc
	e.parse(d)
	first := d.structure()
	if first == nil || first != d.structure() {
		t.Fatal("there is no tree, or another one each time")
	}
	select {
	case tree := <-d.syntax.result:
		if tree != first {
			t.Error("it was parsed twice")
		}
		d.syntax.result <- tree
	default:
		t.Error("it did not wait for the one on its way")
	}
	feed(t, e, "iab<esc>") // while that is on its way still
	if tree := d.structure(); tree == first || tree == nil {
		t.Error("the tree is of the text before")
	}
	waitParsed(t, e)
	feed(t, e, "maf")
	if got := e.view.sel.Primary(); d.text.Text(got.From(), got.To()) != "func f() {\n\tx(ab1)\n}" {
		t.Errorf("it selects %q", d.text.Text(got.From(), got.To()))
	}

	// Without a tree to be had it must not wait for ever.
	d.syntax = structure{lang: d.syntax.lang, parsing: true, sinceAsked: unchanged(d.text.Len()), result: make(chan *syntax.Tree, 1)}
	d.syntax.result <- nil
	for range 2 {
		if d.structure() != nil {
			t.Error("there is a tree")
		}
	}
}

// The parser gives up on some texts, which can take it long. They are not parsed again for each
// command, and the next text is not waited for either.
func TestStructureWithoutTree(t *testing.T) {
	e := newTestIn(t, "go", "package a\nfunc f() {\n\tx(#[1|]#)\n}\n")
	d := e.view.doc
	parsing := func() { // which nothing comes of until it is sent
		d.syntax.tree, d.syntax.parsing, d.syntax.asked = nil, true, d.version
		d.syntax.sinceAsked, d.syntax.result = unchanged(d.text.Len()), make(chan *syntax.Tree, 1)
	}
	parsing()
	parsed{d, d.syntax.result, nil, time.Millisecond}.apply(e)
	if d.structure() != nil {
		t.Error("the same text was parsed again")
	}
	feed(t, e, "i2<esc>")
	if d.structure() == nil {
		t.Error("another text was not parsed")
	}
	waitParsed(t, e)

	parsing()
	parsed{d, d.syntax.result, nil, time.Minute}.apply(e)
	feed(t, e, "<A-o>")
	wantStatus(t, e, "could not be made out")
	feed(t, e, "i3<esc>")
	parsing()
	if d.structure() != nil {
		t.Error("there is a tree")
	}
	tree := d.syntax.lang.Parse(d.text, nil, edit.ChangeSet{})
	d.syntax.result <- tree
	if d.structure() != tree {
		t.Error("the tree is there and was not taken")
	}
	parsed{d, d.syntax.result, tree, time.Minute}.apply(e)
	feed(t, e, "i4<esc>")
	if d.structure() == nil {
		t.Error("the text was not parsed, and the one before could be")
	}
}

// The colours of the text before stay where the parser gives up on the text as it is, such as while
// something is open that takes it too much memory. A command that needs the tree has none.
func TestColoursWithoutTree(t *testing.T) {
	e := newTestIn(t, "go", "package a\n\n// note#[\n|]#var x = 12\n")
	d := e.view.doc
	check := func(when, comment string) {
		t.Helper()
		if got := scopesOf(e, "comment") + "," + scopesOf(e, "constant.numeric.integer"); got != comment+",12" {
			t.Errorf("%s: the colours are of %q", when, got)
		}
		feed(t, e, "<A-o>")
		wantStatus(t, e, "could not be made out")
	}
	parsing := func() { // which nothing comes of until it is sent
		d.syntax.parsing, d.syntax.asked = true, d.version
		d.syntax.sinceAsked, d.syntax.result = unchanged(d.text.Len()), make(chan *syntax.Tree, 1)
	}
	first := d.structure()
	feed(t, e, "i more<esc>")
	parsing()
	parsed{d, d.syntax.result, nil, time.Millisecond}.apply(e)
	check("parsed", "// note more")

	feed(t, e, "i again<esc>")
	parsing()
	d.syntax.result <- nil
	check("waited for", "// note more again")
	if d.syntax.tree != first {
		t.Error("it is another tree")
	}

	feed(t, e, "i and<esc>")
	if tree := d.structure(); tree == nil || tree == first {
		t.Error("the next text was not parsed")
	}
	if got := scopesOf(e, "comment"); got != "// note more again and" {
		t.Errorf("the comment is %q", got)
	}
}

// What was being parsed when the file got another name is not taken for what was asked after.
func TestStaleParse(t *testing.T) {
	project(t, "a.go=package a\n")
	e := openTest(t, "a.go")
	d := e.view.doc
	until(t, e, "parsed", func() bool { return !d.syntax.parsing })
	feed(t, e, "i// one<ret><esc>")
	old := parsed{d, d.syntax.result, d.syntax.lang.Parse(d.text, nil, edit.ChangeSet{}), 0}
	feed(t, e, "ggOvar x = \"abcdefgh\"<esc>:move b.go<ret>")
	if !d.syntax.parsing {
		t.Fatal("it is not parsed again")
	}
	e.Handle(old)
	if !d.syntax.parsing || d.syntax.tree != nil {
		t.Error("an old tree is taken")
	}
	until(t, e, "parsed", func() bool { return !d.syntax.parsing })
	want := d.syntax.lang.Parse(d.text, nil, unchanged(d.text.Len())).Spans(0, d.text.Len())
	if got := d.Highlights(0, d.text.Len()); !slices.Equal(got, want) {
		t.Errorf("the colours are %v, want %v", got, want)
	}
}
