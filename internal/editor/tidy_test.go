package editor

import (
	"os"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

func TestStrayWhitespace(t *testing.T) {
	for _, c := range []struct {
		in, want string
		markdown bool
	}{
		{"", "", false},
		{"a\n\tb c\n", "a\n\tb c\n", false},
		{"a \t\n  \n\tb  \n", "a\n\n\tb\n", false},
		{"a  ", "a", false},
		{"a \r\n\t\r\nb\r\n", "a\r\n\r\nb\r\n", false},
		{"a\n\n \n\n", "a\n", false},
		{"a  \n\n", "a\n", false},
		{"a\n  ", "a\n", false},
		{"a\r\n\r\n", "a\r\n", false},
		{" \n\t\n", "\n", false},
		{"  ", "", false},
		{"é\u00a0\n", "é\u00a0\n", false}, // not one that is typed by mistake
		{"a  \nb \n  \nc   \n\n", "a  \nb\n\nc   \n", true},
	} {
		old := text.New(c.in)
		cs, err := edit.NewChangeSet(old.Len(), strayWhitespace(c.in, c.markdown, true)...)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if got := cs.Apply(old).String(); got != c.want {
			t.Errorf("%q gives %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTrimOnWrite(t *testing.T) {
	script := "#!/bin/sh\n" + strings.Repeat("echo one\n", 2000)
	for _, c := range []struct{ name, in, want string }{
		{"a.go", "a  \n\tb\t\n\n\n", "a\n\tb\n"},
		{"a.txt", "a\nb  ", "a\nb\n"},
		{"a.md", "a  \nb \n", "a  \nb\n"},
		{"a.diff", " \n+a \n", " \n+a \n"},
		{"a.bin", "\x00 \n\n", "\x00 \n\n"},
		{"b.bin", "\x00 a", "\x00 a"}, // which gets no line ending either
		// An archive after the script that unpacks it, with and without a NUL.
		{"a.sh", script + "\x1f\x8b\x00 \n \t\n\n", script + "\x1f\x8b\x00 \n \t\n\n"},
		{"b.sh", script + "\x01\xff \n\xfe ", script + "\x01\xff \n\xfe "},
	} {
		project(t, c.name+"="+c.in)
		e := newTest(t, "#[x|]#")
		e.options.TrimWhitespace = true
		feed(t, e, ":open "+c.name+"<ret>")
		if e.view.doc.hex != nil {
			feed(t, e, ":xxd<ret>")
		}
		feed(t, e, ":w<ret>")
		wantFile(t, c.name, c.want)
		if e.view.doc.Modified() {
			t.Errorf("%s has changes after it was written", c.name)
		}
		feed(t, e, "u")
		if got := e.view.doc.text.String(); got != c.in {
			t.Errorf("u in %s gives %q, want %q", c.name, got, c.in)
		}
	}

	// The cursor stays at what it was on.
	project(t, "a=one  \ntwo  \nthree  \n\n\n")
	e := newTest(t, "#[x|]#")
	e.options.TrimWhitespace = true
	feed(t, e, ":open a<ret>jwl:w<ret>")
	v := e.view
	if line := v.doc.text.Line(v.sel.Primary().Cursor(v.doc.text)); line != 1 {
		t.Errorf("the cursor is in line %d, want 1", line)
	}
	feed(t, e, "ge:w<ret>")

	e.options.TrimWhitespace = false
	if err := os.WriteFile("b", []byte("b  \n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	feed(t, e, ":open b<ret>:w<ret>")
	wantFile(t, "b", "b  \n\n")
}
