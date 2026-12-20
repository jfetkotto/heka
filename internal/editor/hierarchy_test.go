package editor

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/lsp"
)

// treeOf shows the rows of the picker, with the chosen one marked.
func treeOf(e *Editor) string {
	p := e.Picker()
	if p == nil {
		return "no picker"
	}
	e.settlePicker()
	rows, chosen := p.Rows()
	var out []string
	for i, r := range rows {
		mark := ""
		if i == chosen {
			mark = "*"
		}
		out = append(out, mark+r.Graph+r.Item)
	}
	return strings.Join(out, "|")
}

func opened(t *testing.T, e *Editor, keys string) {
	t.Helper()
	asked(t, e, keys)
	until(t, e, "listed", func() bool { return e.picker == nil || !e.picker.loading })
}

func TestHierarchy(t *testing.T) {
	project(t, "go.mod=", "a.go=one two\none()\none()\n", "b.go=b\nb one()\n")
	e := withServers(t, testServer())
	e.Resize(120, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	item := func(name, file string, line int) string {
		return fmt.Sprintf(`{"name":%q,"kind":12,"uri":%q,"range":%s,"selectionRange":%[3]s,"data":{"x":%[1]q}}`, name, uriOf(t, file), rng(line, 0, 3))
	}
	answer(s, "textDocument/prepareCallHierarchy", "[]")
	opened(t, e, "gC")
	wantStatus(t, e, "there is no function here")
	answer(s, "textDocument/prepareCallHierarchy", "["+item("one", "a.go", 0)+"]")
	answer(s, "callHierarchy/incomingCalls", fmt.Sprintf(`[{"from":%s,"fromRanges":[%s,%s]},{"from":%s,"fromRanges":[%s]}]`,
		item("here", "a.go", 0), rng(1, 0, 3), rng(2, 0, 3), item("there", "b.go", 0), rng(1, 2, 5)))
	opened(t, e, "gC")
	if got, want := treeOf(e), "*▾ one|  ▸ here|  ▸ there"; got != want {
		t.Errorf("there is %q, want %q", got, want)
	}
	rows, _ := e.Picker().Rows()
	if rows[1].Detail != "function  a.go:2 (2 calls)" || rows[2].Detail != "function  b.go:2" {
		t.Errorf("the details are %q and %q", rows[1].Detail, rows[2].Detail)
	}
	// Each is asked for what is below it, with all that the server said of it.
	answer(s, "callHierarchy/incomingCalls", "null")
	opened(t, e, "<down><right>")
	if got, want := treeOf(e), "▾ one|*    here|  ▸ there"; got != want {
		t.Errorf("there is %q, want %q", got, want)
	}
	var said map[string]struct {
		Item struct{ Data struct{ X string } }
	}
	ask(t, s, "test/asked", nil, &said)
	if x := said["callHierarchy/incomingCalls"].Item.Data.X; x != "here" {
		t.Errorf("it was asked about %q", x)
	}
	feed(t, e, "<left>")
	if got, want := treeOf(e), "*▾ one|    here|  ▸ there"; got != want {
		t.Errorf("there is %q, want %q", got, want)
	}
	feed(t, e, "<left>")
	if got, want := treeOf(e), "*▸ one"; got != want {
		t.Errorf("there is %q, want %q", got, want)
	}
	feed(t, e, "<right><right><down>")
	answer(s, "callHierarchy/incomingCalls", `"error"`)
	opened(t, e, "<right>")
	if note := e.Picker().Note(); !strings.Contains(note, "something is wrong") {
		t.Errorf("it says %q", note)
	}
	// It goes to where the call is.
	feed(t, e, "<ret>")
	wantAt(t, e, "b.go:2:3")
	feed(t, e, "<C-o>")
	wantAt(t, e, "a.go:1:1")

	// What a function calls is where that is, as are types.
	answer(s, "callHierarchy/outgoingCalls", fmt.Sprintf(`[{"to":%s,"fromRanges":[%s]}]`, item("b", "b.go", 0), rng(1, 0, 3)))
	opened(t, e, "gO")
	feed(t, e, "b<ret>")
	wantAt(t, e, "b.go:1:1")
	feed(t, e, "<C-o>")
	answer(s, "textDocument/prepareTypeHierarchy", item("T", "a.go", 0)) // not a list
	answer(s, "typeHierarchy/supertypes", "["+item("Up", "b.go", 1)+"]")
	answer(s, "typeHierarchy/subtypes", "["+item("Down", "b.go", 1)+"]")
	opened(t, e, "gS")
	if got, want := treeOf(e), "*▾ T|  ▸ Up"; got != want {
		t.Errorf("there is %q, want %q", got, want)
	}
	opened(t, e, "<esc>gB")
	if got, want := treeOf(e), "*▾ T|  ▸ Down"; got != want {
		t.Errorf("there is %q, want %q", got, want)
	}
}

func TestRealHierarchy(t *testing.T) {
	if _, err := exec.LookPath("gopls"); err != nil || testing.Short() {
		t.Skip("not installed, or the test is to be short")
	}
	project(t, "go.mod=module x\n\ngo 1.26\n", "a.go=package x\n\nfunc a() {}\n\nfunc b() { a() }\n\nfunc c() { b(); a() }\n\ntype I interface{ M() }\n\ntype T struct{}\n\nfunc (T) M() {}\n")
	e := withServers(t, lsp.Server{Name: "gopls", Command: []string{"gopls"}, Languages: []string{"go"}, Roots: []string{"go.mod"}})
	e.Resize(120, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	opened(t, e, "3GwlgC")
	if got := treeOf(e); !strings.Contains(got, "a") || !strings.Contains(got, "  ▸ b") || !strings.Contains(got, "  ▸ c") {
		t.Errorf("the callers are %q", got)
	}
	opened(t, e, "<esc>7GwlgO")
	if got := treeOf(e); !strings.Contains(got, "  ▸ a") || !strings.Contains(got, "  ▸ b") {
		t.Errorf("it calls %q", got)
	}
	opened(t, e, "<esc>9GwlgB")
	if got := treeOf(e); !strings.Contains(got, "  ▸ T") {
		msg, _ := e.Status()
		t.Errorf("below it are %q (%s)", got, msg)
	}
}
