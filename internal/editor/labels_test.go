package editor

import (
	"strings"
	"testing"
)

func TestGotoWord(t *testing.T) {
	for _, c := range []struct{ name, in, keys, want string }{
		{"after", "#[o|]#ne two three\n", "gwaa", "one #[two|]# three\n"},
		{"next but one", "#[o|]#ne two three\n", "gwab", "one two #[three|]#\n"},
		{"turn by turn", "one two #[x|]# three four\n", "gwab", "one #[two|]# x three four\n"},
		{"in upper case", "#[o|]#ne two\n", "gwAA", "one #[two|]#\n"},
		{"not the one it is in", "o#[n|]#e two\n", "gwab", "o#[n|]#e two\n"},
		{"not a single character", "#[o|]#ne a bc\n", "gwaa", "one a #[bc|]#\n"},
		{"other lines", "#[o|]#ne\n\n  a_b1(cd)\n", "gwab", "one\n\n  a_b1(#[cd|]#)\n"},
		{"given up", "#[o|]#ne two\n", "gw<esc>d", "#[n|]#e two\n"},
		{"given up halfway", "#[o|]#ne two\n", "gwa<esc>d", "#[n|]#e two\n"},
		{"no such letters", "#[o|]#ne two\n", "gwz", "#[o|]#ne two\n"},
		{"select after", "o#[n|]#e two three\n", "vgwaa", "o#[ne two|]# three\n"},
		{"select before", "one two t#[h|]#ree\n", "vgwaa", "one #[|two th]#ree\n"},
		{"nothing there", "#[o|]#ne\n", "gwd", "#[n|]#e\n"},
		{"others are dropped", "#[o|]#ne two #(a|)#b\n", "gwaa", "one #[two|]# ab\n"},
		{"back", "#[o|]#ne\ntwo\n", "gwaa<C-o>", "#[o|]#ne\ntwo\n"},
		{"to change", "#[o|]#ne two\n", "gwaacx<esc>", "one x#[\n|]#"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTest(t, c.in)
			feed(t, e, c.keys)
			if got := shown(e); got != c.want {
				t.Errorf("%s gives %q, want %q", c.keys, got, c.want)
			}
			if len(e.Labels()) > 0 {
				t.Error("there are labels left")
			}
		})
	}
}

// Only what can be seen has labels, and no more than there are.
func TestLabelsInSight(t *testing.T) {
	e := newTest(t, "#[x|]# "+strings.Repeat("ab ", 400)+"\n"+strings.Repeat(strings.Repeat("ab ", 30)+"\n", 100))
	e.Resize(400, 21)
	feed(t, e, "gw")
	if n := len(e.Labels()); n != 26*26 {
		t.Errorf("there are %d labels", n)
	}
	feed(t, e, "<esc>")
	e.Resize(45, 10)
	feed(t, e, "gl40hgw")
	v := e.view
	for _, l := range e.Labels() {
		if l.Line < v.top || l.Line >= v.top+v.height || l.Column < v.left || l.Column+2 > v.left+v.width {
			t.Errorf("%+v is out of sight", l)
		}
	}
	if len(e.Labels()) == 0 {
		t.Error("there are none")
	}
}
