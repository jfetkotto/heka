package editor

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/text"
)

var allInlays = InlayOptions{Show: true, Parameters: true, Types: true, Length: 30}

// withHints returns a line as it is on the screen, with hints in brackets.
func withHints(d *Document, line int) string {
	var sb strings.Builder
	at := d.text.LineStart(line)
	for _, h := range d.lineHints(line) {
		sb.WriteString(d.text.Text(at, h.At) + "[" + h.Text + "]")
		at = h.At
	}
	return sb.String() + d.text.Text(at, d.text.LineEnd(line))
}

func (e *Editor) counts(t *testing.T) map[string]int {
	t.Helper()
	out := map[string]int{}
	ask(t, e.view.doc.servers[0], "test/counts", nil, &out)
	return out
}

func upkeepTest(t *testing.T, file string) (*Editor, *server) {
	project(t, "go.mod=", "a.go="+file)
	e := withServers(t, testServer("tokens"))
	e.options.SemanticHighlighting, e.options.InlayHints = true, allInlays
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	s := e.view.doc.servers[0]
	return e, s
}

func TestSemanticTokens(t *testing.T) {
	e, s := upkeepTest(t, "package a\n\nfunc f(foo int) { return foo }\n")
	const all = `{"resultId":"1","data":[2,7,3,1,1, 0,18,3,1,0]}`
	answer(s, "textDocument/semanticTokens/full", all)
	answer(s, "textDocument/semanticTokens/full/delta", `{"resultId":"1","edits":[]}`) // for the refresh, if the first was not
	d := e.view.doc
	until(t, e, "ready", allReady(e))
	serverDoes(s, "ask", "workspace/semanticTokens/refresh", `null`) // the first can have been too early
	until(t, e, "known", func() bool { return scopesOf(e, "variable.parameter") == "foo foo" })
	waitParsed(t, e)
	if got := scopesOf(e, "variable.parameter"); got != "foo foo" {
		t.Errorf("parameters are %q once it is parsed", got)
	}
	if scopesOf(e, "keyword") == "" {
		t.Error("the syntax is lost")
	}

	// They follow what is typed before there is another answer.
	answer(s, "textDocument/semanticTokens/full/delta", `{"resultId":"2","edits":[{"start":5,"deleteCount":5}]}`)
	feed(t, e, "ggjjwwwibar<esc>")
	if got := d.text.Line(0); got != 0 || !strings.Contains(d.text.String(), "bar") {
		t.Fatalf("the text is %q", d.text.String())
	}
	if got := len(d.named(0, d.text.Len())); got != 2 {
		t.Errorf("there are %d tokens after a change", got)
	}
	until(t, e, "a delta", func() bool { return len(d.named(0, d.text.Len())) == 1 })
	var all2 map[string]json.RawMessage
	ask(t, s, "test/asked", nil, &all2)
	if got := string(all2["textDocument/semanticTokens/full/delta"]); !strings.Contains(got, `"previousResultId":"1"`) {
		t.Errorf("asked is %s", got)
	}

	// A delta that makes no sense, or no time, is no reason to go without.
	answer(s, "textDocument/semanticTokens/full/delta", `{"edits":[{"start":50,"deleteCount":5}]}`)
	serverDoes(s, "ask", "workspace/semanticTokens/refresh", `null`)
	until(t, e, "all again", func() bool { return len(d.named(0, d.text.Len())) == 2 })
	n := e.counts(t)["textDocument/semanticTokens/full"]
	answer(s, "textDocument/semanticTokens/full/delta", `"later"`)
	serverDoes(s, "ask", "workspace/semanticTokens/refresh", `null`)
	until(t, e, "asked again", func() bool { return e.counts(t)["textDocument/semanticTokens/full"] > n && d.upkeep[0].cancel == nil })

	// Nothing is asked for nothing.
	n = e.counts(t)["textDocument/semanticTokens/full"]
	feed(t, e, "jkhl")
	if got := e.counts(t)["textDocument/semanticTokens/full"]; got != n {
		t.Errorf("it is asked %d times more for moving about", got-n)
	}
	e.options.SemanticHighlighting = false
	e.newUpkeep()
	if got := d.named(0, d.text.Len()); len(got) > 0 {
		t.Errorf("there still are %v", got)
	}
}

func TestTokenScope(t *testing.T) {
	for _, c := range []struct{ token, mods, syntax, want string }{
		{"parameter", "", "variable", "variable.parameter"},
		{"variable", "", "constant", "variable"},
		{"variable", "readonly", "variable", "constant"},
		{"variable", "readonly defaultLibrary", "", "constant.builtin"},
		{"function", "", "function.method", ""},
		{"type", "defaultLibrary", "type", "type.builtin"},
		{"keyword", "", "keyword.control", ""},
		{"keyword", "", "variable", "keyword"},
		{"keyword", "", "type.builtin", ""},
		{"string", "", "constant.character.escape", ""},
		{"comment", "", "", "comment"},
		{"lifetime", "", "label", "semantic.lifetime"},
	} {
		if got := tokenScope(lsp.Token{Type: c.token, Modifiers: strings.Fields(c.mods)}, c.syntax); got != c.want {
			t.Errorf("%s (%s) on %q is %q, want %q", c.token, c.mods, c.syntax, got, c.want)
		}
	}
}

