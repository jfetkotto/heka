package editor

import (
	"strings"
	"testing"
)

// A file keeps its encoding, whatever is done to it.
func TestEncodings(t *testing.T) {
	for _, c := range []struct{ name, data, text, want string }{
		{"windows-1252", "5 \xb5s\n", "5 µs\n", "5 \xb5s\xe9\n"},
		{"utf-8-bom", "\xef\xbb\xbfab\n", "ab\n", "\xef\xbb\xbfabé\n"},
		{"utf-16le", "\xff\xfea\x00\n\x00", "a\n", "\xff\xfea\x00\xe9\x00\n\x00"},
		{"utf-8", "ab\n", "ab\n", "abé\n"},
		{"utf-8", "µ \xb5\n", "µ \xb5\n", "µ \xb5é\n"},
	} {
		project(t, "a="+c.data)
		e := openTest(t, "a")
		d := e.view.doc
		if d.text.String() != c.text || d.Encoding() != c.name || d.Modified() {
			t.Errorf("%q: %q in %s", c.data, d.text.String(), d.Encoding())
		}
		feed(t, e, ":w<ret>")
		if got := onDisk(t, "a"); got != c.data {
			t.Errorf("%q written as it is became %q", c.data, got)
		}
		feed(t, e, "Aé<esc>:w<ret>")
		if got := onDisk(t, "a"); got != c.want || d.Modified() {
			t.Errorf("%q became %q, want %q", c.data, got, c.want)
		}
	}
}

func TestSetEncoding(t *testing.T) {
	project(t, "a=5 \xb5s\n")
	e := openTest(t, "a")
	feed(t, e, "A漢<esc>:w<ret>")
	if msg, _ := e.Status(); !strings.Contains(msg, "line 1 has 漢, which is not in windows-1252: :encoding utf-8") {
		t.Errorf("it says %q", msg)
	}
	if got := onDisk(t, "a"); got != "5 \xb5s\n" {
		t.Errorf("the file became %q", got)
	}
	feed(t, e, ":encoding utf-8<ret>:w<ret>")
	if got := onDisk(t, "a"); got != "5 µs漢\n" {
		t.Errorf("the file became %q", got)
	}
	feed(t, e, ":encoding latin1<ret>")
	if e.view.doc.Modified() {
		t.Error("it took an encoding that lacks a character")
	}
	feed(t, e, "xs漢<ret>d:encoding latin1<ret>")
	if !e.view.doc.Modified() {
		t.Error("another encoding is yet to be written")
	}
	feed(t, e, ":w<ret>")
	if got := onDisk(t, "a"); got != "5 \xb5s\n" || e.view.doc.Modified() {
		t.Errorf("the file became %q", got)
	}
}

func TestSetLineEnding(t *testing.T) {
	project(t, "a=1\r\n2\n3\r\n4")
	e := openTest(t, "a")
	d := e.view.doc
	if d.LineEnding() != "mixed" || d.eol != "\r\n" {
		t.Errorf("%s, %q", d.LineEnding(), d.eol)
	}
	want := func(text, ending string) {
		t.Helper()
		if d.text.String() != text || d.LineEnding() != ending {
			t.Errorf("%q, %s, want %q, %s", d.text.String(), d.LineEnding(), text, ending)
		}
	}
	feed(t, e, ":line-ending lf<ret>")
	want("1\n2\n3\n4", "lf")
	feed(t, e, ":line-ending crlf<ret>")
	want("1\r\n2\r\n3\r\n4", "crlf")
	feed(t, e, "uu")
	want("1\r\n2\n3\r\n4", "mixed")
}

// What git has is compared as text, and staged in the encoding of the file.
func TestStageEncoded(t *testing.T) {
	repository(t, "a=1 \xb5\n2\n3 \xb5\n4\n5\n")
	e := gitTest(t, "a")
	wantBars(t, e, ".....")
	feed(t, e, "2GA é<esc>5GA é<esc>:w<ret>")
	gitKeys(t, e, "2G gs")
	wantIndex(t, "a", "1 \xb5\n2 \xe9\n3 \xb5\n4\n5\n")
	// With none of it left in the file, the index still tells.
	feed(t, e, ":%<esc>%s[µé]<ret>d:w<ret>")
	compared(t, e)
	gitKeys(t, e, "5G gs")
	wantIndex(t, "a", "1 \xb5\n2 \xe9\n3 \xb5\n4\n5 \n")
}
