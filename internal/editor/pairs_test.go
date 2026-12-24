package editor

import "testing"

func TestAutoPairs(t *testing.T) {
	for _, c := range []struct{ name, lang, in, keys, want string }{
		{"open", "", "#[|]#", "i(", "(#[|]#)"},
		{"and close", "", "#[|]#", "i(a)b", "(a)b#[|]#"},
		{"nested", "", "#[|]#", "i([{", "([{#[|]#}])"},
		{"before a word", "", "#[|]#a", "i(", "(#[|]#a"},
		{"before a comma", "", "#[|]#, a", "i(", "(#[|]#), a"},
		{"quotes", "", "#[|]#", `i"a"b`, `"a"b#[|]#`},
		{"quote after a word", "", "a#[|]#", `i"`, `a"#[|]#`},
		{"quote that ends", "", `"a #[|]#`, `i"`, `"a "#[|]#`},
		{"escaped", "", `"\#[|]#"`, `i"`, `"\"#[|]#"`},
		{"after two backslashes", "", "(#[|]#)", `i"\\\\"a`, `("\\\\"a#[|]#)`},
		{"after three", "", "(#[|]#)", `i"\\\\\"a`, `("\\\\\"a#[|]#")`},
		{"bracket in a pattern", "", "(#[|]#)", `i"\\\\(a`, `("\\\\(a#[|]#")`},
		{"apostrophe in text", "", "#[|]#", "i'", "'#[|]#"},
		{"apostrophe in go", "go", "#[|]#", "i'", "'#[|]#'"},
		{"literal in sv", "sv", "a = #[|]#;", "i'", "a = '#[|]#;"},
		{"backspace", "", "#[|]#", "i([<backspace>", "(#[|]#)"},
		{"backspace in quotes", "", "#[|]#", `i"<backspace>`, "#[|]#"},
		{"backspace with something in it", "", "(a#[|]#)", "i<backspace>", "(#[|]#)"},
		{"backspace before a NUL", "", "x#[|\x00]#y", "i<backspace>", "#[|\x00]#y"},
		{"with nothing before it", "", "#[|\x00]#y", "i<backspace>", "#[|\x00]#y"},
		{"several", "", "#[|]#\n#(|)#a\n", "i(", "(#[|]#)\n(#(|)#a\n"},
		{"some go over", "", "#[|]#)\n#(|)#a\n", "i)", ")#[|]#\n)#(|)#a\n"},
		{"appending", "", "#[ab|]#\n", "a(c", "#[ab(c|]#)\n"},
		{"inserting", "", "#[ab|]#\n", "i[c", "[c#[|ab]#\n"},
		{"new line", "go", "#[|]#", "iif x {<ret>y", "if x {\n\ty#[|]#\n}"},
		{"closing on its own line", "go", "if x {\n\t#[|]#\n}", "i}", "if x {\n}#[|]#\n}"},
		{"undo", "", "a#[|]#", "i(b)<esc>u", "a#[|]#"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTest(t, c.in)
			if c.lang != "" {
				e = newTestIn(t, c.lang, c.in)
			}
			e.options.AutoPairs = true
			e.view.doc.indent = "\t"
			feed(t, e, c.keys)
			if got := shown(e); got != c.want {
				t.Errorf("%s gives %q, want %q", c.keys, got, c.want)
			}
		})
	}

	e := newTest(t, "#[|]#")
	feed(t, e, "i(")
	if got := shown(e); got != "(#[|]#" {
		t.Errorf("without the option it gives %q", got)
	}
}
