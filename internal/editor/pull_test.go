package editor

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/lsp"
)

func report(uri, id string, found ...string) string {
	return fmt.Sprintf(`"uri":%q,"kind":"full","resultId":%q,"items":[%s]`, uri, id, strings.Join(found, ","))
}

func TestPull(t *testing.T) {
	project(t, "go.mod=", "a.go=one two\n", "b.go=bee\n", "c.go=sea\n")
	e := withServers(t, testServer("pull"))
	e.Resize(120, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	d := e.view.doc
	s := d.servers[0]
	asked := func(method string) string {
		var all map[string]json.RawMessage
		ask(t, s, "test/asked", nil, &all)
		return string(all[method])
	}
	found := func(want string) func() bool { return func() bool { return foundIn(d) == want } }
	const one, project = "textDocument/diagnostic", "workspace/diagnostic"
	until(t, e, "first", func() bool { return len(d.upkeep) == 1 && d.upkeep[0].cancel == nil && s.projects["x"].cancel == nil })

	// What was said of others along with it counts too.
	answer(s, one, `{`+report(uriOf(t, "a.go"), "1", diag(1, 0, 4, 7, "A"))+`,"relatedDocuments":{`+fmt.Sprintf("%q", uriOf(t, "b.go"))+`:{`+report("", "b1", diag(1, 0, 0, 3, "B"))+`}}}`)
	answer(s, project, `{"items":[{`+report(uriOf(t, "a.go"), "old", diag(1, 0, 0, 3, "older"))+`},{`+report(uriOf(t, "c.go"), "c1", diag(2, 0, 0, 3, "C"))+`}]}`)
	serverDoes(s, "ask", "workspace/diagnostic/refresh", `null`)
	until(t, e, "found", found(`error A="two"`))
	until(t, e, "found elsewhere", func() bool { return len(s.known()) == 3 })
	if got := foundIn(d); got != `error A="two"` {
		t.Errorf("what is said of all files is taken for newer: %s", got)
	}
	// What comes by itself stands beside it.
	publish(t, e, s, "a.go", -1, diag(1, 0, 0, 3, "P"))
	if got := foundIn(d); got != `error P="one", error A="two"` {
		t.Errorf("together there are %s", got)
	}
	publish(t, e, s, "a.go", -1, diag(1, 0, 4, 7, "A"))
	if got := foundIn(d); got != `error A="two"` {
		t.Errorf("the same from both is %s", got)
	}
	publish(t, e, s, "a.go", -1)
	serverDoes(s, "ask", "workspace/diagnostic/refresh", `null`)
	until(t, e, "found once more", found(`error A="two"`))

	// If it is unchanged it is still where it was, as the text is now.
	answer(s, one, `{"kind":"unchanged","resultId":"2"}`)
	n := e.counts(t)[one]
	feed(t, e, "dd")
	until(t, e, "asked again", func() bool { return e.counts(t)[one] > n && d.upkeep[0].cancel == nil && !d.upkeep[0].waits })
	if got := asked(one); !strings.Contains(got, `"previousResultId":"1"`) || !strings.Contains(got, `"identifier":"x"`) {
		t.Errorf("asked is %s", got)
	}
	if got := foundIn(d); got != `error A="o"` { // at the same place, 4 to the end
		t.Errorf("unchanged there are %s", got)
	}

	// Another document is asked about when this one changes.
	feed(t, e, ":open b.go<ret>")
	if got := foundIn(e.view.doc); got != `error B="bee"` {
		t.Errorf("in the other are %s", got)
	}
	b := e.view.doc
	until(t, e, "asked", func() bool { return len(b.upkeep) == 1 && b.upkeep[0].cancel == nil })
	answer(s, one, `{`+report("", "3", diag(1, 0, 0, 1, "new"))+`}`)
	feed(t, e, "d")
	until(t, e, "asked for both", found(`error new="e"`))

	// A server that has no time is asked again.
	answer(s, one, `"later"`)
	n = e.counts(t)[one]
	feed(t, e, ":w<ret>")
	until(t, e, "asked after no", func() bool { return e.counts(t)[one] > n+2 })

	// Closed, what is said of all files counts for it again.
	answer(s, project, `{"items":[{`+report(uriOf(t, "a.go"), "5")+`},{`+report(uriOf(t, "b.go"), "5")+`},{`+report(uriOf(t, "c.go"), "5")+`}]}`)
	feed(t, e, ":buffer-close!<ret>")
	until(t, e, "mended", func() bool { return len(s.pulled[pulledKey{"x", b.path}].list) == 0 })

	serverDoes(s, "notify", "x", `null`)
	feed(t, e, ":lsp-stop<ret>")
	if got := foundIn(d); got != "" {
		t.Errorf("without a server there are %s", got)
	}
}

func TestRelated(t *testing.T) {
	project(t, "go.mod=", "a.go=one two\nthree\n", "b.go=b\nbee\n")
	e := withServers(t, testServer())
	e.Resize(120, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	d := e.view.doc
	s := d.servers[0]
	related := func(line int, places ...string) string {
		return strings.TrimSuffix(diag(1, line, 0, 3, "twice"), "}") + `,"codeDescription":{"href":"https://x.y/c1"},"relatedInformation":[` + strings.Join(places, ",") + `]}`
	}
	at := func(file string, line int, message string) string {
		return fmt.Sprintf(`{"location":%s,"message":%q}`, loc(t, file, line, 0, 2), message)
	}
	publish(t, e, s, "a.go", -1, related(0, at("a.go", 1, "declared here")))
	feed(t, e, "jOnew<esc>gg") // it moves with the text
	answer(s, "textDocument/hover", `null`)
	waitAsk := func(keys string) { t.Helper(); asked(t, e, keys) }
	waitAsk("<space>k")
	var said []string
	for _, l := range e.Hover().Lines() {
		line := ""
		for _, sp := range l.Spans {
			line += sp.Text
		}
		said = append(said, line)
	}
	if got := strings.Join(said, "|"); got != "error: twice [c1]|https://x.y/c1|a.go:3: declared here" {
		t.Errorf("it says %s", got)
	}
	feed(t, e, "<esc>gR")
	wantAt(t, e, "a.go:3:1")
	feed(t, e, "<C-o>")
	wantAt(t, e, "a.go:1:1")
	publish(t, e, s, "a.go", -1, related(0, at("a.go", 1, "this"), at("b.go", 1, "and this")))
	feed(t, e, "gR<down><ret>")
	wantAt(t, e, "b.go:2:1")
	feed(t, e, "gR")
	wantStatus(t, e, "nothing here")
}

func TestRealPull(t *testing.T) {
	if _, err := exec.LookPath("gopls"); err != nil || testing.Short() {
		t.Skip("not installed, or the test is to be short")
	}
	project(t, "go.mod=module x\n\ngo 1.26\n", "a.go=package x\n\nvar a = 1\n\nvar b = 2\n", "b.go=package x\n\nvar c = a\n")
	e := withServers(t, lsp.Server{Name: "gopls", Command: []string{"gopls"}, Languages: []string{"go"}, Roots: []string{"go.mod"}, Settings: map[string]any{"pullDiagnostics": true}})
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	d := e.view.doc
	if len(d.servers[0].client.Pulls()) == 0 {
		t.Skip("this gopls is not to be asked")
	}
	feed(t, e, "4jwwca<esc>") // and now there are two
	until(t, e, "found", func() bool { return strings.Contains(foundIn(d), "redeclared") })
	// It says by itself what it answers too, which is to show once.
	s := d.servers[0]
	until(t, e, "answered", func() bool { return len(s.pulled[pulledKey{"", d.path}].list) > 0 && s.diagnostics[d.path] != nil })
	if len(d.diagnostics) != 2 || len(s.known()[d.path]) != 2 {
		t.Errorf("there are %s", foundIn(d))
	}
	feed(t, e, "]D")
	feed(t, e, "gR")
	if got := whereIs(e); !strings.HasPrefix(got, "a.go:3:") && !strings.HasPrefix(got, "a.go:5:") {
		t.Errorf("it goes to %s", got)
	}
}
