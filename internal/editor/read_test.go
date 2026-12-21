package editor

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	project(t, "a=one\ntwo\nthree\n", "part=x\ny\n", "bare=z", "dos=1\r\n2\r\n", "latin=caf\xe9\n", "bin=\x00\x01x\n", "empty=", "sub/f=s\n")
	for _, c := range []struct{ file, keys, want, sel, says string }{
		{"a", ":read part<ret>", "one\nx\ny\ntwo\nthree\n", "x\ny\n", "2 lines from part"},
		{"a", "j:r part<ret>", "one\ntwo\nx\ny\nthree\n", "x\ny\n", ""},
		{"a", "ge:r part<ret>", "one\ntwo\nthree\nx\ny\n", "x\ny\n", ""},
		{"a", "xj:r bare<ret>", "one\ntwo\nz\nthree\n", "z\n", "1 line from bare"}, // below all lines of the selection
		{"a", "C:r part<ret>", "one\nx\ny\ntwo\nx\ny\nthree\n", "x\ny\n", ""},
		{"a", ":r dos<ret>", "one\n1\n2\ntwo\nthree\n", "1\n2\n", ""},
		{"dos", ":r part<ret>", "1\r\nx\r\ny\r\n2\r\n", "x\r\ny\r\n", ""},
		{"a", ":r latin<ret>", "one\ncafé\ntwo\nthree\n", "café\n", ""},
		{"a", ":r ./sub/f<ret>", "one\ns\ntwo\nthree\n", "s\n", ""},
		{"bare", ":r part<ret>", "z\nx\ny", "x\ny", ""}, // as pasting lines after one without an end
	} {
		e := openTest(t, c.file)
		feed(t, e, c.keys)
		d, r := e.view.doc, e.view.sel.Primary()
		if got := d.text.String(); got != c.want {
			t.Errorf("%s %s gives %q, want %q (%v)", c.file, c.keys, got, c.want, e.status)
		}
		if got := d.text.Text(r.From(), r.To()); got != c.sel {
			t.Errorf("%s %s selects %q, want %q", c.file, c.keys, got, c.sel)
		}
		if got, _ := e.Status(); c.says != "" && got != c.says {
			t.Errorf("%s %s says %q", c.file, c.keys, got)
		}
		feed(t, e, "u")
		if d.text.String() == c.want {
			t.Errorf("%s %s is not undone in one step", c.file, c.keys)
		}
	}
	e := openTest(t, "a")
	for keys, want := range map[string]string{
		":r<ret>":       "which file?",
		":r nope<ret>":  "no such file",
		":r sub<ret>":   "sub is not a file",
		":r bin<ret>":   "bin is not text",
		":r ~nope<ret>": "no such file",
	} {
		feed(t, e, keys)
		wantError(t, e, want)
	}
	feed(t, e, ":r empty<ret>")
	if got, isErr := e.Status(); got != "empty gave nothing" || isErr || e.view.doc.Modified() {
		t.Errorf("an empty file says %q", got)
	}
	// What is open is read as it is, written or not.
	feed(t, e, ":open part<ret>ggiw<esc>:open a<ret>:r part<ret>")
	if got := e.view.doc.text.String(); got != "one\nwx\ny\ntwo\nthree\n" {
		t.Errorf("there is %q", got)
	}
	feed(t, e, ":xxd<ret>:r part<ret>")
	wantError(t, e, "not while the file is shown in hex")
	if _, items := e.completeTyped("r su", pathCompleter(), nil); !slices.Contains(items, "sub/") {
		t.Errorf("tab gives %q", items)
	}
	if data, _ := os.ReadFile("a"); !strings.HasPrefix(string(data), "one\ntwo") {
		t.Error("it is written")
	}
}
