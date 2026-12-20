package editor

import "testing"

func TestSort(t *testing.T) {
	for _, c := range []struct{ in, command, want string }{
		{"z\n#[c\na\nb\n|]#a\n", "sort", "z\n#[a\nb\nc\n|]#a\n"},
		{"z\n#[c\na\nb\n|]#a\n", "sort-reverse", "z\n#[c\nb\na\n|]#a\n"},
		{"#[c\na\nb\n|]#", "rsort", "#[c\nb\na\n|]#"},
		// Parts of lines bring in all of them, and the direction stays.
		{"lo#[|ng\nb\nsho]#rt\nz\n", "sort", "#[|b\nlong\nshort\n]#z\n"},
		// The last line has no end, and does not get one.
		{"#[b\na|]#", "sort", "#[a\nb|]#"},
		{"#[b\r\na\r\n|]#", "sort", "#[a\r\nb\r\n|]#"},
		// Each selection by itself, unless they share a line.
		{"#[b\na\n|]#x\n#(d\nc\n|)#", "sort", "#[a\nb\n|]#x\n#(c\nd\n|)#"},
		{"#[c\nb|]#b#(x\na\n|)#", "sort", "#[a\nbbx\nc\n|]#"},
		// Texts in lines change places, however long they are.
		{"f(#[ccc|]#, #(a|)#, #(|bb)#)\n", "sort", "f(#[a|]#, #(bb|)#, #(|ccc)#)\n"},
		{"f(#(a|)#, #(bb|)#, #[ccc|]#)\n", "sort-reverse", "f(#(ccc|)#, #(bb|)#, #[a|]#)\n"},
		{"#[b\n|]#x\n#(a|)#", "sort", "#[a\n|]#x\n#(b|)#"},
	} {
		e := newTest(t, c.in)
		feed(t, e, ":"+c.command+"<ret>")
		if got := shown(e); got != c.want {
			t.Errorf(":%s of %q gives %q, want %q", c.command, c.in, got, c.want)
		}
		before := e.view.doc.text.String()
		feed(t, e, ":"+c.command+"<ret>")
		wantStatus(t, e, "it is in order already")
		feed(t, e, "u") // in one step, as nothing was added to undo by the second
		txt, _ := parseSel(t, c.in)
		if got := e.view.doc.text.String(); got != txt || got == before {
			t.Errorf("undone it is %q, want %q", got, txt)
		}
	}
	e := newTest(t, "b a\n#[a|]#\n")
	feed(t, e, ":sort<ret>")
	wantError(t, e, "select the lines to sort")
	e = newTest(t, "#[b|]#\na\n") // from select mode
	feed(t, e, "vj:sort<ret>")
	wantDoc(t, e, "a\nb\n")
	if e.mode != Normal {
		t.Error("it is still selecting")
	}
}
