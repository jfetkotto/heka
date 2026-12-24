package editor

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTemplate(t *testing.T) {
	for _, c := range []struct{ re, with, in, want string }{
		{`foo\((\w+), (\w+)\)`, `foo($2, $1)`, "x = foo(a, b) + foo(c, d)", "x = foo(b, a) + foo(d, c)"},
		{`(\w+)_i`, `$1_o`, "data_i", "data_o"}, // and not a group called 1_o
		{`(\w+)_i`, `${1}2`, "data_i", "data2"},
		{`(?P<name>\w+)_i`, `${name}_o`, "data_i", "data_o"},
		{`clog2`, `$clog2`, "clog2(N)", "$clog2(N)"},
		{`x`, `${var}`, "x", "${var}"},
		{`x`, `a $ b$`, "x", "a $ b$"},
		{`x`, `\$0\\\t\n\w`, "x", "$0\\\t\n\\w"},
		{`x`, `[$0]`, "xx", "[x][x]"},
		{`(a)|b`, `<$1>`, "ab", "<a><>"},
		{`\s+$`, ``, "a  ", "a"},
		{`^`, `# `, "a", "# a"},
		{`x`, `${`, "x", "${"},
	} {
		re := regexp.MustCompile(c.re)
		with, err := parseTemplate(c.with, re)
		if err != nil {
			t.Fatal(err)
		}
		r := &replacing{re: re, with: with}
		if got := r.after(c.in); got != c.want {
			t.Errorf("%s with %s makes %q of %q, want %q", c.re, c.with, got, c.in, c.want)
		}
	}
	if _, err := parseTemplate("$2", regexp.MustCompile("(a)")); err == nil {
		t.Error("there is no error for a group that is not there")
	}
}

func TestSplitPattern(t *testing.T) {
	for in, want := range map[string]string{
		`a b`:              `a|b`,
		`\d+ \bx\\`:        `\d+|\bx\\`,
		`'a b' ''`:         `a b|`,
		`'it\d' "a \"b\""`: `it\d|a "b"`,
		`a\ b c`:           `a b|c`,
		`8'h0 don't`:       `8'h0|don't`, // one in a word is no quote
		`  a   b  `:        `a|b`,
		`"\w" '\'`:         `\w|\`,
		`\"a\" \'`:         `"a"|'`,
	} {
		got, err := splitPattern(in)
		if err != nil || strings.Join(got, "|") != want {
			t.Errorf("%s is %q, %v, want %s", in, got, err, want)
		}
	}
	if _, err := splitPattern(`'a b`); err == nil {
		t.Error("a quote without another is taken")
	}
}

// replaceTest has the list that :replace gives.
func replaceTest(t *testing.T, line string, open ...string) *Editor {
	t.Helper()
	e := openTest(t, open...)
	e.Resize(120, 30)
	feed(t, e, ":replace "+line+"<ret>")
	until(t, e, "listed", func() bool { return e.picker == nil || !e.picker.loading })
	return e
}

