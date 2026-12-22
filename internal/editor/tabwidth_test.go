package editor

import "testing"

func TestTabWidth(t *testing.T) {
	for _, c := range []struct {
		tab            int
		in, keys, want string
	}{
		{2, "abcd\n\t#[x|]#y\n", "k", "ab#[c|]#d\n\txy\n"},
		{8, "abcdefghij\n\t#[x|]#y\n", "k", "abcdefgh#[i|]#j\n\txy\n"},
		{0, "abcdefghij\n\t#[x|]#y\n", "k", "abcd#[e|]#fghij\n\txy\n"},
		{8, "        #[a|]#\n\tb\n", "C", "        #(a|)#\n\t#[b|]#\n"},
		{8, "        #[a|]#\n", "<lt>", "#[a|]#\n"}, // as wide as a tab
		{2, "    #[a|]#\n", "<lt>", "  #[a|]#\n"},
	} {
		e := newTest(t, c.in)
		e.view.doc.tab, e.view.doc.indent = c.tab, "\t"
		feed(t, e, c.keys)
		if got := shown(e); got != c.want {
			t.Errorf("tabs of %d: %s in %q gives %q, want %q", c.tab, c.keys, c.in, got, c.want)
		}
	}
}
