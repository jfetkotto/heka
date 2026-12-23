package editor

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// quickTest has a quicklist of what space / finds.
func quickTest(t *testing.T, pattern string, open ...string) *Editor {
	t.Helper()
	e := openTest(t, open...)
	e.Resize(100, 40)
	feed(t, e, " /"+pattern)
	until(t, e, "searched", func() bool { return !e.picker.loading && !e.picker.search.stale })
	feed(t, e, "<C-q>")
	if e.quick == nil {
		t.Fatal(e.Status())
	}
	return e
}

func quickText(e *Editor) string { return e.quick.doc.text.String() }

// quickAt returns what is selected, and where.
func quickAt(e *Editor) string {
	d, r := e.view.doc, e.view.sel.Primary()
	return fmt.Sprintf("%s:%d %s", d.Name(), d.text.Line(r.From())+1, d.text.Text(r.From(), r.To()))
}

func TestQuicklist(t *testing.T) {
	project(t, "a=one\n\tfoo = 1\n", "b=foo\nfoo foo\n", "c=x\n")
	e := quickTest(t, "foo", "c")
	if got, want := quickText(e), "a:2  foo = 1\nb:1  foo\nb:2  foo foo"; got != want {
		t.Fatalf("the list is\n%s\nwant\n%s", got, want)
	}
	if e.picker != nil || e.view.doc.Name() != "c" || len(e.views) != 2 {
		t.Error("the keys are not where they were")
	}
	want := func(place, msg string) {
		t.Helper()
		if got := quickAt(e); got != place {
			t.Errorf("it is at %q, want %q", got, place)
		}
		if got, _ := e.Status(); got != msg {
			t.Errorf("it says %q, want %q", got, msg)
		}
	}
	feed(t, e, "]q")
	want("a:2 foo", "1 of 3")
	feed(t, e, "cbar<esc>]q")
	want("b:1 foo", "2 of 3")
	if got := quickText(e); !strings.HasPrefix(got, "a:2  bar = 1\n") {
		t.Errorf("the list has %q after a change", got)
	}
	// Lines above move what is below.
	feed(t, e, "Onew<ret>new<esc>]q")
	want("b:4 foo", "3 of 3")
	if got := quickText(e); !strings.HasSuffix(got, "b:3  foo\nb:4  foo foo") {
		t.Errorf("the list has %q after lines were added", got)
	}
	feed(t, e, "]q")
	want("b:4 foo", "this is the last of the quicklist")
	feed(t, e, "[Q")
	want("a:2  ", "1 of 3") // after what was typed there
	feed(t, e, "2]q")
	want("b:4 foo", "3 of 3")
	feed(t, e, "<C-o>")
	if e.view.doc.Name() != "a" {
		t.Error("ctrl-o does not go back")
	}

	// In the list itself.
	feed(t, e, " q")
	if e.quickView() != nil {
		t.Error("it is not hidden")
	}
	feed(t, e, "]Q q")
	want("[Quicklist: foo]:3 b:4  foo foo", "")
	feed(t, e, "k<ret>")
	want("b:3 foo", "2 of 3")
	feed(t, e, "<C-w>jd")
	if got := quickText(e); strings.Count(got, "\n") != 1 || strings.Contains(got, "b:3") {
		t.Errorf("without one there are %q", got)
	}
	feed(t, e, "<C-w>k]q")
	want("b:4 foo", "2 of 2")
	feed(t, e, "<C-w>jix<esc>")
	if got := quickText(e); strings.Contains(got, "x") {
		t.Errorf("one can type in it: %q", got)
	}
	feed(t, e, "%d")
	if e.quick != nil || len(e.views) != 1 || e.view.isQuicklist() {
		t.Error("an empty list stays")
	}
	feed(t, e, "]q")
	wantError(t, e, "there is no quicklist")
}

