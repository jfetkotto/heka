package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathBefore(t *testing.T) {
	for _, c := range []struct {
		line, lang string
		asked      bool
		want       string // the directories, then | and the name
	}{
		{"see src/ma", "go", false, "src/|ma"},
		{`open("src/ma`, "go", false, "src/|ma"},
		{`open("my dir/ma`, "go", false, "my dir/ dir/|ma"},
		{"cat ~/a/", "bash", false, "~/a/|"},
		{"+incdir+$A/b/", "", false, "+incdir+$A/b/ incdir+$A/b/ $A/b/|"},
		{"gcc -I/usr/inc", "bash", false, "-I/usr/ /usr/|inc"},
		{"x=${A}/b", "bash", false, "x=${A}/ ${A}/|b"},
		{"a := b/c", "go", false, "b/|c"}, // it is not there, most likely
		{"// note", "go", false, ""},
		{"//", "go", false, ""},
		{"https://a/b", "go", false, ""},
		{"<p></", "html", false, ""},
		{"a = /re", "javascript", false, ""},
		{`"/us`, "go", false, "/|us"},
		{"/us", "go", true, "/|us"},
		{"echo $HO", "bash", false, "$:|$HO"},
		{"$dis", "systemverilog", false, ""}, // $display
		{`$readmemh("$HO`, "systemverilog", false, "$:|$HO"},
		{"a/${HO", "go", false, "${:|${HO"},
		{`\$HO`, "bash", false, ""},
		{"$", "bash", false, ""},
		{"$", "bash", true, "$:|$"},
		{"word", "go", true, ""},
		{`"wo`, "go", true, "|wo"},
		{"don't a", "go", true, ""},
		{"4'hf", "systemverilog", true, ""},
	} {
		got := ""
		if q := pathBefore(c.line, c.lang, c.asked); q != nil {
			got = strings.Join(q.dirs, " ")
			if q.open != "" {
				got = q.open + ":"
			}
			got += "|" + c.line[q.from:]
		}
		if got != c.want {
			t.Errorf("%q in %q gives %q, want %q", c.line, c.lang, got, c.want)
		}
	}
	long := strings.Repeat("é", 5000)
	if q := pathBefore(long+"/a", "", false); q == nil || q.from != len(long)+1 {
		t.Errorf("a long line gives %v", q)
	}
}

