package editor

import (
	"strings"
	"testing"
)

func TestSearchHex(t *testing.T) {
	const data = "\x7fELF\x00\x01need\xffles in a haystack: needles\xff\x00\x01Need\xffle"
	for _, c := range []struct{ options, keys, want string }{
		{"", "/4c46<ret>", "4c46"},
		{"", "/4c 4<ret>", "4c46"},
		{"", "/0001<ret>", "0001"},
		{"", "/0001<ret>n", "0001"},
		{"", "/0001<ret>nn", "0001"},
		{"", "/0001<ret>N", "0001"},
		{"", "/ff..<ret>", "ff6c"},
		{"", "?ff<ret>", "ff"},
		{"", "/00000000<ret>", ""}, // which only an offset has
		{"", "/zz<ret>", ""},
		{"-e", "/464c457f<ret>", "464c457f"},
		{"-e", "/46010064<ret>", ""},
		{"-c 4", "/46 00<ret>", "46|00"},
		{"-c 4", "/46 00<ret>d", "0"},
		{"", "gx/need<ret>", "need"},
		{"", "gx/need<ret>n", "ne|ed"},
		{"", "gx/n.*s in<ret>", "need.les i|n"},
		{"", "/6e656564<ret>gxn", ""},
		{"", "%s6e65<ret>", "6e65|6e65"},
		{"", "/6e656564<ret>*n", "6e65|6564"},
		{"", "gx/d.les<ret>*n", ""},
	} {
		e := inHex(t, data, c.options)
		before := e.view.sel
		feed(t, e, c.keys)
		checkHex(t, e)
		var got []string
		for _, r := range e.view.sel.Ranges() {
			got = append(got, e.view.doc.text.Text(r.From(), r.To()))
		}
		_, bad := e.Status()
		if c.want == "" {
			if !bad && !strings.Contains(c.keys, "*") {
				t.Errorf("%q finds %q, after %v", c.keys, got, before)
			}
			continue
		}
		if s := strings.Join(got, "|"); s != c.want {
			t.Errorf("%q with %q selects %q, want %q", c.keys, c.options, s, c.want)
		}
	}
}

// Bytes that are not text can be looked for as well, from the text of the dump.
func TestSearchSelectedBytes(t *testing.T) {
	e := inHex(t, "a\xff.b--a\xffcb--a\xff.b", "")
	feed(t, e, "gxvlll*<esc>gggxgxn")
	h := e.view.doc.hex
	if r := h.bytesIn(e.view.sel.Primary()); r.From() != 0 && r.From() != 12 || r.Len() != 4 {
		t.Errorf("it is at %v: %s", r, e.view.doc.text)
	}
	if e.registers.values[searchRegister][0] != "a\xff\\.b" {
		t.Errorf("it looks for %q", e.registers.values[searchRegister])
	}
	feed(t, e, "/")
	if e.prompt.Label != "text /" {
		t.Errorf("the prompt is %q", e.prompt.Label)
	}
	feed(t, e, "<esc>gx?")
	if e.prompt.Label != "hex ?" {
		t.Errorf("the prompt is %q", e.prompt.Label)
	}
}
