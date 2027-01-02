package editor

import (
	"os"
	"testing"
	"time"
)

// watchTest opens files that are looked at when the test says so, and not by the clock.
func watchTest(t *testing.T, names ...string) *Editor {
	t.Helper()
	e := openTest(t)
	e.options.AutoReload = true
	e.fileWatcher = &fileWatcher{told: map[*Document]watchedFile{}, wake: make(chan struct{}, 1)}
	for _, name := range names {
		if err := e.Open(name); err != nil {
			t.Fatal(err)
		}
	}
	e.settle()
	return e
}

var changedTimes time.Duration

// changeFile writes a file as another program does, later than all before.
func changeFile(t *testing.T, name, s string) {
	t.Helper()
	writeTestFile(t, name, s, 0o644)
	changedTimes += time.Second
	at := time.Now().Add(changedTimes)
	if err := os.Chtimes(name, at, at); err != nil {
		t.Fatal(err)
	}
}

// lookAtFiles returns what the editor says once it has looked.
func lookAtFiles(e *Editor) string {
	e.status = ""
	e.fileWatcher.look().apply(e)
	return e.status
}

func TestAutoReloadKeepsPendingEncoding(t *testing.T) {
	project(t, "a=old\n")
	e := watchTest(t, "a")
	feed(t, e, "rx:encoding utf-16le<ret>")
	d := e.view.doc
	changeFile(t, "a", "xld\n")
	lookAtFiles(e)
	if !d.Modified() || d.Encoding() != "utf-16le" {
		t.Fatalf("modified %v, encoding %s", d.Modified(), d.Encoding())
	}
	wantError(t, e, "changed on disk")
	changeFile(t, "a", "\xff\xfex\x00l\x00d\x00\n\x00")
	lookAtFiles(e)
	if d.Modified() || d.Encoding() != "utf-16le" {
		t.Fatalf("matching bytes left modified %v, encoding %s", d.Modified(), d.Encoding())
	}
}

func TestAutoReload(t *testing.T) {
	project(t, "a=1\n2\n3\n4\n", "b=b\n")
	e := watchTest(t, "b", "a")
	want := func(text, says string) {
		t.Helper()
		got := lookAtFiles(e)
		if s := e.view.doc.text.String(); s != text || got != says {
			t.Errorf("there is %q and it says %q, want %q and %q", s, got, text, says)
		}
	}
	want("1\n2\n3\n4\n", "")
	// The cursor stays at its line, and all of it is one step to undo.
	feed(t, e, "3G")
	changeFile(t, "a", "0\n1\n2\n3\nfour\n")
	want("0\n1\n2\n3\nfour\n", "a changed on disk, and read again")
	if line := e.view.doc.text.Line(e.cursor(e.view)); line != 3 || e.view.doc.Modified() {
		t.Errorf("it is at line %d, modified: %v", line, e.view.doc.Modified())
	}
	want("0\n1\n2\n3\nfour\n", "")
	feed(t, e, "u")
	if got := e.view.doc.text.String(); got != "1\n2\n3\n4\n" || !e.view.doc.Modified() {
		t.Errorf("undone there is %q", got)
	}

	// What is not written stays, and that is said once for each change.
	const both = "a changed on disk, and here too: :reload! takes what is there, :w! writes what is here"
	changeFile(t, "a", "x\n")
	want("1\n2\n3\n4\n", both)
	want("1\n2\n3\n4\n", "")
	changeFile(t, "a", "y\n")
	want("1\n2\n3\n4\n", both)
	feed(t, e, ":reload!<ret>")
	want("y\n", "")
	// Once both are the same, there is nothing to say.
	feed(t, e, "ggrz")
	changeFile(t, "a", "z\n")
	want("z\n", "")
	if e.view.doc.Modified() {
		t.Error("it is modified")
	}

	// Not while typing.
	feed(t, e, "i")
	changeFile(t, "a", "new\n")
	want("z\n", "")
	feed(t, e, "<esc>")
	want("new\n", "a changed on disk, and read again")

	// Its own writing is nothing new.
	feed(t, e, "ggrN:w<ret>")
	want("New\n", "")

	os.Remove("a")
	want("New\n", "a deleted on disk: :w writes it again")
	want("New\n", "")
	changeFile(t, "a", "back\n")
	want("back\n", "a changed on disk, and read again")

	changeFile(t, "a", "1\n")
	changeFile(t, "b", "1\n")
	want("1\n", "2 files changed on disk, and read again")

	e.options.AutoReload = false
	e.settle()
	changeFile(t, "a", "2\n")
	want("1\n", "")
}

