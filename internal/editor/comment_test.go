package editor

import "testing"

func TestToggleComments(t *testing.T) {
	for _, c := range []struct{ name, lang, in, keys, want string }{
		{"one line", "go", "\tx#[y|]#\n", "<C-c>", "\t// x#[y|]#\n"},
		{"and back", "go", "\t// x#[y|]#\n", "<C-c>", "\tx#[y|]#\n"},
		{"without a space", "go", "//x#[y|]#\n", "<C-c>", "x#[y|]#\n"},
		{"lined up", "sv", "#[  a\n    b\n\n  c\n|]#", "<C-c>", "#[  // a\n  //   b\n\n  // c\n|]#"},
		{"lined up back", "sv", "#[  // a\n  //   b\n\n  // c\n|]#", "<C-c>", "#[  a\n    b\n\n  c\n|]#"},
		{"some are already", "sv", "#[// a\nb\n|]#", "<C-c>", "// #[// a\n// b\n|]#"},
		{"tabs and spaces", "sv", "#[\ta\n  b\n|]#", "<C-c>", "// #[\ta\n//   b\n|]#"},
		{"yaml", "yaml", "a: #[1|]#\n", "<C-c>", "# a: #[1|]#\n"},
		{"markdown", "markdown", "a #[b|]# c\n", "<C-c>", "<!-- a #[b|]# c -->\n"},
		{"markdown back", "markdown", "<!-- a #[b|]# c -->\n", "<C-c>", "a #[b|]# c\n"},
		{"no space inside", "markdown", "<!--#[a|]#-->\n", "<C-c>", "#[a|]#\n"},
		{"other space before", "", "\u00a0\u00a0# #[a|]#\n", "<C-c>", "\u00a0\u00a0#[a|]#\n"},
		{"wide space before", "go", "\u3000//#[a|]#\n", "<C-c>", "\u3000#[a|]#\n"},
		{"spaces after both", "markdown", "<!-- #[a|]# -->\u00a0 \n", "<C-c>", "#[a|]#\u00a0 \n"},
		{"too short for both", "markdown", "<!#[-|]#->\n", "<C-c>", "<!-- <!#[-|]#-> -->\n"},
		{"not known", "", "a #[b|]# c", " c", "# a #[b|]# c"},
		{"undo", "go", "x#[y|]#\n", "<C-c>u", "x#[y|]#\n"},
		{"empty line", "go", "#[\n|]#", "<C-c>", "#[\n|]#"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTest(t, c.in)
			if c.lang != "" {
				e = newTestIn(t, c.lang, c.in)
			}
			feed(t, e, c.keys)
			if got := shown(e); got != c.want {
				t.Errorf("%s gives\n%s\nwant\n%s", c.keys, got, c.want)
			}
		})
	}
}
