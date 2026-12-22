package editor

import (
	"os"
	"strings"
	"testing"
)

func configTest(t *testing.T, conf string, files ...string) *Editor {
	t.Helper()
	project(t, append([]string{".editorconfig=root = true\n" + conf}, files...)...)
	e := newTest(t, "#[x|]#")
	e.options.EditorConfig, e.options.TrimWhitespace = true, true
	return e
}

func TestConfiguredIndent(t *testing.T) {
	for _, c := range []struct {
		conf, name, in string
		indent         string
		tab            int
	}{
		{"", "a.txt", "a\n\tb\n", "\t", 4},
		{"[*.txt]\nindent_style=space\nindent_size=3\n", "a.txt", "a\n\tb\n", "   ", 3},
		{"[*.c]\nindent_style=space\nindent_size=3\n", "a.txt", "a\n\tb\n", "\t", 4},
		{"[*]\nindent_style=tab\n", "a.txt", "a\n  b\n", "\t", 4},
		{"[*]\nindent_style=tab\nindent_size=8\n", "a.txt", "a\n  b\n", "\t", 8},
		{"[*]\nindent_size=8\n", "a.txt", "a\n  b\n", "        ", 8},
		{"[*]\nindent_size=8\n", "a.txt", "a\n\tb\n", "\t", 8},
		{"[*]\nindent_style=space\n", "a.txt", "a\n  b\n", "  ", 4}, // what it has already
		{"[*]\nindent_style=space\n", "a.txt", "a\n\tb\n", "    ", 4},
		{"[*]\nindent_style=space\nindent_size=2\ntab_width=8\n", "a.txt", "", "  ", 8},
		{"[*]\nindent_style=space\nindent_size=3\n", "a.go", "package a\n", "   ", 3},
	} {
		e := configTest(t, c.conf, c.name+"="+c.in)
		feed(t, e, ":open "+c.name+"<ret>")
		d := e.view.doc
		if d.indent != c.indent || d.TabWidth() != c.tab {
			t.Errorf("%q for %q has %q and tabs of %d, want %q and %d", c.conf, c.in, d.indent, d.TabWidth(), c.indent, c.tab)
		}
		feed(t, e, ":reload<ret>")
		if d.indent != c.indent || d.TabWidth() != c.tab {
			t.Errorf("%q for %q has %q after it was read again", c.conf, c.in, d.indent)
		}
	}
}

func TestConfiguredWrite(t *testing.T) {
	for _, c := range []struct{ conf, in, want string }{
		{"", "a \nb\n\n", "a\nb\n"},
		{"[*]\ntrim_trailing_whitespace=false\n", "a \nb \n\n", "a \nb \n\n"},
		{"[*]\ntrim_trailing_whitespace=false\n", "a \nb ", "a \nb \n"},
		{"[*]\ninsert_final_newline=false\n", "a \nb ", "a\nb"},
		{"[*]\ninsert_final_newline=false\n", "a \nb \n \n\n", "a\nb\n\n\n"},
		{"[*]\ninsert_final_newline=true\n", "a \nb ", "a\nb\n"},
		// What is there keeps its line endings and encoding.
		{"[*]\nend_of_line=lf\ncharset=utf-8\n", "a\r\n\xe9\r\n", "a\r\n\xe9\r\n"},
		{"[*]\nend_of_line=crlf\ncharset=utf-16le\n", "a\né\n", "a\né\n"},
	} {
		e := configTest(t, c.conf, "a.txt="+c.in)
		feed(t, e, ":open a.txt<ret>")
		if e.view.doc.Modified() {
			t.Errorf("%q has %q changed by opening it", c.conf, c.in)
		}
		feed(t, e, ":w<ret>")
		wantFile(t, "a.txt", c.want)
	}
}

func TestConfiguredNewFile(t *testing.T) {
	const conf = "[*.txt]\nend_of_line=crlf\ncharset=latin1\n"
	e := configTest(t, conf, "empty.txt=")
	for _, name := range []string{"new.txt", "empty.txt"} {
		feed(t, e, ":open "+name+"<ret>")
		if e.view.doc.Modified() {
			t.Errorf("%s is changed to begin with", name)
		}
		feed(t, e, "ié<ret>b<esc>:w<ret>")
		wantFile(t, name, "\xe9\r\nb\r\n")
	}
	e = configTest(t, conf)
	feed(t, e, "cé<ret>b<esc>:w typed.txt<ret>")
	wantFile(t, "typed.txt", "\xe9\r\nb\r\n")
	e = configTest(t, conf)
	feed(t, e, "c漢<esc>:w typed.txt<ret>") // which that encoding does not have
	wantFile(t, "typed.txt", "漢\r\n")
	feed(t, e, ":w other.md<ret>") // it has its own already
	wantFile(t, "other.md", "漢\r\n")
}

func TestConfiguredAgain(t *testing.T) {
	e := configTest(t, "[*]\nindent_style=tab\n", "a.txt=a\n", "b.txt=b\n")
	feed(t, e, ":open a.txt<ret>")
	d := e.view.doc
	feed(t, e, ":open .editorconfig<ret>%croot=true<ret>[*]<ret>indent_style=space<ret>indent_size=5<esc>:w<ret>")
	if d.indent != "     " {
		t.Errorf("a level is %q", d.indent)
	}
	feed(t, e, "%croot=true<ret>[*]<ret>indent_size=much<esc>:w<ret>")
	wantError(t, e, ".editorconfig:3: indent_size is a number")
	if d.indent != "\t" {
		t.Errorf("a level is %q", d.indent)
	}
	feed(t, e, ":open b.txt<ret>")
	if m, isErr := e.Status(); isErr {
		t.Errorf("it is told again: %s", m)
	}
	// In a new session it is told once, and the file opens.
	e = newTest(t, "#[x|]#")
	e.options.EditorConfig = true
	feed(t, e, ":open a.txt<ret>")
	wantError(t, e, "indent_size")
	wantAt(t, e, "a.txt:1:1")
	e.options.EditorConfig = false
	if err := os.WriteFile(".editorconfig", []byte(strings.Repeat("?\n", 3)), 0o644); err != nil {
		t.Fatal(err)
	}
	feed(t, e, ":open b.txt<ret>")
	if m, isErr := e.Status(); isErr {
		t.Errorf("it is read though it is off: %s", m)
	}
}

func TestConfiguredFailedWrite(t *testing.T) {
	e := configTest(t, "[*]\nend_of_line=crlf\ncharset=utf-16le\n")
	feed(t, e, "cé<ret>b<esc>")
	was := e.view.doc.text.String()
	feed(t, e, ":w missing/typed.txt<ret>")
	if _, isErr := e.Status(); !isErr {
		t.Fatal("it is written")
	}
	if got := e.view.doc.text.String(); got != was {
		t.Errorf("the text is %q, and was %q", got, was)
	}
	if err := os.Remove(".editorconfig"); err != nil {
		t.Fatal(err)
	}
	feed(t, e, ":w typed.txt<ret>")
	wantFile(t, "typed.txt", "é\nb\n")
}
