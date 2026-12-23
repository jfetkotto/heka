package editor

import (
	"fmt"
	"math/rand/v2"
	"strconv"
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

// differing returns two texts, each with some lines that the other does not have.
func differing(r *rand.Rand) (was, now string) {
	var a, b strings.Builder
	for i := range 60 {
		switch r.IntN(12) {
		case 0:
			for n := range r.IntN(40) {
				fmt.Fprintf(&b, "new %d %d\n", i, n)
			}
		case 1:
			for n := range r.IntN(40) {
				fmt.Fprintf(&a, "old %d %d\n", i, n)
			}
		default:
			fmt.Fprintf(&a, "%d\n", i)
			fmt.Fprintf(&b, "%d\n", i)
		}
	}
	return a.String(), strings.TrimSuffix(b.String(), "\n")
}

// wantBeside checks that what is the same in both is side by side, and the cursor in sight.
func wantBeside(t *testing.T, e *Editor, when string) {
	t.Helper()
	c := e.view.compared
	left, right := side(c.cols[0].view), side(c.cols[1].view)
	for i := range left {
		l, r := left[i], right[i]
		same := l == r || l == "/" || r == "/" || strings.HasPrefix(l, "old") || strings.HasPrefix(r, "new")
		if !same || l == "/" && r == "/" {
			t.Fatalf("%s row %d has %q beside %q\n%q\n%q", when, i, l, r, left, right)
		}
	}
	v := e.view
	if row := v.RowOf(v.doc.text.Line(e.cursor(v))); row < 0 || row >= v.height {
		t.Fatalf("%s the cursor is on row %d of %d", when, row, v.height)
	}
}

func TestCompareAtRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	keys := []string{"j", "k", "8j", "9k", "<C-d>", "<C-u>", "<C-f>", "<C-b>", "gg", "ge", "]g", "[g", "zz", "zt", "zb", "<C-w>w", "zj", "zk", "gt", "gb"}
	for round := range 60 {
		was, now := differing(r)
		e := compareTest(t, was, now, 80, 6+r.IntN(30))
		for range 40 {
			key := keys[r.IntN(len(keys))]
			before := e.view.firstRow()
			feed(t, e, key)
			wantBeside(t, e, fmt.Sprintf("round %d, after %s from %d", round, key, before))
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

// One side can be changed all the while, and a search that is left changes nothing.
func TestCompareChangedAtRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	moves := []string{"j", "8j", "9k", "<C-d>", "<C-b>", "gg", "ge", "]g", "[g", "zt", "zb", "<C-w>w", "5zj", "5zk"}
	changes := []string{"xd", "5xd", "ggxxxd", "ge3xd", "u", "3u", "U", " gf", "ggxx gf", "Inew<ret><esc>", "ggInew<ret>new<ret><esc>", "geInew<ret><esc>", "%d", "% gf"}
	for round := range 60 {
		was, now := differing(r)
		e := compareTest(t, was, now+"\n", 80, 6+r.IntN(30))
		file := e.view
		file.doc.fixed = false
		did := ""
		for range 60 {
			key := moves[r.IntN(len(moves))]
			switch n := r.IntN(6); {
			case n < 2 && e.view == file:
				key = changes[r.IntN(len(changes))]
			case n == 2:
				key = "/" + strconv.Itoa(r.IntN(60)) + "<esc>"
			}
			did += " " + key
			row, line := e.view.firstRow(), e.view.doc.text.Line(e.cursor(e.view))
			feed(t, e, key)
			wantBeside(t, e, fmt.Sprintf("round %d, after%s", round, did))
			if now := e.view.firstRow(); key[0] == '/' && (now != row || e.view.doc.text.Line(e.cursor(e.view)) != line) {
				t.Fatalf("round %d, after%s it is scrolled to %d, not %d", round, did, now, row)
			}
		}
	}
}

// What is left empty above the first line can go while it is in sight, or while the view is
// elsewhere to show a match.
func TestCompareLosesRows(t *testing.T) {
	ten := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"
	var long, short strings.Builder
	for i := range 100 {
		fmt.Fprintf(&long, "%d\n", i)
		if i < 60 || i >= 70 {
			fmt.Fprintf(&short, "%d\n", i)
		}
	}
	for _, c := range []struct{ name, was, now, keys, left, right string }{
		{"deleted, and back again", ten, ten + "11\n", "ggxxxdu", "1 2 3 4 5 6 7 8 9 10 /", "1 2 3 4 5 6 7 8 9 10 11"},
		{"taken from the other side", ten, "7\n8\n9\n10\n", "gg gf", "1 2 3 4 5 6 7 8 9 10", "1 2 3 4 5 6 7 8 9 10"},
		{"typed in an empty file", "", ten, "<C-w>hia<esc>", "a / / / / / / / / /", "1 2 3 4 5 6 7 8 9 10"},
		{"a match below them", long.String(), short.String(), "gg8j/79<esc>", "0 1 2 3 4 5 6 7 8 9 10", "0 1 2 3 4 5 6 7 8 9 10"},
		{"a match elsewhere", long.String(), short.String(), "gg65jzt5zk/3<esc>", "65 66 67 68 69 70 71 72", "/ / / / / 70 71 72"},
	} {
		t.Run(c.name, func(t *testing.T) {
			project(t)
			writeTestFile(t, "a", c.was, 0o644)
			writeTestFile(t, "b", c.now, 0o644)
			e := diffTest(t, "a b")
			feed(t, e, c.keys)
			for i, want := range []string{c.left, c.right} {
				if got := strings.Join(side(e.view.compared.cols[i].view), " "); !strings.HasPrefix(got, want+" ") {
					t.Errorf("column %d is\n%s\nwant\n%s", i, got, want)
				}
			}
		})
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

// A document that cannot be changed is never in insert mode, by whatever goes there elsewhere.
func TestNoInsertInFixed(t *testing.T) {
	for _, keys := range []string{"i", "a", "I", "A", "o", "O", "c", "zf", "jzf", "gezf"} {
		e := newTest(t, "#[|]#")
		e.options.Folding = allFolds
		e.showIn(e.view, fixedDocument("[x]", "", "a long line\na\n"))
		e.settle()
		feed(t, e, keys)
		wantError(t, e, "this is what git has")
		if n := e.view.doc.text.Len(); e.mode != Normal || e.view.sel.Primary().To() > n {
			t.Errorf("%s leaves the selection at %+v of %d bytes, in mode %v", keys, e.view.sel.Primary(), n, e.mode)
		}
		feed(t, e, "l")
	}
	e := explorerTest(t)
	feed(t, e, "i")
	wantError(t, e, "the tree itself is no text")
	if e.mode != Normal {
		t.Errorf("the explorer is in mode %v", e.mode)
	}
	project(t, "a=one\n")
	e = quickTest(t, "one", "a")
	feed(t, e, "<C-w>jo")
	wantError(t, e, "the list itself is no text")
	if e.mode != Normal {
		t.Errorf("the quicklist is in mode %v", e.mode)
	}
}