func hint(line, char int, label string, kind int, more string) string {
	return fmt.Sprintf(`{"position":{"line":%d,"character":%d},"label":%q,"kind":%d%s}`, line, char, label, kind, more)
}

func TestInlayHints(t *testing.T) {
	e, s := upkeepTest(t, "x := f(1, 2)\nyy\n")
	d := e.view.doc
	until(t, e, "ready", allReady(e))
	answer(s, "textDocument/inlayHint", "["+hint(0, 7, "a:", 2, `,"paddingRight":true`)+","+hint(0, 10, "b:", 2, `,"paddingRight":true`)+","+
		hint(0, 1, "int", 1, `,"paddingLeft":true,"textEdits":[{"range":`+rng(0, 1, 1)+`,"newText":" int"}]`)+"]")
	serverDoes(s, "ask", "workspace/inlayHint/refresh", `null`)
	until(t, e, "shown", func() bool { return withHints(d, 0) == "x[ int] := f([a: ]1, [b: ]2)" })
	// The answer stays the same from here on, so look before there is another.
	answer(s, "textDocument/inlayHint", `"error`+`"`)

	for _, c := range []struct{ off, want int }{{0, 0}, {1, 5}, {6, 10}, {7, 14}, {10, 20}, {12, 22}, {14, 1}} {
		if got := d.shownColumn(c.off); got != c.want {
			t.Errorf("%d is in column %d, want %d", c.off, got, c.want)
		}
	}
	for _, c := range []struct{ col, want int }{{0, 0}, {1, 1}, {4, 1}, {5, 1}, {6, 2}, {12, 7}, {14, 7}, {15, 8}, {99, 12}} {
		if got := d.atShownColumn(0, c.col); got != c.want {
			t.Errorf("column %d is %d, want %d", c.col, got, c.want)
		}
	}
	// Going down keeps to the text, not to what is shown.
	feed(t, e, "gglj")
	wantAt(t, e, "a.go:2:2")

	// What is typed goes to the right side of them.
	feed(t, e, "gglizz<esc>")
	if got := withHints(d, 0); got != "xzz[ int] := f([a: ]1, [b: ]2)" {
		t.Errorf("after typing it is %s", got)
	}
	feed(t, e, "f1;i9<esc>")
	if got := withHints(d, 0); got != "xzz[ int] := f([a: ]91, [b: ]2)" {
		t.Errorf("after typing more it is %s", got)
	}
	feed(t, e, "xs, <ret>") // deletes nothing that a hint is in the middle of
	feed(t, e, "<esc>uuu")

	// One can become text, and only if the server says how.
	answer(s, "textDocument/inlayHint", "["+hint(0, 7, "a:", 2, "")+","+hint(0, 1, "int", 1, `,"textEdits":[{"range":`+rng(0, 1, 1)+`,"newText":" int"}]`)+"]")
	serverDoes(s, "ask", "workspace/inlayHint/refresh", `null`)
	until(t, e, "shown again", func() bool { return withHints(d, 0) == "x[int] := f([a:]1, 2)" && d.upkeep[1].since.Empty() })
	feed(t, e, "ggf1")
	e.setSelection(e.view, edit.Select(0, edit.Point(7)))
	answer(s, "inlayHint/resolve", hint(0, 7, "a:", 2, ""))
	feed(t, e, "<space>i")
	wantStatus(t, e, "cannot be written")
	e.setSelection(e.view, edit.Select(0, edit.Point(0)))
	feed(t, e, "<space>i")
	wantDoc(t, e, "x int := f(1, 2)\nyy\n")

	feed(t, e, ":toggle-inlay-hints<ret>")
	if got := withHints(d, 0); strings.Contains(got, "[") {
		t.Errorf("hidden it is %s", got)
	}
}

func TestInlayOptions(t *testing.T) {
	all := []lsp.InlayHint{{Label: "a:", Kind: lsp.InlayParameter}, {Label: "map[string]int", Kind: lsp.InlayType, Left: true}, {Label: "= 1"}}
	for _, c := range []struct {
		o    InlayOptions
		want string
	}{
		{allInlays, "[a:][ map[string]int][= 1]"},
		{InlayOptions{Parameters: true, Length: 5}, "[a:][= 1]"},
		{InlayOptions{Types: true, Length: 5}, "[ map[…][= 1]"},
	} {
		got := ""
		for _, h := range inlayHints(all, c.o, lsp.UTF8, text.New("")) {
			got += "[" + h.Text + "]"
		}
		if got != c.want {
			t.Errorf("%+v gives %s, want %s", c.o, got, c.want)
		}
	}
}

