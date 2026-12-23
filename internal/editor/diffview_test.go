package editor

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// compareTest compares two texts in a window.
func compareTest(t *testing.T, was, now string, w, h int) *Editor {
	t.Helper()
	e := openTest(t)
	e.Resize(w, h)
	if err := e.compare(fixedDocument("was", "was", was), fixedDocument("now", "now", now)); err != nil {
		t.Fatal(err)
	}
	e.settle()
	return e
}

// side returns what each row of a view has: a line, "/" if it is left empty, or "".
func side(v *View) (out []string) {
	for row := range v.height {
		line := v.LineAt(row)
		switch {
		case v.Filler(row):
			out = append(out, "/")
		case line >= len(strings.SplitAfter(v.doc.text.String(), "\n")) || v.doc.text.LineStart(line) == v.doc.text.Len():
			out = append(out, "")
		default:
			out = append(out, v.doc.text.Text(v.doc.text.LineStart(line), v.doc.text.LineEnd(line)))
		}
	}
	return out
}

func TestCompare(t *testing.T) {
	e := compareTest(t, "1\n2\n3\n4\n5\n", "0\n1\nx\ny\n3\n5\n6\n", 80, 13)
	c := e.view.compared
	if got := strings.Join(side(c.cols[0].view), " "); !strings.HasPrefix(got, "/ 1 2 / 3 4 5 / ") {
		t.Errorf("the left is %s", got)
	}
	if got := strings.Join(side(c.cols[1].view), " "); !strings.HasPrefix(got, "0 1 x y 3 / 5 6 ") {
		t.Errorf("the right is %s", got)
	}
	if e.view != c.cols[1].view || len(e.views) != 2 {
		t.Error("the keys do not go to the right")
	}
	at := func(want int) {
		t.Helper()
		if got := e.view.doc.text.Line(e.cursor(e.view)) + 1; got != want {
			t.Errorf("it is at line %d, want %d", got, want)
		}
	}
	feed(t, e, "gg]g")
	at(3)
	feed(t, e, "]g")
	at(6)
	feed(t, e, "<C-w>h") // beside it
	at(5)
	feed(t, e, "[g")
	at(4)
	feed(t, e, "[g")
	at(2)
	feed(t, e, "kk")
	at(1)
	feed(t, e, "3j")
	at(4)
	feed(t, e, "xd")
	wantError(t, e, "what git has")
	if c.cols[0].doc.text.String() != "1\n2\n3\n4\n5\n" || c.cols[0].doc.Modified() {
		t.Error("it has changed")
	}
}

func TestCompareAtRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	keys := []string{"j", "k", "8j", "9k", "<C-d>", "<C-u>", "<C-f>", "<C-b>", "gg", "ge", "]g", "[g", "zz", "zt", "zb", "<C-w>w", "zj", "zk", "gt", "gb"}
	for round := range 60 {
		var was, now strings.Builder
		for i := range 60 {
			switch r.IntN(12) {
			case 0:
				for n := range r.IntN(40) {
					fmt.Fprintf(&now, "new %d %d\n", i, n)
				}
			case 1:
				for n := range r.IntN(40) {
					fmt.Fprintf(&was, "old %d %d\n", i, n)
				}
			default:
				fmt.Fprintf(&was, "%d\n", i)
				fmt.Fprintf(&now, "%d\n", i)
			}
		}
		e := compareTest(t, was.String(), strings.TrimSuffix(now.String(), "\n"), 80, 6+r.IntN(30))
		c := e.view.compared
		for range 40 {
			key := keys[r.IntN(len(keys))]
			before := e.view.firstRow()
			feed(t, e, key)
			left, right := side(c.cols[0].view), side(c.cols[1].view)
			for i := range left {
				l, r := left[i], right[i]
				same := l == r || l == "/" || r == "/" || strings.HasPrefix(l, "old") || strings.HasPrefix(r, "new")
				if !same || l == "/" && r == "/" {
					t.Fatalf("round %d, after %s from %d row %d has %q beside %q\n%q\n%q", round, key, before, i, l, r, left, right)
				}
			}
			v := e.view
			if row := v.RowOf(v.doc.text.Line(e.cursor(v))); row < 0 || row >= v.height {
				t.Fatalf("round %d, after %s the cursor is on row %d of %d", round, key, row, v.height)
			}
		}
		// Scrolling gets through all of it, however much is left empty.
		for _, key := range []string{"<C-d>", "zj", "<C-f>", "j"} {
			for range 2 {
				feed(t, e, "<C-w>wgg")
				for n := 0; e.view.doc.text.Line(e.cursor(e.view)) < lastLine(e.view.doc.text); n++ {
					if n > 2000 {
						t.Fatalf("round %d: %s does not get to the end", round, key)
					}
					if key == "zj" && e.view.LineAt(e.view.height) >= e.view.doc.text.Lines() {
						break
					}
					feed(t, e, key)
				}
			}
		}
		for _, key := range []string{"<C-u>", "zk", "<C-b>", "k"} {
			feed(t, e, "ge")
			for n := 0; e.view.top > 0; n++ {
				if n > 2000 {
					t.Fatalf("round %d: %s does not get to the start", round, key)
				}
				feed(t, e, key)
			}
		}
	}
}

func TestChangedPart(t *testing.T) {
	for _, c := range [][3]string{
		{"foo(a, b)", "foo(a, c)", "b"}, {"foo(a)", "foo(a, c)", ""}, {"foo(a, c)", "foo(a)", ", c"}, {"xyz", "abc", ""},
		{"aé", "aè", "é"}, {"\tx", "\ty", ""}, {"aa", "aaa", ""}, {"aaa", "aa", "a"},
	} {
		from, to := changedPart(c[0], c[1])
		if got := c[0][from:to]; got != c[2] {
			t.Errorf("%q to %q has %q, want %q", c[1], c[0], got, c[2])
		}
	}
}

func comparing(t *testing.T, e *Editor) {
	t.Helper()
	until(t, e, "compared", func() bool { return e.view.compared != nil || e.statusErr })
}

func TestCompareCommitted(t *testing.T) {
	repository(t, "a=1\n2\n3\n", "b=b\n")
	e := gitTest(t, "a")
	e.Resize(100, 20)
	feed(t, e, " gd")
	until(t, e, "answered", func() bool { return e.status != "" })
	wantStatus(t, e, "nothing has changed")
	feed(t, e, "2Grx gd")
	comparing(t, e)
	c := e.view.compared
	if c.cols[1].doc.Name() != "a" || !strings.HasPrefix(c.cols[0].doc.Name(), "a @ ") {
		t.Errorf("it compares %s and %s", c.cols[0].doc.Name(), c.cols[1].doc.Name())
	}
	// It is the file, to change and stage as anywhere.
	feed(t, e, "ggOnew<esc>")
	if got := strings.Join(side(c.cols[0].view)[:4], " "); got != "/ 1 2 3" {
		t.Errorf("then the left is %s", got)
	}
	gitKeys(t, e, " gs")
	wantIndex(t, "a", "new\n1\n2\n3\n")
	feed(t, e, "ix<esc>u")
	single := func(how, name string) {
		t.Helper()
		if len(e.views) != 1 || len(e.docs) > 2 || e.view.doc.Name() != name || e.view.compared != nil || e.view.fillers != nil {
			t.Errorf("after %s there are %d views, %d documents, and %s", how, len(e.views), len(e.docs), e.view.doc.Name())
		}
	}
	feed(t, e, " gd")
	single("the key", "a")
	for _, how := range []string{":q<ret>", "<C-w>q", "<C-w>h:q<ret>", "<C-w>o", "<C-w>h<C-w>o", "<C-w>h:bc<ret>", "<C-w>h gd"} {
		feed(t, e, " gd")
		comparing(t, e)
		feed(t, e, how)
		single(how, "a")
	}
	feed(t, e, " gd")
	comparing(t, e)
	feed(t, e, ":open b<ret>")
	single("opening another", "b")
	feed(t, e, ":open a<ret>")
	compared(t, e)
	feed(t, e, " gd")
	comparing(t, e)
	feed(t, e, "<C-w>h:open b<ret>")
	if len(e.views) != 2 || e.view.doc.Name() != "b" || e.view.compared != nil || len(e.docs) != 2 {
		t.Errorf("another on the left leaves %d views and %s", len(e.views), e.view.doc.Name())
	}
	feed(t, e, ":open a<ret>")
	compared(t, e)
	feed(t, e, " gd")
	comparing(t, e)
	feed(t, e, "<C-w>v:q<ret>") // another view of it
	feed(t, e, " gd")
	if len(e.docs) != 2 {
		t.Errorf("there are %d documents left", len(e.docs))
	}
}