func TestReplace(t *testing.T) {
	project(t, "a=foo FOO\nx\nfoo foo\n", "b=a foo\r\nfoo\r\n", "c=foo\n", "d=x\n")
	e := replaceTest(t, `foo bar`, "d")
	p := e.picker
	if want := []string{"a:1  foo FOO", "a:3  foo foo", "b:1  a foo", "b:2  foo", "c:1  foo"}; !slices.Equal(p.items, want) {
		t.Fatalf("the list has %q", p.items)
	}
	if !strings.HasPrefix(p.Title, "Replace in 5 of 5 lines, 3 files") {
		t.Errorf("the title is %s", p.Title)
	}
	lines, _ := p.Diff()
	if len(lines) != 6 || lines[1].Text != "foo FOO" || lines[2].Text != "bar FOO" || lines[3].Kind != DiffGap || lines[5].Text != "bar bar" {
		t.Errorf("the preview has %v", lines)
	}
	// Leave out the first, and all that is in c.
	feed(t, e, "<C-x>")
	if p.chosen != 1 {
		t.Error("it does not go on to the next")
	}
	feed(t, e, "c:<A-x>")
	if rows, _ := p.Rows(); len(rows) != 1 || rows[0].Mark != "[ ] " || !strings.HasPrefix(p.Title, "Replace in 3 of 5 lines, 2 files") {
		t.Errorf("the rows are %v, and the title %s", rows, p.Title)
	}
	feed(t, e, "<ret>")
	if got, _ := e.Status(); got != "4 matches replaced in 2 files, which :wa writes" {
		t.Errorf("it says %q", got)
	}
	if e.view.doc.Name() != "d" || onDisk(t, "a") != "foo FOO\nx\nfoo foo\n" {
		t.Error("it is written already, or in view")
	}
	feed(t, e, ":wa<ret>")
	for name, want := range map[string]string{"a": "foo FOO\nx\nbar bar\n", "b": "a bar\r\nbar\r\n", "c": "foo\n"} {
		if got := onDisk(t, name); got != want {
			t.Errorf("%s has %q, want %q", name, got, want)
		}
	}
	// Each file has it as one step.
	feed(t, e, ":open a<ret>u")
	if got := e.view.doc.text.String(); got != "foo FOO\nx\nfoo foo\n" {
		t.Errorf("undo gives %q", got)
	}
	if d, _ := e.docOrPath(e.docs[1].path); d == nil || onDisk(t, "b") != "a bar\r\nbar\r\n" {
		t.Error("undo in one file changes another")
	}
}

// What is listed is also replaced, whatever the bytes of the file are.
func TestReplaceBytes(t *testing.T) {
	for _, c := range []struct{ name, file, want string }{
		{"broken line", "é\nfoo \xb5\n", "é\nbar \xb5\n"},
		{"broken character", "é \xb5\xb5 foo\xe2\x82\n", "é \xb5\xb5 bar\xe2\x82\n"},
		{"one byte for each character", "caf\xe9 foo\n", "caf\xe9 bar\n"},
		{"byte order mark", "\ufefffoo\n", "\ufeffbar\n"},
		{"carriage returns", "a\r\nfoo\r\r\n", "a\r\nbar\r\r\n"},
		{"another line ending", "a\nb\nfoo\r\n", "a\nb\nbar\r\n"},
		{"cut in a character", strings.Repeat("x", 399) + "é foo\n", strings.Repeat("x", 399) + "é bar\n"},
	} {
		f := func(t *testing.T) {
			project(t, "f.txt="+c.file)
			e := openTest(t)
			e.Resize(100, 30)
			feed(t, e, ":replace foo bar<ret>")
			until(t, e, "listed", func() bool { return e.picker == nil || !e.picker.loading })
			feed(t, e, "<ret>")
			wantStatus(t, e, "1 match replaced in 1 file, which :wa writes")
			feed(t, e, ":wa<ret>")
			if got := onDisk(t, "f.txt"); got != c.want {
				t.Errorf("with a %s the file has %q, want %q", c.name, got, c.want)
			}
		}
		t.Run("rg", f)
		t.Run("without", func(t *testing.T) { t.Setenv("PATH", ""); f(t) })
	}

	project(t, "f=é\n\xb5 foo\n")
	e := quickTest(t, "foo")
	feed(t, e, "]q")
	if got := quickAt(e); got != "f:2 foo" {
		t.Errorf("after such a byte %q is selected", got)
	}
}