// Only a part of a long text is asked about, and more of it as it is scrolled.
func TestInlayRange(t *testing.T) {
	e, s := upkeepTest(t, strings.Repeat("x\n", 1000))
	until(t, e, "ready", allReady(e))
	asked := func() string {
		var all map[string]json.RawMessage
		ask(t, s, "test/asked", nil, &all)
		return string(all["textDocument/inlayHint"])
	}
	first := asked()
	if !strings.Contains(first, `"start":{"character":0,"line":0}`) || strings.Contains(first, `"line":1000`) {
		t.Errorf("asked is %s", first)
	}
	feed(t, e, "jjj")
	if got := e.counts(t)["textDocument/inlayHint"]; got != 1 {
		t.Errorf("it is asked %d times", got)
	}
	feed(t, e, "500gg")
	if got := asked(); got == first {
		t.Error("nothing is asked of what is in view now")
	}
}

func TestRealUpkeep(t *testing.T) {
	if testing.Short() {
		t.Skip("the test is to be short")
	}
	t.Run("gopls", func(t *testing.T) {
		if _, err := exec.LookPath("gopls"); err != nil {
			t.Skip("not installed")
		}
		project(t, "go.mod=module x\n\ngo 1.26\n", "a.go=package x\n\nfunc f(count int) int { return count }\n\nvar a = f(1)\n")
		e := withServers(t, lsp.Server{Name: "gopls", Command: []string{"gopls"}, Languages: []string{"go"}, Roots: []string{"go.mod"},
			Settings: map[string]any{"semanticTokens": true, "hints": map[string]any{"parameterNames": true}}})
		e.options.SemanticHighlighting, e.options.InlayHints = true, allInlays
		e.Resize(100, 30)
		feed(t, e, ":open a.go<ret>")
		until(t, e, "coloured", func() bool { return scopesOf(e, "variable.parameter") == "count count" })
		until(t, e, "hinted", func() bool { return withHints(e.view.doc, 4) == "var a = f([count: ]1)" })
	})
	t.Run("sigils", func(t *testing.T) {
		if _, err := exec.LookPath("sigils"); err != nil {
			t.Skip("not installed")
		}
		project(t, ".sigils.yaml=filelists: [f.f]\n", "f.f=a.sv\n", "a.sv=module a #(parameter int W = 2) (input logic [W-1:0] x);\nendmodule\n")
		e := withServers(t, lsp.Server{Name: "sigils", Command: []string{"sigils"}, Languages: []string{"systemverilog"}, Roots: []string{".sigils.yaml"}})
		e.options.SemanticHighlighting = true
		e.Resize(100, 30)
		feed(t, e, ":open a.sv<ret>")
		until(t, e, "known", func() bool { return len(e.view.doc.named(0, e.view.doc.text.Len())) > 2 })
		for _, n := range e.view.doc.named(0, e.view.doc.text.Len()) {
			t.Log(e.view.doc.text.Text(n.From, n.To), n.Type, n.Modifiers)
		}
	})
}

// The server can show another file, in the same view, while heka waits for the rest of a hint.
func TestInlayElsewhere(t *testing.T) {
	for _, other := range []string{"x\n", "ONE two\n"} { // shorter, and as long
		project(t, "go.mod=", "a.go=one two\n", "b.go="+other)
		e := withServers(t, testServer("tokens"))
		e.options.InlayHints = InlayOptions{Show: true, Types: true, Length: 20}
		e.Resize(100, 30)
		feed(t, e, ":open a.go<ret>")
		until(t, e, "ready", allReady(e))
		d, s := e.view.doc, e.view.doc.servers[0]
		const hint = `{"position":{"line":0,"character":7},"label":"int","kind":1`
		answer(s, "textDocument/inlayHint", "["+hint+"}]")
		answer(s, "inlayHint/resolve", hint+`,"textEdits":[`+textEdit(0, 7, 7, " int")+"]}")
		e.newUpkeep()
		until(t, e, "hinted", func() bool { return withHints(d, 0) == "one two[int]" })
		feed(t, e, "x")
		s.commands = []*runningCommand{{}} // without one it may not show anything
		serverDoes(s, "ask", "window/showDocument", fmt.Sprintf(`{"uri":%q}`, uriOf(t, "b.go")))
		for asked := false; !asked; { // it is to be there, and not yet seen to
			select {
			case m := <-e.messages:
				if _, asked = m.(serverAsks); asked {
					e.messages <- m
				} else {
					e.Handle(m)
				}
			case <-time.After(30 * time.Second):
				t.Fatal("the server does not ask")
			}
		}
		feed(t, e, "<space>i")
		wantError(t, e, "the text has changed meanwhile")
		if a, b := docText(e, t, "a.go"), docText(e, t, "b.go"); a != "one two\n" || b != other {
			t.Errorf("a.go is %q and b.go %q", a, b)
		}
	}
}
