package editor

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestNamesAt(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"see a/b.sv|, or", "a/b.sv"},
		{"`include \"my |file.svh\"", "my file.svh file.svh"},
		{"+incdir+$A/in|c", "+incdir+$A/inc $A/inc"},
		{"-I/usr/inc|lude", "-I/usr/include /usr/include"},
		{"P=a|a:bb", "P=aa:bb aa:bb aa"},
		{"in a.go:12:3|: oh", "a.go:12:3: a.go:12:3 3: 3"},
		{"a | b", ""},
		{"don't a|b", "ab"},
		{"|", ""},
	} {
		at := strings.Index(c.line, "|")
		if got := strings.Join(namesAt(strings.Replace(c.line, "|", "", 1), at), " "); got != c.want {
			t.Errorf("%s gives %q, want %q", c.line, got, c.want)
		}
	}
}

func TestGotoFile(t *testing.T) {
	project(t, "a.txt=sub/b.txt $HEKA_D/b.txt:2:3 nope.txt\n(see https://x.org/a_(b).)\n", "sub/b.txt=one\ntwo\n")
	t.Setenv("HEKA_D", "sub")
	e := withServers(t)
	e.Resize(100, 30)
	opened := ""
	e.openURL = func(s string) error { opened = s; return nil }
	feed(t, e, ":open a.txt<ret>gf")
	wantAt(t, e, "sub/b.txt:1:1")
	feed(t, e, "<C-o>f$gf")
	wantAt(t, e, "sub/b.txt:2:3")
	feed(t, e, "<C-o>")
	wantAt(t, e, "a.txt:1:11")
	feed(t, e, "glgf")
	wantStatus(t, e, "there is no file nope.txt")
	var names []string
	for _, d := range e.docs {
		names = append(names, d.Name())
	}
	if _, err := os.Stat("nope.txt"); err == nil || slices.Contains(names, "nope.txt") || len(names) > 3 {
		t.Errorf("there is now %q", names)
	}
	feed(t, e, "jghfxgf")
	if opened != "https://x.org/a_(b)" {
		t.Errorf("opened is %q", opened)
	}
}

func TestLinks(t *testing.T) {
	project(t, "go.mod=", "a.go=one two six b.go\n", "b.go=x\nyy\n")
	e := withServers(t, testServer())
	e.Resize(100, 30)
	opened := ""
	e.openURL = func(s string) error { opened = s; return nil }
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	answer(s, "textDocument/documentLink", fmt.Sprintf(`[{"range":%s,"target":"https://x.org/"},{"range":%s,"data":7},{"range":%s,"target":"file:///bin/sh?x"},{"range":%s,"target":"mailto:x"}]`,
		rng(0, 0, 3), rng(0, 4, 7), rng(5, 0, 1), rng(0, 8, 11)))
	answer(s, "documentLink/resolve", fmt.Sprintf(`{"range":%s,"target":%q}`, rng(0, 4, 7), uriOf(t, "b.go")+"#L2,2"))
	asked(t, e, "gf")
	if opened != "https://x.org/" {
		t.Errorf("opened is %q", opened)
	}
	asked(t, e, "ftgf")
	wantAt(t, e, "b.go:2:2")
	feed(t, e, "<C-o>")
	asked(t, e, "fsgf")
	wantStatus(t, e, "heka does not open mailto:x")
	asked(t, e, "fbgf") // which the server says nothing of
	wantAt(t, e, "b.go:2:2")
}

func TestHintsSay(t *testing.T) {
	e, s := upkeepTest(t, "x := f(1, 2)\nyy\n")
	d := e.view.doc
	until(t, e, "ready", allReady(e))
	at := func(line int) string {
		return fmt.Sprintf(`{"uri":%q,"range":%s}`, uriOf(t, "a.go"), rng(line, 0, 1))
	}
	long := strings.Repeat("long", 20)
	answer(s, "textDocument/inlayHint", "["+hint(0, 1, long, 1, "")+","+hint(0, 7, "a:", 2, "")+"]")
	serverDoes(s, "ask", "workspace/inlayHint/refresh", `null`)
	until(t, e, "shown", func() bool { return len(d.lineHints(0)) == 2 })
	answer(s, "textDocument/hover", `{"contents":"the hover"}`)
	answer(s, "inlayHint/resolve", fmt.Sprintf(`{"position":{"line":0,"character":1},"label":[{"value":%q,"tooltip":{"kind":"markdown","value":"the **type**"},"location":%s}],"tooltip":"all of it"}`, long, at(1)))
	said := func() string {
		if e.Hover() == nil {
			return ""
		}
		var out []string
		for _, l := range e.Hover().lines {
			for _, s := range l.Spans {
				out = append(out, s.Text)
			}
		}
		return strings.Join(out, "|")
	}
	asked(t, e, "gg<space>k")
	if got := said(); got != "the hover|"+long+"|the |type|all of it" {
		t.Errorf("it says %q", got)
	}
	feed(t, e, "<esc>gH")
	wantAt(t, e, "a.go:2:1")
	feed(t, e, "gH")
	wantStatus(t, e, "there is no inlay hint here")
	answer(s, "inlayHint/resolve", hint(0, 7, "a:", 2, ""))
	feed(t, e, "ggf1gH")
	wantStatus(t, e, "there is no place")
	if i := slices.IndexFunc(d.lineHints(0), func(h InlayHint) bool { return h.At == 7 }); i < 0 {
		t.Error("the hint is gone")
	}
}
