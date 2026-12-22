package editor

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
)

func TestUses(t *testing.T) {
	e, s := upkeepTest(t, "ab := 1\nf(ab, ab)\n")
	e.options.SymbolHighlights = true
	d := e.view.doc
	until(t, e, "ready", allReady(e))
	highlights := fmt.Sprintf(`[{"range":%s,"kind":2},{"range":%s,"kind":3},{"range":%s},{"range":%s}]`, rng(1, 2, 4), rng(0, 0, 2), rng(1, 6, 8), rng(1, 6, 8))
	answer(s, "textDocument/documentHighlight", highlights)
	feed(t, e, "l")
	until(t, e, "found", func() bool { return len(e.Uses(d)) > 0 })
	if got := fmt.Sprint(e.Uses(d)); got != "[{0 2 true} {10 12 false} {14 16 false}]" {
		t.Errorf("uses are %s", got)
	}
	// They are the same wherever in it the cursor is, and are not asked for again.
	n := e.counts(t)["textDocument/documentHighlight"]
	feed(t, e, "h")
	if len(e.Uses(d)) != 3 {
		t.Error("they go away within the name")
	}
	feed(t, e, "i")
	if len(e.Uses(d)) > 0 {
		t.Error("they show while something is typed")
	}
	feed(t, e, "<esc>lll")
	if len(e.Uses(d)) > 0 {
		t.Error("they show away from the name")
	}
	if got := e.counts(t)["textDocument/documentHighlight"]; got != n {
		t.Errorf("asked %d times, and then %d", n, got)
	}

	e.setSelection(e.view, edit.Select(0, edit.Point(11)))
	asked(t, e, "<space>h")
	feed(t, e, "cxyz<esc>")
	wantDoc(t, e, "xyz := 1\nf(xyz, xyz)\n")

	e.options.SymbolHighlights = false
	feed(t, e, "gg")
	if e.uses.asked {
		t.Error("they are asked for when not wanted")
	}
}

func TestColours(t *testing.T) {
	e, s := upkeepTest(t, "a red b\n")
	d := e.view.doc
	until(t, e, "ready", allReady(e))
	e.options.ColourPreviews = true
	answer(s, "textDocument/documentColor", `[{"range":`+rng(0, 2, 5)+`,"color":{"red":1,"green":0,"blue":0,"alpha":1}}]`)
	answer(s, "textDocument/colorPresentation", `[{"label":"#f00"},{"label":"rgb","textEdit":{"range":`+rng(0, 2, 5)+`,"newText":"rgb(255, 0, 0)"}}]`)
	feed(t, e, "l")
	until(t, e, "shown", func() bool { return len(d.lineHints(0)) == 1 })
	if h := d.lineHints(0)[0]; h.At != 2 || h.Colour == nil || h.Colour.Red != 1 || d.shownColumn(2) != 4 {
		t.Errorf("there is %+v", h)
	}
	write := func(keys string) {
		t.Helper()
		feed(t, e, "<space>C")
		until(t, e, "answered", func() bool { return e.asking.cancel == nil })
		feed(t, e, keys)
	}
	e.setSelection(e.view, edit.Select(0, edit.Point(0)))
	write("")
	wantStatus(t, e, "no colour here")
	e.setSelection(e.view, edit.Select(0, edit.Point(3)))
	write("<down><ret>")
	wantDoc(t, e, "a rgb(255, 0, 0) b\n")
	feed(t, e, "u")
	e.setSelection(e.view, edit.Select(0, edit.Point(3)))
	write("<ret>")
	wantDoc(t, e, "a #f00 b\n")
}

func TestRealUses(t *testing.T) {
	if _, err := exec.LookPath("gopls"); err != nil || testing.Short() {
		t.Skip("not installed, or the test is to be short")
	}
	project(t, "go.mod=module x\n\ngo 1.26\n", "a.go=package x\n\nfunc f(n int) int { n = n + 1; return n }\n")
	e := withServers(t, lsp.Server{Name: "gopls", Command: []string{"gopls"}, Languages: []string{"go"}, Roots: []string{"go.mod"}})
	e.options.SymbolHighlights = true
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	feed(t, e, "jjfn;fn;") // in func, and the parameter
	until(t, e, "found", func() bool { return len(e.Uses(e.view.doc)) == 4 })
}

// Selecting the uses is only offered while there is a server that knows them.
func TestUsesOffered(t *testing.T) {
	const doc = "Select all uses of symbol in this file"
	check := func(when string, e *Editor, want bool) {
		t.Helper()
		feed(t, e, "<space>")
		_, hints := e.Hints()
		if got := slices.ContainsFunc(hints, func(h Hint) bool { return h.Keys == "h" && h.Doc == doc }); got != want {
			t.Errorf("%s: among the keys: %v", when, got)
		}
		feed(t, e, "?")
		if got := slices.ContainsFunc(e.picker.items, func(s string) bool { return strings.HasPrefix(s, "select_uses ") }); got != want {
			t.Errorf("%s: in the palette: %v", when, got)
		}
		feed(t, e, "<esc><esc>")
	}
	e, _ := upkeepTest(t, "ab := 1\n")
	e.options.KeyHints = true
	until(t, e, "ready", allReady(e))
	check("with a server", e, true)
	feed(t, e, ":lsp-stop<ret>")
	check("after it was stopped", e, false)

	e = newTest(t, "#[a|]#b\n")
	e.options.KeyHints = true
	check("without a file", e, false)

	project(t, "a.go=one\n")
	e = withServers(t, lsp.Server{Name: "none", Command: []string{"no-such-program"}, Languages: []string{"go"}, Optional: true})
	e.options.KeyHints = true
	feed(t, e, ":open a.go<ret>")
	check("with one that is not installed", e, false)
}
