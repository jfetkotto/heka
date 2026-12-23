package editor

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/lsp"
)

// publish has the test server say what it found, and waits for that. A version
// less than 0 is not given.
func publish(t *testing.T, e *Editor, s *server, file string, version int, found ...string) {
	t.Helper()
	path, err := filepath.Abs(file)
	if err != nil {
		t.Fatal(err)
	}
	v := ""
	if version >= 0 {
		v = fmt.Sprintf(`"version":%d,`, version)
	}
	const last = `{"range":{"start":{},"end":{}},"message":"last"}`
	send := func(file, list string) {
		s.client.Notify("test/publish", json.RawMessage(fmt.Sprintf(`{"uri":%q,%s"diagnostics":[%s]}`, lsp.URI(file), v, list)))
	}
	delete(s.diagnostics, "/last")
	send(path, strings.Join(found, ","))
	send("/last", last)
	until(t, e, "published", func() bool { return s.diagnostics["/last"] != nil })
	delete(s.diagnostics, "/last")
}

func diag(severity, line, from, to int, message string) string {
	return fmt.Sprintf(`{"severity":%d,"range":%s,"message":%q,"code":"c%[1]d"}`, severity, rng(line, from, to), message)
}

// foundIn lists what was found in a document, with the text that it is on.
func foundIn(d *Document) string {
	var out []string
	for _, o := range d.diagnostics {
		out = append(out, fmt.Sprintf("%v %s=%q", o.Severity, o.Message, d.text.Text(o.From, o.To)))
	}
	return strings.Join(out, ", ")
}

