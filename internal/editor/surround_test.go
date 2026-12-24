package editor

import "testing"

func TestSurround(t *testing.T) {
	for _, c := range []struct{ name, in, keys, want string }{
		{"add", "a #[bc|]# d", "ms(", "a #[(bc)|]# d"},
		{"add by closing", "a #[|bc]# d", "ms]", "a #[|[bc]]# d"},
		{"add same", "a #[bc|]# d", "ms*", "a #[*bc*|]# d"},
		{"add twice", "#[bc|]#", "ms(ms{", "#[{(bc)}|]#"},
		{"add to several", "#[a|]##(b|)# #(c|)#", "ms'", "#['a'|]##('b'|)# #('c'|)#"},
		{"delete", "a (b #[c|]#) d", "md(", "a b #[c|]# d"},
		{"delete nearest", "a [(b #[c|]#)] d", "mdm", "a [b #[c|]#] d"},
		{"delete second", "a ((b #[c|]#) e) d", "2md(", "a (b #[c|]#) e d"},
		{"delete once for two", "(#[a|]# #(b|)#)", "md(", "#[a|]# #(b|)#"},
		{"delete nested", "(#[a|]# (#(b|)#))", "md(", "#[a|]# #(b|)#"},
		{"delete none", "a #[b|]#", "md(", "a #[b|]#"},
		{"replace", "a (b #[c|]#) d", "mr([", "a [b #[c|]#] d"},
		{"replace quotes", `a "b #[c|]#" d`, "mr\"`", "a `b #[c|]#` d"},
		{"replace a quote of two", "|#[a|]#|#(b|)#|", "mr|(", "(#[a|]#)(#(b|)#)"},
		{"replace a quote of two by one", "|#[a|]#|#(b|)#|", "mr|'", "'#[a|]#'#(b|)#'"},
		{"delete a quote of two", "|#[a|]#|#(b|)#|", "md|", "#[a|]##(b|)#"},
		{"replace nearest", `a "b #[c|]#" d`, "mrm(", "a (b #[c|]#) d"},
		{"replace and undo", "a (b #[c|]#) d", "mr([u", "a (b #[c|]#) d"},
		{"given up", "a (b #[c|]#) d", "mr(<esc>", "a (b #[c|]#) d"},
		{"delete signs", "é «b#[c|]#d« é", "md«", "é b#[c|]#d é"},
		{"replace signs", "§a §b#[c|]#d§ e", "mr§*", "§a *b#[c|]#d* e"},
		{"replace with signs", "a 'b#[c|]#d' e", "mr'“", "a “b#[c|]#d“ e"},
		{"none that only has the same bytes", `°"b#[c|]#d"°`, "md«md漢md¢", `°"b#[c|]#d"°`},
		{"delete line ends", "a\nb#[c|]#d\ne", "md<ret>", "ab#[c|]#de"},
		{"delete other line ends", "a\r\nb#[c|]#d\r\ne", "md<ret>", "ab#[c|]#de"},
		{"replace other line ends", "\r\nb#[c|]#d\r\n", "mr<ret>[", "[b#[c|]#d]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTest(t, c.in)
			feed(t, e, c.keys)
			if got := shown(e); got != c.want {
				t.Errorf("%s gives %q, want %q", c.keys, got, c.want)
			}
		})
	}
}
