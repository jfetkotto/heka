package editor

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func hinted(e *Editor) string {
	var out []string
	_, hints := e.Hints()
	for _, h := range hints {
		out = append(out, h.Keys+"="+h.Doc)
	}
	return strings.Join(out, "|")
}

func TestSeeRegisters(t *testing.T) {
	e := newTest(t, "#[one|]#\ntwo\n\tthree\n")
	e.options.KeyHints = true
	feed(t, e, "<space>\"")
	wantStatus(t, e, "the registers are empty")

	feed(t, e, "\"ayjx\"by2x\"cyggC\"dy,")
	e.registers.clip = &fakeClipboard{text: "from elsewhere"}
	feed(t, e, "ggQrzlQ\"")
	if got := hinted(e); !strings.HasPrefix(got, "+=…|") {
		t.Errorf("before the clipboard was read it says %s", got)
	}
	read := func() {
		until(t, e, "reads the clipboard", func() bool { return !strings.Contains(hinted(e), "+=…") })
	}
	read()
	want := "+=from elsewhere|@=(macro) rzl|a=one|b=two|c=(2 lines) two|d=(2 selections) o"
	if got := hinted(e); got != want {
		t.Errorf("after \" it says\n%s\nwant\n%s", got, want)
	}
	feed(t, e, "<esc>i<C-r>")
	read()
	if got := hinted(e); got != strings.Replace(want, "@=(macro) rzl|", "", 1) {
		t.Errorf("while typing it says %s", got)
	}
	feed(t, e, "a<esc>")
	if got := e.view.doc.text.String(); !strings.HasPrefix(got, "zonene\n") {
		t.Errorf("it inserts %q", got)
	}

	feed(t, e, "<space>\"")
	if got := rows(e); got != ">+  from elsewhere @  rzlmacro a  one b  two c  two2 lines d  o2 selections" {
		t.Errorf("there is %q", got)
	}
	e.Resize(120, 30)
	feed(t, e, "<down><down><down><down>")
	if v, note := e.picker.Preview(); v == nil || v.doc.text.String() != "two\n\tthree\n" {
		t.Errorf("the preview is %v, %q", v, note)
	}
}

func TestClipboardHint(t *testing.T) {
	for _, c := range []struct {
		clip fakeClipboard
		copy bool
		want string
	}{
		{fakeClipboard{}, false, "+=(empty)"},
		{fakeClipboard{err: errors.New("no")}, false, "+=(empty)"},
		{fakeClipboard{err: errors.New("no")}, true, "+=(2 selections) a"}, // the last that is known
		{fakeClipboard{}, true, "+=(2 selections) a"},
		{fakeClipboard{text: "one two three four five six seven eight"}, false, "+=one two three four five six…"},
	} {
		e := newTest(t, "#[a|]#\nb\n")
		e.options.KeyHints = true
		e.registers.clip = &c.clip
		if c.copy {
			feed(t, e, "C<space>y")
		}
		feed(t, e, "\"")
		until(t, e, "reads the clipboard", func() bool { return hinted(e) != "+=…" })
		if got := hinted(e); got != c.want {
			t.Errorf("it says %s, want %s", got, c.want)
		}
	}
}

func TestPickRegister(t *testing.T) {
	for _, c := range []struct{ in, keys, want string }{
		{"#[a|]#b", "y<space>\"<ret>", "a#[a|]#b"},
		{"#[a|]#b", "QrzQ<space>\"<ret>", "#[z|]#b"},
		{"#[a|]#b", "\"xyQrzQ<space>\"x<ret>", "z#[a|]#b"},
	} {
		e := newTest(t, c.in)
		feed(t, e, c.keys)
		if got := shown(e); got != c.want {
			t.Errorf("%s gives %s, want %s", c.keys, got, c.want)
		}
	}
}

func TestRegisterSummary(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"\n\n\tone\ttwo\nthree", "one two"},
		{" \n", "(only space)"},
		{strings.Repeat("é", 300), strings.Repeat("é", 100) + "…"},
		{"x" + strings.Repeat("é", 300), "x" + strings.Repeat("é", 99) + "…"},
	} {
		if got := (held{values: []string{c.in}}).summary(200); got != c.want {
			t.Errorf("%s is %s, want %s", fmt.Sprintf("%.20q", c.in), got, c.want)
		}
	}
}