func TestDiagnostics(t *testing.T) {
	project(t, "go.mod=", "a.go=one two\n🙂 three\n\nend\n", "b.go=b bee\n")
	e := withServers(t, testServer())
	e.Resize(120, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	d := e.view.doc
	s := d.servers[0]
	want := func(want string) {
		t.Helper()
		if got := foundIn(d); got != want {
			t.Errorf("found are %s, want %s", got, want)
		}
	}
	here := func(want string) {
		t.Helper()
		if o, _ := e.DiagnosticHere(); o.Message != want {
			t.Errorf("at %s it says %q, want %q", whereIs(e), o.Message, want)
		}
	}

	feed(t, e, "]d")
	if msg, _ := e.Status(); msg != "nothing was found here" {
		t.Errorf("it says %q", msg)
	}
	publish(t, e, s, "a.go", -1, diag(2, 1, 3, 8, "B"), diag(1, 0, 4, 7, "A"), diag(4, 1, 0, 2, "C"), diag(3, 2, 0, 0, "empty"))
	want(`error A="two", hint C="🙂", warning B="three", info empty="\n"`)

	// They move with the text, and go with it.
	feed(t, e, "ggOnew<esc>")
	want(`error A="two", hint C="🙂", warning B="three", info empty="\n"`)
	feed(t, e, "jwd")
	want(`hint C="🙂", warning B="three", info empty="\n"`)

	// What is found in an older text is moved too. The server has no reason to
	// say it again, if it is the same.
	old := d.version
	feed(t, e, "ggO🙂 and<ret>more<esc>")
	publish(t, e, s, "a.go", old, diag(1, 2, 3, 8, "old"))
	want(`error old="three"`)
	publish(t, e, s, "a.go", d.version, diag(1, 4, 3, 6, "now"))
	want(`error now="thr"`)
	publish(t, e, s, "a.go", d.version)
	want("")

	// Going to them.
	feed(t, e, "%dione two<ret>three<ret>four<esc>gg")
	publish(t, e, s, "a.go", d.version, diag(2, 0, 4, 7, "A"), diag(1, 1, 0, 2, "B"), diag(3, 1, 0, 5, "C"), diag(1, 2, 0, 4, "D"))
	here("A") // on the line
	for _, c := range [][3]string{
		{"]d", "a.go:1:5", "A"}, {"]d", "a.go:2:1", "B"}, {"]d", "a.go:3:1", "D"}, {"]d", "a.go:3:1", "D"}, {"[d", "a.go:2:1", "B"},
		{"lll", "a.go:2:4", "C"}, {"[D", "a.go:1:5", "A"}, {"]D", "a.go:3:1", "D"}, {"gg3]d", "a.go:3:1", "D"}, {"<C-o>", "a.go:1:1", "A"},
	} {
		feed(t, e, c[0])
		wantAt(t, e, c[1])
		here(c[2])
	}
	feed(t, e, "i")
	here("") // not while typing
	feed(t, e, "<esc>")

	// The lists.
	publish(t, e, s, "b.go", -1, diag(2, 0, 2, 5, "in b"))
	feed(t, e, "<space>d")
	rows, _ := e.Picker().Rows()
	if len(rows) != 4 || rows[0].Item != "A [c2]" || rows[0].Severity != lsp.Warning || rows[0].Detail != "1" {
		t.Errorf("in the file are %+v", rows)
	}
	feed(t, e, "D<ret>")
	wantAt(t, e, "a.go:3:1")
	feed(t, e, "<space>D")
	rows, _ = e.Picker().Rows()
	if len(rows) != 5 || rows[0].Item != "B [c1]" || rows[0].Detail != "a.go:2" || rows[3].Item != "in b [c2]" {
		t.Errorf("in the workspace are %+v", rows)
	}
	feed(t, e, "in<space>b<ret>")
	wantAt(t, e, "b.go:1:3")
	here("in b") // which was known before it was open

	// Hovering has all of it, also when the server has nothing else to say.
	asked(t, e, "<space>k")
	if h := e.Hover(); h == nil || len(h.lines) != 1 || h.lines[0].Spans[1].Text != ": in b" {
		t.Errorf("hovering shows %+v", h)
	}
	answer(s, "textDocument/hover", `{"contents":"more"}`)
	asked(t, e, "<esc><space>k")
	if h := e.Hover(); h == nil || len(h.lines) != 3 || !h.lines[1].Rule {
		t.Errorf("hovering shows %+v", h)
	}

	// What is about a text that nobody remembers can be anywhere by now.
	feed(t, e, "<esc>:open a.go<ret>")
	publish(t, e, s, "a.go", -1, diag(1, 0, 0, 1, "A"))
	old = d.version
	for range maxPast + 1 {
		feed(t, e, "ix<esc>")
	}
	was := foundIn(d)
	publish(t, e, s, "a.go", old, diag(1, 0, 1, 2, "late"))
	want(was)

	// All of it goes with the server.
	feed(t, e, "<esc>")
	s.client.Notify("test/crash", nil)
	until(t, e, "gone", func() bool { return s.client == nil })
	if len(d.diagnostics)+len(e.view.doc.diagnostics) > 0 {
		t.Error("what a server found is still there without it")
	}
	until(t, e, "ready", allReady(e))
	publish(t, e, d.servers[0], "a.go", -1, diag(1, 0, 0, 1, "A"))
	want(`error A="o"`)
	feed(t, e, ":lsp-stop<ret><space>D")
	want("")
	if msg, _ := e.Status(); msg != "there is no language server for go" {
		t.Errorf("it says %q", msg)
	}
}

func TestRealDiagnostics(t *testing.T) {
	for _, c := range []struct{ server, lang, root, files, want, then, keys string }{
		{"gopls", "go", "go.mod", "go.mod=module x\n\ngo 1.26\n|b.go=package x\n\nvar b nope\n|a.go=package x\n\nvar a int = \"🙂\"\nvar c zip\n", `zip`, `"🙂"`, "gexd"},
		{"sigils", "systemverilog", ".sigils.yaml", ".sigils.yaml=filelists: [f.f]\n|f.f=b.sv\na.sv\n|b.sv=module b; nope u_n(); endmodule\n|a.sv=module a;\n  zip u_a();\n  zap u_b();\nendmodule\n", `zip`, `zap`, "ggjxd"},
	} {
		t.Run(c.server, func(t *testing.T) {
			if _, err := exec.LookPath(c.server); err != nil || testing.Short() {
				t.Skip("not installed, or the test is to be short")
			}
			files := strings.Split(c.files, "|")
			project(t, files...)
			name, _, _ := strings.Cut(files[len(files)-1], "=")
			e := withServers(t, lsp.Server{Name: c.server, Command: []string{c.server}, Languages: []string{c.lang}, Roots: []string{c.root}})
			e.Resize(100, 30)
			feed(t, e, ":open "+name+"<ret>")
			d := e.view.doc
			has := func(s string) bool { return strings.Contains(foundIn(d), fmt.Sprintf("=%q", s)) }
			until(t, e, "found", func() bool { return has(c.want) && has(c.then) })
			until(t, e, "found elsewhere", func() bool { return len(d.servers[0].diagnostics) == 2 })
			// Once it is mended, only the other is left.
			feed(t, e, c.keys)
			if has(c.want) || !has(c.then) {
				t.Errorf("right after the change there is %s", foundIn(d))
			}
			until(t, e, "found again", func() bool { return has(c.then) && len(d.diagnostics) == 1 })
		})
	}
}
