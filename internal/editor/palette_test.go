package editor

import (
	"strings"
	"testing"
)

func TestPalette(t *testing.T) {
	for _, c := range []struct{ name, in, keys, want string }{
		{"runs", "#[a|]#bcd", "<space>?delete_selection<ret>", "#[b|]#cd"},
		{"by what it does", "#[a|]#bcd", "<space>?'indentation 'insert !newline<esc>", "#[a|]#bcd"},
		{"is repeated", "#[a|]#bcd", "<space>?^delete_selection<ret>.", "#[c|]#d"},
		{"undo is not", "#[a|]#bcd", "dd<space>?^undo<ret>.", "#[c|]#d"},
		{"takes a character", "#[a|]#bcd", "<space>?^find_char<ret>cd", "#[d|]#"},
		{"in select mode", "#[a|]#bcd", "v<space>?^move_char_right<ret>d", "#[c|]#d"},
		{"in a macro", "#[a|]#bcd", "Q<space>?^delete_selection<ret>Qq", "#[c|]#d"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTest(t, c.in)
			feed(t, e, c.keys)
			if got := shown(e); got != c.want {
				t.Errorf("%s gives %q, want %q", c.keys, got, c.want)
			}
		})
	}

	e := newTest(t, "#[a|]#")
	feed(t, e, "<space>?^vsplit")
	if r, _ := e.picker.Rows(); len(r) != 1 || !strings.HasSuffix(r[0].Item, "Split the view side by side") || r[0].Detail != "C-w v, C-w C-v" {
		t.Errorf("there is %+v", r)
	}
	feed(t, e, "<C-u>:vsplit<ret>")
	if len(e.views) != 2 {
		t.Error(":vsplit was not run")
	}
	feed(t, e, "<space>?^:open<ret>")
	if e.prompt == nil || e.prompt.line != "open " {
		t.Error(":open does not ask for a file")
	}
	feed(t, e, "<esc><space>?^insert_newline")
	if r, _ := e.picker.Rows(); len(r) != 0 {
		t.Errorf("there is %+v, which is for insert mode", r)
	}
}
