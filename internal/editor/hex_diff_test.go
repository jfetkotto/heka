package editor

import (
	"math/rand/v2"
	"os"
	"strings"
	"testing"
)

// bytesOf returns what the two sides of a comparison in hex have.
func bytesOf(t *testing.T, e *Editor) (a, b string) {
	t.Helper()
	c := e.view.compared
	if c == nil {
		msg, _ := e.Status()
		t.Fatalf("nothing is compared: %s", msg)
	}
	x, y := c.cols[0].doc.hex, c.cols[1].doc.hex
	if x == nil || y == nil {
		t.Fatal("it is not compared in hex")
	}
	if x.layout != y.layout {
		t.Errorf("one side has %s, and the other %s", x.layout, y.layout)
	}
	return string(x.data), string(y.data)
}

func TestDiffHex(t *testing.T) {
	project(t, "a=0123456789abcdef\x00123456789abcdef0123", "b=0123456789abcdef\x0012X456789abcdeY0123")
	e := diffTest(t, "a b")
	bytesOf(t, e)
	c := e.view.compared
	if n := e.view.doc.hex.layout.Row; n != 8 {
		t.Errorf("there are %d bytes in a row, and two of 16 have no room", n)
	}
	if h := c.cols[0].hunks; len(h) != 1 || h[0].A != 2 || h[0].AEnd != 4 {
		t.Errorf("the hunks are %v", h)
	}
	marked := func() string {
		var out []string
		d, _ := e.view.Differs(2)
		for _, p := range d.Parts {
			out = append(out, e.view.doc.text.Text(p.From(), p.To()))
		}
		return strings.Join(out, " ")
	}
	if at := e.view.sel.Primary().Cursor(e.view.doc.text); e.view.doc.text.Text(at, at+2) != "58" {
		t.Errorf("the cursor is at %d, and not on what differs", at)
	}
	if got := marked(); got != "58 X" {
		t.Errorf("%q is marked", got)
	}

	feed(t, e, ":xxd -c 4 -e<ret>")
	bytesOf(t, e)
	if h := c.cols[0].hunks; len(h) != 2 {
		t.Errorf("in another layout the hunks are %v", h)
	}
	feed(t, e, ":xxd<ret>")
	wantError(t, e, "not while it is compared")
	feed(t, e, "gg]g gf:w<ret>")
	if got := onDisk(t, "b"); got != "0123456789abcdef\x00123456789abcdeY0123" {
		t.Errorf("taking the first change gives %q", got)
	}
	if at := e.cursor(e.view); e.view.doc.text.Line(at) != c.cols[0].hunks[0].B-3 {
		t.Errorf("after it the cursor is in row %d", e.view.doc.text.Line(at))
	}
	feed(t, e, "]g gp")
	if a, b := bytesOf(t, e); a != b || !e.docs[0].Modified() && !e.docs[1].Modified() {
		t.Errorf("there is %q and %q", a, b)
	}
	if len(c.cols[0].hunks) != 0 {
		t.Errorf("%v still differs", c.cols[0].hunks)
	}
}

func TestDiffHexSizes(t *testing.T) {
	row := func(s string) string { return strings.Repeat(s, 8) }
	project(t, "a=\x00"+row("a")+row("b")+row("c")+row("d"), "b=\x00"+row("a")+row("b")+"12345678"+row("c")+row("d"), "c=text\n", "d=\x00")
	e := diffTest(t, "a b")
	if msg, _ := e.Status(); msg != "the sizes differ: 33 and 41 bytes" {
		t.Errorf("it says %q", msg)
	}
	if h := e.view.compared.cols[0].hunks; len(h) != 1 || h[0].AEnd-h[0].A > 1 {
		t.Errorf("the hunks are %v", h)
	}
	feed(t, e, " gf")
	if a, b := bytesOf(t, e); a != b {
		t.Errorf("there is %q and %q", a, b)
	}

	// A text beside what is not one is in hex for as long.
	e = diffTest(t, "d c")
	bytesOf(t, e)
	feed(t, e, "rf gd")
	if d := e.view.doc; d.hex != nil || d.text.String() != "\xf4ext\n" && d.text.String() != "ôext\n" || !d.Modified() {
		t.Errorf("after it there is %q, in hex: %v", d.text, d.hex != nil)
	}
	feed(t, e, "u")
	if d := e.view.doc; d.text.String() != "text\n" || d.Modified() {
		t.Errorf("undo gives %q", d.text)
	}
	e = diffTest(t, "d "+os.DevNull)
	if a, b := bytesOf(t, e); a != "\x00" || b != "" {
		t.Errorf("there is %q and %q", a, b)
	}
}