func TestReplaceUnwritten(t *testing.T) {
	project(t, "a=foo\n", "b=foo\nx\n")
	e := openTest(t, "a", "b")
	e.Resize(120, 30)
	feed(t, e, ":open a<ret>ifoo <esc>:replace foo '1\\n2'<ret>")
	until(t, e, "listed", func() bool { return !e.picker.loading })
	if got := e.picker.items[0]; got != "a:1  foo foo" {
		t.Errorf("what is not written is not looked at: %q", got)
	}
	// While the list is there, a file is read again that something has changed.
	b, _ := e.docOrPath(e.docs[1].path)
	writeTestFile(t, "b", "new\nfoo\n", 0o644)
	fresh, err := openDocument(b.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.replaceText(b, fresh); err != nil {
		t.Fatal(err)
	}
	feed(t, e, "<ret>")
	wantError(t, e, "2 matches replaced in 1 file, which :wa writes; left out 1 line changed meanwhile")
	if got := e.view.doc.text.String(); got != "1\n2 1\n2\n" {
		t.Errorf("there is %q", got)
	}
	if got := b.text.String(); got != "new\nfoo\n" {
		t.Errorf("b has %q", got)
	}
}

func TestReplaceNothing(t *testing.T) {
	project(t, "a=foo\n", "bin=\x00foo\n")
	for line, want := range map[string]string{
		"":          "",
		"foo":       "replace it with what?",
		"foo a b":   "quotes around",
		"( x":       "missing closing",
		"foo $1":    "there is no group 1",
		"'' x":      "there is no pattern",
		"none x":    "there is nothing to replace",
		"foo foo":   "there is nothing to replace",
		"foo\\d ba": "there is nothing to replace",
	} {
		e := replaceTest(t, line, "a")
		if got, _ := e.Status(); !strings.Contains(got, want) || e.picker != nil {
			t.Errorf(":replace %s says %q, want %q", line, got, want)
		}
		if (e.prompt != nil) != (line == "") {
			t.Errorf(":replace %s asks: %v", line, e.prompt)
		}
	}
	e := replaceTest(t, "foo bar", "a")
	if len(e.picker.items) != 1 {
		t.Errorf("the list has %q", e.picker.items)
	}
	feed(t, e, "<esc>")
	if e.view.doc.Modified() {
		t.Error("esc replaces")
	}
	// The same list can be a quicklist.
	feed(t, e, ":replace foo bar<ret>")
	until(t, e, "listed", func() bool { return !e.picker.loading })
	feed(t, e, "<C-q>]q")
	if got := quickAt(e); got != "a:1 foo" {
		t.Errorf("it is at %q", got)
	}
}

// A file that is there by two names is changed once.
func TestReplaceLinked(t *testing.T) {
	project(t, "a=foo\n", "z=x\n")
	if err := os.Symlink("a", "link"); err != nil {
		t.Fatal(err)
	}
	e := openTest(t, "z")
	e.Resize(120, 30)
	e.options.FollowSymlinks = true
	feed(t, e, ":replace foo foofoo<ret>")
	until(t, e, "listed", func() bool { return !e.picker.loading })
	feed(t, e, "<ret>:wa<ret>")
	if got := onDisk(t, "a"); got != "foofoo\n" {
		t.Errorf("there is %q", got)
	}
	if info, err := os.Lstat("link"); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Error("the link is gone")
	}
}

// A file is open once, whatever the name it is found by.
func TestReplaceOpenByLink(t *testing.T) {
	project(t, "a=foo\n", "other=x\n")
	if err := os.Symlink("a", "link"); err != nil {
		t.Fatal(err)
	}
	e := openTest(t, "link")
	e.Resize(120, 30)
	e.options.FollowSymlinks = true
	feed(t, e, "ifoo <esc>:replace foo bar<ret>")
	until(t, e, "listed", func() bool { return !e.picker.loading })
	if want := []string{"link:1  foo foo"}; !slices.Equal(e.picker.items, want) {
		t.Errorf("the list has %q", e.picker.items)
	}
	feed(t, e, "<ret>:wa<ret>")
	if got := onDisk(t, "a"); got != "bar bar\n" || len(e.docs) != 1 {
		t.Errorf("a has %q, and %d files are open", got, len(e.docs))
	}
}

// Whether a file is open is found out for all of them at once.
func TestReplaceInManyFiles(t *testing.T) {
	const n = 4000
	var files []string
	for i := range n {
		files = append(files, fmt.Sprintf("f%d=foo\n", i))
	}
	project(t, files...)
	e := openTest(t)
	e.Resize(120, 30)
	feed(t, e, ":replace foo bar<ret>")
	until(t, e, "listed", func() bool { return !e.picker.loading })
	began := time.Now()
	feed(t, e, "<ret>")
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("it takes %v", took)
	}
	wantStatus(t, e, "4000 matches replaced in 4000 files")
}