func TestCompletePaths(t *testing.T) {
	project(t, "main.txt=", "lib/near.txt=n", "lib/sub/x=x", "lib/a b/in=i", "rtl/top.sv=t", "rtl/top_pkg.sv=p", "rtl/my-fifo.sv=f", "rtl/.hid=h", "rtl/deep/one=1")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HEKA_RTL", filepath.Join(wd, "rtl"))
	t.Setenv("HEKA_SECRET", "hush")
	e := New(&fakeClipboard{}, nil, Options{Completion: allHelp})
	e.Resize(100, 30)
	feed(t, e, ":open lib/near.txt<ret>")
	fresh := func() { feed(t, e, "<esc>%di") }

	fresh()
	typing(t, e, "rtl/")
	wantMenu(t, e, "deep/ my-fifo.sv top.sv top_pkg.sv")
	typing(t, e, "t")
	wantMenu(t, e, "top.sv top_pkg.sv")
	typing(t, e, "op_")
	wantMenu(t, e, "top_pkg.sv")
	typing(t, e, "<backspace>")
	wantMenu(t, e, "top.sv top_pkg.sv")
	typing(t, e, "<tab><ret>")
	wantDoc(t, e, "rtl/top.sv")
	wantMenu(t, e, "")

	// A - and a . are a part of names, and what is hidden shows after a dot.
	fresh()
	typing(t, e, "rtl/my-")
	wantMenu(t, e, "my-fifo.sv")
	typing(t, e, "<C-y>")
	wantDoc(t, e, "rtl/my-fifo.sv")
	fresh()
	typing(t, e, "rtl/.")
	wantMenu(t, e, ".hid")

	// The variable stays, and a directory leads on to what is in it.
	fresh()
	typing(t, e, "x $HEKA_R")
	wantMenu(t, e, "$HEKA_RTL/")
	if d := e.completion.items[0].Detail; d != filepath.Join(wd, "rtl") {
		t.Errorf("the variable is said to be %q", d)
	}
	typing(t, e, "<C-y>")
	wantDoc(t, e, "x $HEKA_RTL/")
	wantMenu(t, e, "deep/ my-fifo.sv top.sv top_pkg.sv")
	typing(t, e, "de<C-y>")
	wantDoc(t, e, "x $HEKA_RTL/deep/")
	wantMenu(t, e, "one")
	typing(t, e, "<C-y>")
	wantDoc(t, e, "x $HEKA_RTL/deep/one")
	fresh()
	typing(t, e, "+incdir+${HEKA_RTL}/to")
	wantMenu(t, e, "top.sv top_pkg.sv")
	typing(t, e, "<C-y>")
	wantDoc(t, e, "+incdir+${HEKA_RTL}/top.sv")
	// The } that comes with the { is not there twice.
	e.options.AutoPairs = true
	fresh()
	typing(t, e, "${HEKA_R")
	wantDoc(t, e, "${HEKA_R}")
	typing(t, e, "<C-y>to")
	typing(t, e, "<C-y>")
	wantDoc(t, e, "${HEKA_RTL}/top.sv")
	e.options.AutoPairs = false
	fresh()
	typing(t, e, "$HEKA_SEC")
	if it := e.completion.items[0]; it.Label != "$HEKA_SECRET" || it.Detail != "" {
		t.Errorf("there is %q, %q", it.Label, it.Detail)
	}
	typing(t, e, "<esc>")

	// From where the file is too, and with spaces in a string.
	fresh()
	typing(t, e, `"a b/`)
	wantMenu(t, e, "in")
	fresh()
	typing(t, e, "./")
	wantMenu(t, e, "a b/ lib/ main.txt near.txt rtl/ sub/")
	fresh()
	typing(t, e, "none/a")
	wantMenu(t, e, "")

	// Asked for, a name alone will do.
	fresh()
	typing(t, e, "ma<C-x>")
	wantMenu(t, e, "main.txt")

	// What is chosen is what a repeat puts in.
	fresh()
	typing(t, e, "rtl/de<C-y>")
	feed(t, e, "<esc>o<esc>.")
	e.options.Completion.Paths = false
	fresh()
	typing(t, e, "rtl/")
	wantMenu(t, e, "")
	e.options.Completion.Paths, e.options.Completion.Auto = true, false
	fresh()
	typing(t, e, "rtl/to")
	wantMenu(t, e, "")
	typing(t, e, "<C-x>")
	wantMenu(t, e, "top.sv top_pkg.sv")
}

// TestPathsAndServers has a / that is not in a path, where a server has to be asked
// as ever.
func TestPathsAndServers(t *testing.T) {
	project(t, "go.mod=", "a.go=top\n\n", "dir/fog=f")
	e := withServers(t, testServer())
	e.options.Completion = allHelp
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	answer(e.view.doc.servers[0], "textDocument/completion", `[{"label":"forty"},{"label":"fox"}]`)
	feed(t, e, "%di")
	typing(t, e, "x/f")
	wantMenu(t, e, "")
	typing(t, e, "o")
	wantMenu(t, e, "forty fox")
	typing(t, e, "x")
	wantMenu(t, e, "")
	feed(t, e, "<esc>%di")
	typing(t, e, "x/fo") // all before there is an answer
	wantMenu(t, e, "forty fox")
	feed(t, e, "<esc>%di")
	typing(t, e, "dir/fo<C-x>")
	wantMenu(t, e, "fog forty fox")

	// What is after the cursor can be replaced by what is no snippet.
	answer(e.view.doc.servers[0], "textDocument/completion", `[{"label":"forty","textEdit":{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":4}},"newText":"forty"}}]`)
	feed(t, e, "<esc>%dixx<left><left>")
	typing(t, e, "fo<C-x>")
	typing(t, e, "<C-y>!")
	wantDoc(t, e, "forty!")
}