// Whatever two files have, all changes taken from one make the other of it.
func TestDiffHexAtRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	some := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(r.IntN(256))
		}
		return string(b)
	}
	for round := range 150 {
		was := "\x00" + some(r.IntN(200))
		now := was
		for range 1 + r.IntN(4) {
			at := 1 + r.IntN(len(now))
			end := min(at+r.IntN(20), len(now))
			with := some(end - at)
			if round%2 == 0 {
				with = some(r.IntN(20))
			}
			now = now[:at] + with + now[end:]
		}
		project(t, "a="+was, "b="+now)
		e := diffTest(t, "a b")
		key, want := " gf", was
		if round%3 == 0 {
			key, want = " gp", now
		}
		feed(t, e, "%"+key)
		if a, b := bytesOf(t, e); a != want || b != want {
			t.Fatalf("round %d: %s of %q and %q gives %q and %q", round, key, was, now, a, b)
		}
		if h := e.view.compared.cols[0].hunks; len(h) != 0 {
			t.Fatalf("round %d: %v still differs", round, h)
		}
		feed(t, e, ":wa<ret>")
		if a, b := onDisk(t, "a"), onDisk(t, "b"); a != want || b != want {
			t.Fatalf("round %d: wrote %q and %q, want %q", round, a, b, want)
		}
	}
}

func TestDiffHexVersions(t *testing.T) {
	repository(t, "a=\x00\x81\xfeabc", "b=b\n")
	runGit(t, "tag", "v1")
	writeTestFile(t, "a", "\x00\x81\xfeXbc", 0o644)
	runGit(t, "commit", "-qam", "two")
	e := diffTest(t, "v1 HEAD")
	comparing(t, e)
	if a, b := bytesOf(t, e); a != "\x00\x81\xfeabc" || b != "\x00\x81\xfeXbc" {
		t.Errorf("there is %q and %q", a, b)
	}
	feed(t, e, ":q<ret>")
	if !e.quit {
		t.Error("it is still there")
	}

	// From the file itself, and back to how it was shown.
	writeTestFile(t, "a", "\x00\x81\xfeXbcd", 0o644)
	e = openTest(t, "a")
	layout := e.view.doc.hex.layout
	feed(t, e, " gd")
	comparing(t, e)
	if a, b := bytesOf(t, e); a != "\x00\x81\xfeXbc" || b != "\x00\x81\xfeXbcd" {
		t.Errorf("there is %q and %q", a, b)
	}
	feed(t, e, " gd")
	if h := e.view.doc.hex; e.view.compared != nil || h == nil || h.layout != layout {
		t.Error("it is not as before")
	}
	writeTestFile(t, "a", "\x00\x81\xfeXbc", 0o644)
	feed(t, e, ":reload<ret> gd")
	until(t, e, "said", func() bool { m, _ := e.Status(); return m == "nothing has changed since the last commit" })

	// The list has the rows that differ.
	writeTestFile(t, "b", "B\n", 0o644)
	e = diffTest(t, "v1")
	p := e.picker
	if p == nil || strings.Join(p.details, ", ") != "not text, +1 -1" {
		t.Fatalf("the list is %v", p)
	}
	until(t, e, "shown", func() bool { return len(p.diff(0)) == 2 })
	if l := p.diff(0); !strings.Contains(l[0].Text, "0081 fe61 6263") || !strings.Contains(l[1].Text, "0081 fe58 6263") {
		t.Errorf("it shows %v", l)
	}
}

// A file that is compared as a text stays one, whatever it is compared with in another view.
func TestDiffHexInOtherView(t *testing.T) {
	for _, keys := range []string{
		"<C-w>s:open c<ret>:xxd<ret>:diff a c<ret>",
		"<C-w>s:open bin<ret>:diff a bin<ret>",
	} {
		project(t, "a=one\ntwo\nthree\n", "b=one\n2\nthree\n", "c=one\n3\n", "bin=one\x00\x01\x02")
		e := openTest(t, "a")
		e.Resize(170, 40)
		feed(t, e, ":diff a b<ret>")
		comparing(t, e)
		feed(t, e, keys)
		until(t, e, "refused", func() bool { _, isErr := e.Status(); return isErr })
		wantError(t, e, "a: not while it is compared")
		for _, d := range e.docs {
			if name := d.Name(); (d.hex != nil) != (name == "c" || name == "bin") {
				t.Errorf("after %s %s is in hex: %v", keys, name, d.hex != nil)
			}
		}
		n := 0
		for _, v := range e.views {
			if v.compared != nil {
				n++
			}
		}
		if n != 2 {
			t.Errorf("after %s %d views are compared, not those of a and b", keys, n)
		}
		feed(t, e, "<C-w>w<C-w>w]g:q<ret>")
	}
}
