package editor

import "testing"

func TestFilterSelections(t *testing.T) {
	const three = "#[ab|]# #(cd|)# #(ae|)#\n"
	for _, c := range [][3]string{
		{three, "Ka<ret>", "#[ab|]# cd #(ae|)#\n"},
		{three, "Kd<ret>", "ab #[cd|]# ae\n"}, // the primary goes
		{three, "<A-K>a<ret>", "ab #[cd|]# ae\n"},
		{three, "K^a.$<ret>", "#[ab|]# cd #(ae|)#\n"}, // each is looked at on its own
		{three, "Kx<ret>", three},
		{three, "<A-K>.<ret>", three},
		{three, "Ka<esc>", three},
		{three, "K(<ret>", three},
		{"#[a|]#b cd ae\n", "/c<ret>%s\\w+<ret>Kc<ret>", "ab #[cd|]# ae\n"},
		{"#[a|]#b cd ae\n", "/c<ret>%<A-s>K<ret>", "#[ab cd ae|]#\n"},
	} {
		e := newTest(t, c[0])
		feed(t, e, c[1])
		if got := formatSel(e.view.doc.text.String(), e.view.sel); got != c[2] {
			t.Errorf("%s gives %q, want %q", c[1], got, c[2])
		}
	}
	e := newTest(t, three)
	feed(t, e, "Kx<ret>")
	wantError(t, e, "no selection matches")
	feed(t, e, "<A-K>.<ret>")
	wantError(t, e, "none would be left")
}

func TestFilterHexSelections(t *testing.T) {
	e := inHex(t, "abcabd", "")
	feed(t, e, "%s61 62<ret>")
	if n := e.view.sel.Len(); n != 2 {
		t.Fatalf("%d are selected", n)
	}
	feed(t, e, "K6162<ret>")
	if n := e.view.sel.Len(); n != 2 {
		t.Errorf("%d are kept", n)
	}
	feed(t, e, "K64<ret>")
	wantError(t, e, "no selection matches")
	checkHex(t, e)
}
