package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// project makes a directory with files, as name=text, and works in it.
func project(t *testing.T, files ...string) {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, f := range files {
		name, data, _ := strings.Cut(f, "=")
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// arrive takes messages until the picker waits for nothing more.
func arrive(t *testing.T, e *Editor) {
	t.Helper()
	for e.picker != nil && (e.picker.loading || e.picker.fetching) {
		select {
		case m := <-e.Messages():
			e.Handle(m)
		case <-time.After(10 * time.Second):
			t.Fatal("nothing arrives")
		}
	}
}

func rows(e *Editor) string {
	var out []string
	rows, chosen := e.picker.Rows()
	for i, r := range rows {
		if i == chosen {
			r.Item = ">" + r.Item
		}
		out = append(out, r.Item+r.Detail)
	}
	return strings.Join(out, " ")
}

func TestFilePicker(t *testing.T) {
	project(t, "a.go=A", "b/main.go=B", "b/c.txt=C")
	e := newTest(t, "#[x|]#")
	e.Resize(100, 20)
	for _, c := range []struct{ keys, rows, opened string }{
		{"<space>f", ">a.go b/c.txt b/main.go", ""},
		{"<C-n>", "a.go >b/c.txt b/main.go", ""},
		{"<down><down>", ">a.go b/c.txt b/main.go", ""},
		{"<up>", "a.go b/c.txt >b/main.go", ""},
		{"go", ">a.go b/main.go", ""},
		{"<tab>", "a.go >b/main.go", ""},
		{"zz", "", ""},
		{"<ret>", "", ""}, // there is nothing to open
		{"<C-u>main<ret>", "", "b/main.go"},
		{"<space>f", ">a.go b/c.txt b/main.go", "b/main.go"},
		{"<esc>", "", "b/main.go"},
		{"<space>f<backspace>", "", "b/main.go"},
		{"<space>f^a.go", ">a.go", "b/main.go"},
		{"<C-v>", "", "a.go"},
	} {
		feed(t, e, strings.TrimSuffix(c.keys, "<ret>"))
		arrive(t, e)
		if strings.HasSuffix(c.keys, "<ret>") {
			feed(t, e, "<ret>")
		}
		got := ""
		if e.picker != nil {
			got = rows(e)
		}
		if got != c.rows {
			t.Errorf("after %s there is %q, want %q", c.keys, got, c.rows)
		}
		if c.opened != "" && e.view.doc.Name() != c.opened {
			t.Errorf("after %s %s is open, not %s", c.keys, e.view.doc.Name(), c.opened)
		}
	}
	if len(e.views) != 2 {
		t.Errorf("there are %d views", len(e.views))
	}
	if e.picker != nil {
		t.Error("it is still open")
	}
}

// More of the list must not change what was chosen from it.
func TestPickerKeepsChoice(t *testing.T) {
	project(t, "m=")
	e := newTest(t, "#[x|]#")
	e.Resize(60, 10)
	feed(t, e, "<space>f")
	arrive(t, e)
	e.Handle(listed{e.picker, []string{"z", "y"}, false, nil})
	feed(t, e, "<down>")
	e.Handle(listed{e.picker, []string{"a", "b"}, true, nil})
	if got := rows(e); got != "m >z y a b" {
		t.Errorf("there is %q", got)
	}
	old := e.picker
	feed(t, e, "<esc>")
	e.Handle(listed{old, []string{"late"}, true, nil})
	if e.picker != nil {
		t.Error("it came back")
	}
}

func TestPickerScrolls(t *testing.T) {
	var files []string
	for c := 'a'; c <= 'z'; c++ {
		files = append(files, string(c))
	}
	project(t, files...)
	e := newTest(t, "#[x|]#")
	e.Resize(40, 9) // five rows
	feed(t, e, "<space>f")
	arrive(t, e)
	for _, c := range [][2]string{
		{"", ">a b c d e"}, {"<pagedown>", "b c d e >f"}, {"<up>", "b c d >e f"},
		{"<pageup>", ">a b c d e"}, {"<up>", "v w x y >z"}, {"<pagedown>", "v w x y >z"}, {"q", ">q"}, {"<backspace>", ">a b c d e"},
	} {
		feed(t, e, c[0])
		if got := rows(e); got != c[1] {
			t.Errorf("after %q there is %q, want %q", c[0], got, c[1])
		}
	}
	for h := range 8 {
		e.Resize(h*5, h)
		feed(t, e, "<down>")
		e.picker.Rows()
		e.picker.Preview()
	}
}

func TestPreview(t *testing.T) {
	project(t, "a.go=package a\n", "bin=\x00\x01", "empty=", "open=old")
	e := newTest(t, "#[x|]#")
	e.Resize(100, 20)
	if err := e.Open("open"); err != nil {
		t.Fatal(err)
	}
	feed(t, e, "inew <esc><space>f")
	for _, want := range []string{"package a\n", "a binary file", "empty", "new old"} {
		arrive(t, e)
		v, got := e.picker.Preview()
		if v != nil {
			got = v.doc.text.String()
		}
		if got != want {
			t.Errorf("there is %q, want %q", got, want)
		}
		if want == "package a\n" && len(v.doc.Highlights(0, 9)) == 0 {
			t.Error("it has no colours")
		}
		feed(t, e, "<down>")
	}
	if err := os.Remove("a.go"); err != nil {
		t.Fatal(err)
	}
	clear(e.picker.previews)
	e.settlePicker()
	arrive(t, e)
	if _, got := e.picker.Preview(); got != "no such file or directory" {
		t.Errorf("for a file that is gone there is %q", got)
	}
}

// The keys after the one that opens it are there at once in a macro.
func TestPickerInMacro(t *testing.T) {
	project(t, "one=1", "two=2")
	e := newTest(t, "#[x|]#")
	e.Resize(100, 20)
	feed(t, e, "Q<space>ftwo")
	arrive(t, e)
	feed(t, e, "<ret>Q")
	if err := e.Open("one"); err != nil {
		t.Fatal(err)
	}
	feed(t, e, "q")
	if got := e.view.doc.Name(); got != "two" {
		t.Errorf("%s is open", got)
	}
}

func TestBufferPicker(t *testing.T) {
	project(t, "a=1", "b=2\n2\n", "c=3")
	e := newTest(t, "#[x|]#")
	e.Resize(100, 20)
	for _, f := range []string{"a", "b", "c"} {
		if err := e.Open(f); err != nil {
			t.Fatal(err)
		}
		feed(t, e, "l")
	}
	for _, c := range []struct{ keys, rows, then string }{
		{"<space>b", ">b a [scratch] c", "b"}, // and <ret>
		{"ix<esc><space>b", ">c a [scratch] b[+]", "c"},
		{"<space>bscr", ">[scratch]", "[scratch]"},
		{"<space>b<up>", "c b[+] a >[scratch]", "[scratch]"},
	} {
		feed(t, e, c.keys)
		if got := rows(e); got != c.rows {
			t.Errorf("%s gives %q, want %q", c.keys, got, c.rows)
		}
		if v, _ := e.picker.Preview(); v == nil {
			t.Errorf("%s has no preview", c.keys)
		}
		feed(t, e, "<ret>")
		if got := e.view.doc.Name(); got != c.then {
			t.Errorf("%s goes to %s, want %s", c.keys, got, c.then)
		}
	}
	feed(t, e, "<space>ba<C-s>")
	if len(e.views) != 2 || e.view.doc.Name() != "a" {
		t.Errorf("%d views, with %s", len(e.views), e.view.doc.Name())
	}
}

// What is closed while a list is open, as its directory was deleted, is not shown by choosing it.
// Nobody would ask about its changes.
func TestClosedMeanwhile(t *testing.T) {
	project(t, "a=a\n", "b=b\n")
	e := openTest(t, "a", "b")
	a, b := e.docs[0], e.docs[1]
	feed(t, e, "ix<esc>:w<ret>iy<esc>:w<ret>ga b") // b has two changes, and is in the list
	if e.view.doc != a || e.picker == nil {
		t.Fatalf("%s is in view, and there is a list: %v", e.view.doc.Name(), e.picker != nil)
	}
	e.close(b)
	feed(t, e, "<ret>")
	wantError(t, e, "b was closed meanwhile")
	if len(e.docs) != 1 || e.view.doc != a {
		t.Errorf("%d documents are open, and %s is in view", len(e.docs), e.view.doc.Name())
	}

	// The undo tree is about one document, and not the one that is in view then.
	if err := e.Open("b"); err != nil {
		t.Fatal(err)
	}
	b = e.view.doc
	feed(t, e, "ix<esc>:w<ret>gaix<esc>iy<esc> u") // which is that of a
	e.close(a)
	feed(t, e, "<down><down><ret>")
	wantError(t, e, "a was closed meanwhile")
	if e.view.doc != b || b.Modified() {
		t.Errorf("%s is in view, and b has changes: %v", e.view.doc.Name(), b.Modified())
	}
}