// A cursor in what is replaced stays in its line and column, as far as there are such.
func TestReloadKeepsPlace(t *testing.T) {
	project(t, "a=1\n")
	for _, c := range []struct {
		was, now  string
		at        string
		line, col int
	}{
		{"1\nab\ncde\nfgh\n9\n", "1\nAB\nCDE\nFGH\n9\n", "3Gll", 2, 2},
		{"1\nab\ncde\nfgh\n9\n", "0\n1\nAB\nCDE\nFGH\n9\n", "3Gl", 3, 1},
		{"1\nab\ncde\nfgh\n9\n", "1\nX\n9\n", "4Gll", 1, 1},
		{"1\nab\ncde\n9\n", "1\n9\n", "3Gl", 1, 1},
		{"1\nab\n9\n", "", "2G", 0, 0},
		{"1\nab", "1\nAB", "2Gl", 1, 1},
	} {
		changeFile(t, "a", c.was)
		e := watchTest(t, "a")
		feed(t, e, c.at)
		changeFile(t, "a", c.now)
		lookAtFiles(e)
		d, at := e.view.doc, e.cursor(e.view)
		if line, col := d.text.Line(at), Column(d.text, at, tabWidth); d.text.String() != c.now || line != c.line || col != c.col {
			t.Errorf("%q to %q: it is at %d:%d, want %d:%d", c.was, c.now, line, col, c.line, c.col)
		}
	}
}

// What is written, read or closed between the look and the news of it is left alone.
// To undo that the file was read again, by something else in another encoding, is to have the old
// one too: the text would be written as it never was, or could not be written at all.
func TestReloadOtherEncoding(t *testing.T) {
	const latin, utf8, utf16 = "caf\xe9\n", "café 漢\n", "\xff\xfea\x00\n\x00"
	for _, texts := range [][]string{{latin, utf8}, {utf8, latin}, {utf16, "b\n"}, {latin, utf8, latin + "x\n", utf16}} {
		for _, by := range []string{"heka", "user"} {
			project(t, "a="+texts[0])
			e := watchTest(t, "a")
			for _, s := range texts[1:] {
				changeFile(t, "a", s)
				if by == "user" {
					feed(t, e, ":reload<ret>")
				} else {
					lookAtFiles(e)
				}
			}
			for _, x := range []struct {
				key  string
				step int
			}{{"u", -1}, {"U", 1}} {
				at := 0
				if x.key == "u" {
					at = len(texts) - 1
				}
				for at += x.step; at >= 0 && at < len(texts); at += x.step {
					feed(t, e, x.key+":w<ret>")
					if got := onDisk(t, "a"); got != texts[at] {
						t.Errorf("%q, read again by %s: %s goes to %q, want %q: %s", texts, by, x.key, got, texts[at], e.status)
					}
				}
			}
		}
	}
}

func TestAutoReloadLate(t *testing.T) {
	project(t, "a=1\n", "b=b\n")
	for _, keys := range []string{"ggrx:w!<ret>", ":reload<ret>", ":open b<ret>:bc<ret>"} {
		changeFile(t, "a", "1\n")
		e := watchTest(t, "b", "a")
		changeFile(t, "a", "2\n")
		news := e.fileWatcher.look()
		feed(t, e, keys)
		before := e.view.doc.text.String()
		news.apply(e)
		if keys != ":open b<ret>:bc<ret>" && e.view.doc.text.String() != before {
			t.Errorf("after %s there is %q, want %q", keys, e.view.doc.text.String(), before)
		}
	}
}

// All together, with the clock.
func TestAutoReloadByItself(t *testing.T) {
	project(t, "a=1\n")
	e := openTest(t)
	e.options.AutoReload = true
	if err := e.Open("a"); err != nil {
		t.Fatal(err)
	}
	e.settle()
	changeFile(t, "a", "2\n")
	until(t, e, "read again", func() bool { return e.view.doc.text.String() == "2\n" })
	changeFile(t, "a", "3\n")
	e.Focus()
	until(t, e, "read again", func() bool { return e.view.doc.text.String() == "3\n" })
}

func TestAutoReloadAfterMove(t *testing.T) {
	for _, replaced := range []bool{false, true} {
		project(t, "a=old\n")
		e := watchTest(t, "a")
		// The worker can still be looking at the old path during the move.
		if err := e.moveFile("b", false); err != nil {
			t.Fatal(err)
		}
		if replaced {
			changeFile(t, "a", "unrelated\n")
		}
		news := e.fileWatcher.look()
		if len(news) != 1 {
			t.Fatal("expected news of the old path")
		}
		e.settle()
		e.status = ""
		news.apply(e)
		if got := e.view.doc.text.String(); got != "old\n" || e.status != "" {
			t.Errorf("after stale news b has %q, status %q", got, e.status)
		}
		changeFile(t, "b", "current\n")
		lookAtFiles(e)
		if got := e.view.doc.text.String(); got != "current\n" {
			t.Errorf("the new path has %q", got)
		}
	}
}