// What is done in the list is not to put a file in its place, or leave it alone.
func TestQuicklistView(t *testing.T) {
	project(t, "a=foo\n", "b=foo\n", "c=x\n")
	for keys, want := range map[string]string{
		":open b<ret>":        "b | [Quicklist: foo]",
		"gn":                  "c | [Quicklist: foo]",
		":vsplit b<ret>":      "c | b | [Quicklist: foo]",
		":hsplit b<ret>":      "c | b | [Quicklist: foo]",
		"<C-w>o":              "c",
		"<C-w>q":              "c",
		":q<ret>":             "c",
		":bc<ret>":            "c",
		"<C-w>k<C-w>q":        "c | [Quicklist: foo]",
		"<C-w>k:bc<ret>":      "[scratch] | [Quicklist: foo]",
		":vsplit<ret><C-w>q":  "c | [Quicklist: foo]",
		":new<ret>":           "[scratch] | [Quicklist: foo]",
		"]q]q":                "b | [Quicklist: foo]",
		"<ret><C-w>j j<ret>":  "a | [Quicklist: foo]",
		":buffer-next<ret>ga": "c | [Quicklist: foo]",
	} {
		e := quickTest(t, "foo", "c")
		feed(t, e, "<C-w>j")
		if !e.view.isQuicklist() {
			t.Fatal("the keys do not go to the list")
		}
		feed(t, e, keys)
		var names []string
		for _, v := range e.views {
			names = append(names, v.doc.Name())
		}
		if got := strings.Join(names, " | "); got != want && !strings.HasPrefix(want, "[scratch]") || len(names) != strings.Count(want, "|")+1 || e.quit {
			t.Errorf("%s leaves %s, want %s (left: %v)", keys, got, want, e.quit)
		}
		if e.fileViews()[0].doc.quick != nil {
			t.Error("a view of files has the list")
		}
	}
	e := quickTest(t, "foo", "c")
	feed(t, e, ":q<ret>")
	if !e.quit {
		t.Error(":q in the only file does not leave heka")
	}
	if v := e.quickView(); v.H != 3 || e.view.H != 37 {
		t.Errorf("the list has %d rows, and the file %d", v.H, e.view.H)
	}
}

func TestQuicklistFiles(t *testing.T) {
	project(t, "a=foo\n", "b=x\nfoo\n", "c=foo\n", "d=x\n")
	e := quickTest(t, "foo", "d")
	os.Remove("a")
	feed(t, e, "]q")
	wantError(t, e, "a")
	writeTestFile(t, "b", "x\nnew\nfoo\n", 0o644) // changed by something else
	feed(t, e, "]q")
	if got := quickAt(e); got != "b:3 foo" {
		t.Errorf("it is at %q", got)
	}
	feed(t, e, "cbar<esc>:w<ret>:bc<ret>")
	feed(t, e, "]q[q")
	if got := quickAt(e); !strings.HasPrefix(got, "b:3 ") {
		t.Errorf("after closing the file it is at %q", got)
	}
	// Another list takes the place of the first.
	feed(t, e, " /new")
	until(t, e, "searched", func() bool { return !e.picker.loading && !e.picker.search.stale })
	feed(t, e, "<C-q>")
	if got := quickText(e); got != "b:2  new" || len(e.views) != 2 {
		t.Errorf("the second list has %q in %d views", got, len(e.views))
	}
	feed(t, e, " f<C-q>")
	wantError(t, e, "only a list of places")
}

func TestQuicklistMarks(t *testing.T) {
	project(t, "a=one\ntwo\nthree\n")
	e := openTest(t, "a")
	e.Resize(100, 30)
	feed(t, e, "jjMbggMa m<C-q>")
	if got := quickText(e); got != "a:1  one\na:3  three" {
		t.Errorf("the list has %q", got)
	}
	// Its places are its own.
	feed(t, e, "<C-w>jd<C-w>k m")
	if len(e.picker.items) != 2 {
		t.Error("a mark is gone")
	}
}

// The places are in the documents that are open, also by the name of a link.
func TestQuicklistOpenByLink(t *testing.T) {
	project(t, "real/a=foo\n", "real/b=foo\n", "real/c=x\n")
	for link, to := range map[string]string{"dir": "real", "name": "real/b"} {
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
	}
	e := quickTest(t, "foo", "real/c", "dir/a", "name")
	feed(t, e, ":open real/c<ret>")
	for range 2 {
		feed(t, e, "]q")
		if got := quickAt(e); got != "dir/a:1 foo" && got != "name:1 foo" {
			t.Errorf("it goes to %s", got)
		}
	}
	if len(e.docs) != 3 {
		t.Errorf("%d documents are open", len(e.docs))
	}
}
