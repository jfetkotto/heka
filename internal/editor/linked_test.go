package editor

import (
	"fmt"
	"testing"
	"time"
)

func TestLinkedEditing(t *testing.T) {
	project(t, "go.mod=", "a.go=<div id>x</div>\n")
	e := withServers(t, testServer("linked"))
	e.options.LinkedEditing = true
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	tags := func(pattern string) {
		answer(s, "textDocument/linkedEditingRange", fmt.Sprintf(`{"ranges":[%s,%s]%s}`, rng(0, 11, 14), rng(0, 1, 4), pattern))
	}
	linked := func() {
		t.Helper()
		until(t, e, "linked", func() bool { return len(e.linked.places) == 2 })
	}
	fresh := func(keys string) {
		t.Helper()
		feed(t, e, "<esc>%di<lt>div id>x<lt>/div><esc>gg"+keys)
		linked()
	}
	tags("")

	// The other one follows, as it is typed, and it is all one step to undo.
	fresh("l")
	feed(t, e, "ea")
	feed(t, e, "x")
	wantDoc(t, e, "<divx id>x</divx>")
	feed(t, e, "<backspace><backspace>")
	wantDoc(t, e, "<di id>x</di>")
	feed(t, e, "<esc>u")
	wantDoc(t, e, "<div id>x</div>")

	// So it does from the end to the start, where the cursor has to move along.
	fresh("f/l")
	feed(t, e, "ecsection")
	wantDoc(t, e, "<section id>x</section>")
	feed(t, e, "s")
	wantDoc(t, e, "<sections id>x</sections>")
	feed(t, e, "<esc>u")
	wantDoc(t, e, "<div id>x</div>")

	// A menu stays at the start of the word, which moves along as well.
	e.options.Completion = allHelp
	answer(s, "textDocument/completion", `[{"label":"divan"}]`)
	fresh("f/l")
	feed(t, e, "e<backspace>a")
	typing(t, e, "<backspace>")
	typing(t, e, "v")
	typing(t, e, "a")
	if c, d := e.completion, e.view.doc; c == nil || d.text.Text(c.start, e.cursor(e.view)) != "diva" {
		t.Errorf("the menu is not about diva in %q: %+v", d.text, c)
	}
	feed(t, e, "<C-y>")
	wantDoc(t, e, "<divan id>x</divan>")
	e.options.Completion = CompletionOptions{}

	// What is after a name is no part of it.
	fresh("l")
	feed(t, e, "ea a")
	wantDoc(t, e, "<div a id>x</div>")
	tags(`,"wordPattern":"[a-z]+"`)
	fresh("l")
	feed(t, e, "ea1")
	wantDoc(t, e, "<div1 id>x</div>")
	tags(`,"wordPattern":"(?<=x)"`) // which Go cannot read
	fresh("l")
	feed(t, e, "ea1")
	wantDoc(t, e, "<div1 id>x</div1>")

	// Nor does the other go if more than the name does, or with several cursors.
	fresh("l")
	feed(t, e, "xd")
	wantDoc(t, e, "")
	fresh("l")
	feed(t, e, "ft;d") // nothing to find, so it is the d
	wantDoc(t, e, "<iv id>x</iv>")
	fresh("l")
	feed(t, e, "hvllld")
	wantDoc(t, e, " id>x</div>")

	// An answer that does not fit the text is not used, and it can be turned off.
	answer(s, "textDocument/linkedEditingRange", fmt.Sprintf(`{"ranges":[%s,%s]}`, rng(0, 5, 7), rng(0, 1, 4)))
	feed(t, e, "<esc>%di<lt>div id>x<lt>/div><esc>ggl")
	for enough := time.After(300 * time.Millisecond); enough != nil; {
		select {
		case m := <-e.Messages():
			e.Handle(m)
		case <-enough:
			enough = nil
		}
	}
	feed(t, e, "eax")
	wantDoc(t, e, "<divx id>x</div>")
	e.options.LinkedEditing = false
	feed(t, e, "<esc>ggll")
	if e.linked.cancel != nil {
		t.Error("it is asked for")
	}
}

func TestExpandByServer(t *testing.T) {
	project(t, "go.mod=", "a.go=(one two)\n")
	e := withServers(t, testServer("linked"))
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	d := e.view.doc
	d.syntax = structure{} // as of a language without a grammar
	selected := func(want string) {
		t.Helper()
		r := e.view.sel.Primary()
		if got := d.text.Text(r.From(), r.To()); got != want {
			t.Errorf("%q is selected, want %q", got, want)
		}
	}
	answer(d.servers[0], "textDocument/selectionRange", fmt.Sprintf(`[{"range":%s,"parent":{"range":%s,"parent":{"range":%s}}}]`, rng(0, 1, 4), rng(0, 1, 8), rng(0, 0, 9)))
	asked(t, e, "ll<A-o>")
	selected("one")
	asked(t, e, "<A-o>")
	selected("one two")
	feed(t, e, "<A-i>")
	selected("one")
	asked(t, e, "2<A-o>")
	selected("(one two)")
	asked(t, e, "<A-o>")
	selected("(one two)")
	feed(t, e, "<A-i><A-i><A-i>")
	selected("n")
}
