package editor

import (
	"fmt"
	"testing"
)

func TestMatches(t *testing.T) {
	for _, c := range [][2]string{
		{"", "[]"},
		{"/ab", "[0:2 3:5 6:8]"}, // while it is typed
		{"/ab<ret>", "[0:2 3:5 6:8]"},
		{"/ab<ret>n", "[0:2 3:5 6:8]"},
		{"/ab<ret><esc>", "[]"},
		{"/ab<ret><esc>n", "[0:2 3:5 6:8]"},
		{"/ab<ret>/c<esc>", "[0:2 3:5 6:8]"}, // as it was before
		{"/ab<ret>/c", "[8:9]"},
		{"/ab<esc>", "[]"},
		{"/(<ret>", "[]"},
		{"/x*<ret>", "[]"}, // matches of nothing
		{"/^ab$<ret>", "[0:2 3:5]"},
		{"/ab<ret>ix<esc>", "[0:2 4:6 7:9]"},
		{"/ab<ret>v<esc>", "[]"},
		{"vl*", "[0:2 3:5 6:8]"},
		{"vl*<esc>", "[]"},
	} {
		e := newTest(t, "#[a|]#b\nab\nabc\n")
		e.options.SearchHighlights = true
		feed(t, e, c[0])
		var got []string
		for _, r := range e.Matches(e.view.doc, 0, e.view.doc.text.Len()) {
			got = append(got, fmt.Sprintf("%d:%d", r.From(), r.To()))
		}
		if fmt.Sprint(got) != c[1] {
			t.Errorf("after %s it marks %v, want %s", c[0], got, c[1])
		}
	}
	e := newTest(t, "#[a|]#b\nab\n")
	feed(t, e, "/ab<ret>")
	if got := e.Matches(e.view.doc, 0, 5); got != nil {
		t.Errorf("without the setting it marks %v", got)
	}
}
