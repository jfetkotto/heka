package editor

import "testing"

func TestBlankLines(t *testing.T) {
	const below, above = "]<space>", "[<space>"
	for _, c := range [][3]string{
		{"a#[b|]#c\nd\n", below, "a#[b|]#c\n\nd\n"},
		{"a#[b|]#c\nd\n", above, "\na#[b|]#c\nd\n"},
		{"a#[b|]#c\nd\n", "3" + below, "a#[b|]#c\n\n\n\nd\n"},
		{"a#[b|]#c\nd\n", "2" + above, "\n\na#[b|]#c\nd\n"},
		{"#[abc\n|]#d\n", below, "#[abc\n|]#\nd\n"},
		{"x\n#[|abc\nd\n]#e\n", below, "x\n#[|abc\nd\n]#\ne\n"},
		{"x\n#[|abc\nd\n]#e\n", above, "x\n\n#[|abc\nd\n]#e\n"},
		{"#[a|]#\n#(b|)#\n", below, "#[a|]#\n\n#(b|)#\n\n"},
		{"#[a|]#\n#(b|)#\n", above, "\n#[a|]#\n\n#(b|)#\n"},
		{"#[a|]#b#(c|)#\nd\n", below, "#[a|]#b#(c|)#\n\nd\n"},
		{"#[a|]#", below, "#[a|]#\n"},
		{"#[a|]#", above, "\n#[a|]#"},
		{"a\r\n#[b|]#\r\n", below, "a\r\n#[b|]#\r\n\r\n"},
		{"a\n#[\n|]#b\n", below, "a\n#[\n|]#\nb\n"},
		{"  #[a|]#\nb\n", below + "u", "  #[a|]#\nb\n"},
		{"#[a|]#\nb\n", below + "jj.", "a\n\n#[b|]#\n\n"},
	} {
		e := newTest(t, c[0])
		feed(t, e, c[1])
		if got := shown(e); got != c[2] {
			t.Errorf("%q, %s gives\n%q, want\n%q", c[0], c[1], got, c[2])
		}
		if e.mode != Normal {
			t.Errorf("%q, %s leaves it in another mode", c[0], c[1])
		}
	}
}
