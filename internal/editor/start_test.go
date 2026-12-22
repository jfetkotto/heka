package editor

import (
	"os"
	"strings"
	"testing"
)

func menu(e *Editor) string {
	items, chosen := e.Start()
	var out []string
	for i, it := range items {
		s := it.Key
		if i == chosen {
			s = ">" + s
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func TestStart(t *testing.T) {
	project(t, "a=1", "b=2", "gone=3")
	dir := t.TempDir()
	begin := func() session {
		s := start(t, dir, allOn)
		s.ShowStart()
		return s
	}

	s := begin()
	if got := menu(s.Editor); got != ">f / e n t ? q" {
		t.Errorf("at first there is %q", got)
	}
	for _, c := range [][2]string{
		{"j", "f >/ e n t ? q"},
		{"kk", "f / e n t ? >q"},
		{"f<esc>", ">f / e n t ? q"}, // it is still there after a picker
		{":<esc>", ">f / e n t ? q"}, // and all commands work
		{"<space>b<esc>", ">f / e n t ? q"},
		{"i<esc>", ""}, // but not when one has begun to type
	} {
		feed(t, s.Editor, c[0])
		if got := menu(s.Editor); got != c[1] {
			t.Errorf("after %s there is %q, want %q", c[0], got, c[1])
		}
	}
	feed(t, s.Editor, ":open gone<ret>:open a<ret>:open b<ret>Mx:open a<ret>:q<ret>")
	s.close()
	if err := os.Remove("gone"); err != nil {
		t.Fatal(err)
	}

	s = begin()
	items, _ := s.Start()
	if got := menu(s.Editor); got != ">f l r / m e n t ? q" || items[1].Detail != "a" {
		t.Errorf("then there is %q with %v", got, items)
	}
	feed(t, s.Editor, "r")
	if got := rows(s.Editor); got != ">a b" {
		t.Errorf("the recent files are %q", got)
	}
	feed(t, s.Editor, "<esc>l")
	if got := s.view.doc.Name(); got != "a" || menu(s.Editor) != "" || len(s.docs) != 1 {
		t.Errorf("the last file is %s, and there is %q", got, menu(s.Editor))
	}
	feed(t, s.Editor, "<space>o")
	if got := rows(s.Editor); got != ">b" { // not the one in view
		t.Errorf("the recent files are %q", got)
	}
	feed(t, s.Editor, "<esc>:bc<ret>")
	if got := menu(s.Editor); got != "" {
		t.Errorf("it came back with %q", got)
	}
	s.close()

	for _, keys := range []string{"n", "<esc>", "<C-w>v"} {
		s = begin()
		feed(t, s.Editor, keys)
		if got := menu(s.Editor); got != "" {
			t.Errorf("after %s there is %q", keys, got)
		}
		s.close()
	}
	s = begin()
	feed(t, s.Editor, "q")
	if !s.Quit() {
		t.Error("q does not quit")
	}
	s.close()

	// What was lost is more urgent.
	s = begin()
	feed(t, s.Editor, "nilost<esc>")
	s.crash()
	s = begin()
	if got := menu(s.Editor); got != "" {
		t.Errorf("with something to recover there is %q", got)
	}
	s.close()
}