func TestCompareHistory(t *testing.T) {
	repository(t, "a=1\n2\n3\n")
	writeTestFile(t, "a", "1\nx\n3\n", 0o644)
	runGit(t, "commit", "-qam", "Change it")
	e := gitTest(t, "a")
	e.Resize(100, 20)
	// With the file as it is now, which is there to change.
	feed(t, e, "ggOnew<esc> gh")
	historyShown(t, e)
	feed(t, e, "<down><ret>")
	comparing(t, e)
	if c := e.view.compared; strings.Join(side(c.cols[0].view)[:4], " ") != "/ 1 2 3" || strings.Join(side(c.cols[1].view)[:4], " ") != "new 1 x 3" || c.cols[1].doc.Name() != "a" {
		t.Errorf("it compares %q and %q", side(c.cols[0].view), side(c.cols[1].view))
	}
	wantStatus(t, e, " first")
	feed(t, e, "ggxd")
	if got := e.view.doc.text.String(); got != "1\nx\n3\n" {
		t.Errorf("the file has %q", got)
	}
	feed(t, e, ":q<ret> gh")
	historyShown(t, e)
	feed(t, e, "<ret>")
	until(t, e, "answered", func() bool { return e.status != "" })
	wantStatus(t, e, "the text is the same as in ")

	for i, want := range []string{"/ / /", "1 2 3"} {
		feed(t, e, "ge gh")
		historyShown(t, e)
		feed(t, e, strings.Repeat("<down>", 1-i)+"<A-c><ret>")
		comparing(t, e)
		c := e.view.compared
		if got := strings.Join(side(c.cols[0].view)[:3], " "); got != want {
			t.Errorf("before it there is %s", got)
		}
		if i == 1 {
			wantStatus(t, e, "Change it")
			if got := e.view.doc.text.Line(e.cursor(e.view)); got != 1 {
				t.Errorf("it is at line %d", got+1)
			}
		}
		feed(t, e, "rz")
		wantError(t, e, "what git has")
		feed(t, e, ":q<ret>")
		if len(e.docs) != 1 || len(e.views) != 1 || e.view.doc.Name() != "a" || e.view.doc.text.Line(e.cursor(e.view)) != 2 {
			t.Errorf("it goes back to %s with %d documents", e.view.doc.Name(), len(e.docs))
		}
	}
}

// Without room for another view there is a message, and all is as before.
func TestCompareWithoutRoom(t *testing.T) {
	repository(t, "a=1\n2\n3\n")
	e := gitTest(t, "a")
	e.Resize(18, 20)
	feed(t, e, "2Grx gd")
	comparing(t, e)
	if len(e.views) != 1 || e.view.compared != nil || e.view.doc.Name() != "a" || !e.statusErr {
		t.Errorf("there are %d views, and it says %q", len(e.views), e.status)
	}
}
