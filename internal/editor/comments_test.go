package editor

import (
	"strings"
	"testing"
)

func TestContinueComments(t *testing.T) {
	for _, c := range []struct{ lang, in, keys, want string }{
		{"go", "\t// one#[\n|]#", "i<ret>two", "\t// one\n\t// two#[\n|]#"},
		{"go", "// one #[t|]#wo\n", "i<ret>", "// one\n// #[t|]#wo\n"},
		{"go", "// one#[ |]#two\n", "i<ret>", "// one\n// #[t|]#wo\n"},
		{"go", "//one#[\n|]#", "i<ret>x", "//one\n//x#[\n|]#"},
		{"go", "//   one#[\n|]#", "i<ret>x", "//   one\n//   x#[\n|]#"},
		{"go", "// one#[\n|]#x\n", "i<ret><ret>y", "// one\ny#[\n|]#x\n"}, // twice ends it
		{"go", "\t// one#[\n|]#", "i<ret><ret>y", "\t// one\n\ty#[\n|]#"},
		{"go", "// one#[\n|]#// two\n", "i<ret><ret>y", "// one\n//\n// y#[\n|]#// two\n"}, // but not in the middle
		{"go", "// one\n//#[\n|]#// two\n", "i<ret>y", "// one\n//\n// y#[\n|]#// two\n"},
		{"go", "#[/|]#/ one\n", "i<ret>", "\n#[/|]#/ one\n"},
		{"go", "/#[/|]# one\n", "i<ret>", "/\n#[/|]# one\n"},
		{"go", "//#[ |]#one\n", "i<ret>", "//\n// #[o|]#ne\n"},
		{"go", "x() // one#[\n|]#", "i<ret>y", "x() // one\ny#[\n|]#"},
		{"go", "//go:build linux#[\n|]#", "i<ret>y", "//go:build linux\ny#[\n|]#"},
		{"go", "//////////#[\n|]#", "i<ret>y", "//////////\n// y#[\n|]#"},
		{"go", "// one#[\n|]#", "i<ret>two<esc>u", "// one#[\n|]#"},
		{"go", "// one#[\n|]#// two#(\n|)#", "i<ret>x", "// one\n// x#[\n|]#// two\n// x#(\n|)#"},
		{"go", "// one#[ |]# #( |)# two\n", "i<ret>", "// one\n// #[\n|]#// #(t|)#wo\n"},
		{"go", "// one\r\n// two#[\r\n|]#", "i<ret>x", "// one\r\n// two\r\n// x#[\r\n|]#"},
		{"go", "// #[o|]#ne\nx\n", "otwo", "// one\n// two#[\n|]#x\n"},
		{"go", "// #[o|]#ne\nx\n", "Otwo", "// two#[\n|]#// one\nx\n"},
		{"go", "x()\n#[y|]#()\n", "Otwo", "x()\ntwo#[\n|]#y()\n"},
		{"go", "// one\n#[y|]#()\n", "Otwo", "// one\ntwo#[\n|]#y()\n"},
		{"go", "// #[o|]#ne\nx\n", "otwo<esc>.", "// one\n// two\n// two#[\n|]#x\n"},
		{"systemverilog", "  /// one#[\n|]#", "i<ret>x", "  /// one\n  /// x#[\n|]#"},
		{"systemverilog", "  //! one#[\n|]#", "i<ret>x", "  //! one\n  //! x#[\n|]#"},
		{"systemverilog", "a <= b; // one#[\n|]#", "i<ret>x", "a <= b; // one\nx#[\n|]#"},
		{"python", "#!/bin/python#[\n|]#", "i<ret>x", "#!/bin/python\nx#[\n|]#"},
		{"python", "    # one#[\n|]#", "i<ret>x", "    # one\n    # x#[\n|]#"},
		{"python", "#: one#[\n|]#", "i<ret>x", "#: one\n#x#[\n|]#"},
		{"lua", "-- one#[\n|]#", "i<ret>x", "-- one\n-- x#[\n|]#"},
		{"lua", "--- one#[\n|]#", "i<ret>x", "--- one\n--- x#[\n|]#"},
		{"markdown", "# one#[\n|]#", "i<ret>x", "# one\nx#[\n|]#"},
		{"markdown", "* one#[\n|]#", "i<ret>x", "* one\nx#[\n|]#"},
		// Comments with stars.
		{"c", "  /**#[\n|]#", "i<ret>one<ret>two<ret>/<ret>x", "  /**\n   * one\n   * two\n   */\n  x#[\n|]#"},
		{"c", "/*\n * one#[\n|]# */\n", "i<ret>x", "/*\n * one\n * x#[\n|]# */\n"},
		{"c", "/*\n * one#[\n|]# */\n", "i<ret><ret>x", "/*\n * one\n *\n * x#[\n|]# */\n"},
		{"c", "/** #[*|]#/\n", "i<ret>", "/**\n #[*|]#/\n"},
		{"c", "/*\n * a\n #[*|]#/\nx\n", "oy", "/*\n * a\n */\ny#[\n|]#x\n"},
		{"c", "/*\n * a\n #[*|]#/\nx\n", "Oy", "/*\n * a\n * y#[\n|]# */\nx\n"},
		{"c", "/**\n * #[a|]#\n */\n", "Oy", "/**\n * y#[\n|]# * a\n */\n"},
		{"c", "/#[*|]#*\n * a\n */\n", "Oy", "y#[\n|]#/**\n * a\n */\n"},
		{"c", "/* one#[\n|]#", "i<ret>x", "/* one\nx#[\n|]#"},
		{"c", "a = b\n  * c#[\n|]#", "i<ret>x", "a = b\n  * c\n  x#[\n|]#"},
		{"c", "*p = 1;#[\n|]#", "i<ret>x", "*p = 1;\nx#[\n|]#"},
	} {
		e := newTestIn(t, c.lang, c.in)
		e.options.ContinueComments = true
		feed(t, e, c.keys+"<esc>")
		// i leaves the selection the other way round, which does not matter here.
		if got := shown(e); strings.ReplaceAll(got, "|", "") != strings.ReplaceAll(c.want, "|", "") {
			t.Errorf("%s %q, %s gives\n%q, want\n%q", c.lang, c.in, c.keys, got, c.want)
		}
	}

	e := newTestIn(t, "go", "// one#[\n|]#")
	feed(t, e, "i<ret>x<esc>")
	if got := e.view.doc.text.String(); got != "// one\nx\n" {
		t.Errorf("without the setting it is %q", got)
	}
}

// What looks like a comment in a text of several lines is none.
func TestContinueCommentsInString(t *testing.T) {
	for _, c := range [][3]string{
		{"go", "package a\n\nvar x = `\n// one#[\n|]#`\n", "package a\n\nvar x = `\n// one\ny\n`\n"},
		{"python", "x = \"\"\"\n# one#[\n|]#\"\"\"\n", "x = \"\"\"\n# one\ny\n\"\"\"\n"},
		{"go", "package a\n\n// one#[\n|]#", "package a\n\n// one\n// y\n"},
	} {
		e := newTestIn(t, c[0], c[1])
		e.options.ContinueComments = true
		e.parse(e.view.doc)
		waitParsed(t, e)
		feed(t, e, "i<ret>y<esc>")
		if got := e.view.doc.text.String(); got != c[2] {
			t.Errorf("%q gives\n%q, want\n%q", c[1], got, c[2])
		}
	}
}
