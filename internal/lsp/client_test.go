package lsp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/lsp/lsptest"
	"github.com/jfetkotto/heka/internal/text"
)

func TestMain(m *testing.M) {
	lsptest.Main()
	os.Exit(m.Run())
}

type running struct {
	*lsp.Client
	log      *lsp.Log
	exited   chan error
	notified chan string
}

func start(t *testing.T, s lsp.Server) running {
	t.Helper()
	r := running{log: &lsp.Log{}, exited: make(chan error, 1), notified: make(chan string, 100)}
	ready := make(chan struct{})
	c, err := lsp.Start(s, t.TempDir(), r.log, lsp.Events{
		Ready:    func() { close(ready) },
		Exited:   func(err error) { r.exited <- err },
		Notified: func(m string, p json.RawMessage) { r.notified <- m + " " + string(p) },
	})
	if err != nil {
		t.Fatal(err)
	}
	r.Client = c
	t.Cleanup(func() { c.Stop(time.Second) })
	wait(t, ready)
	return r
}

func wait[T any](t *testing.T, c <-chan T) (v T) {
	t.Helper()
	select {
	case v = <-c:
	case <-time.After(10 * time.Second):
		t.Fatal("nothing happens")
	}
	return v
}

func (r running) doc(t *testing.T, uri string) (d lsptest.Doc) {
	t.Helper()
	got := make(chan error, 1)
	r.Call(context.Background(), "test/doc", map[string]any{"textDocument": map[string]any{"uri": uri}}, func(data json.RawMessage, err error) {
		if err == nil {
			err = json.Unmarshal(data, &d)
		}
		got <- err
	})
	if err := wait(t, got); err != nil {
		t.Fatalf("%v\n%s", err, r.log)
	}
	return d
}

func TestSync(t *testing.T) {
	for _, modes := range [][]string{nil, {"utf8"}, {"full"}} {
		c := start(t, lsp.Server{Name: "test", Command: lsptest.Command(modes...)})
		doc := lsp.Doc{URI: "file:///a", Language: "bash", Version: 1, Text: text.New("one 🙂 two\r\nthrée\n\nfour")}
		c.Open(doc)
		for _, changes := range [][]edit.Change{
			{{From: 4, To: 8, Text: "é"}},
			{{From: 0, To: 0, Text: "🙂\n"}, {From: 8, To: 12, Text: ""}, {From: 20, To: 20, Text: "x\ny"}},
			{{From: 0, To: 20, Text: ""}},
		} {
			old := doc.Text
			cs, err := edit.NewChangeSet(old.Len(), changes...)
			if err != nil {
				t.Fatal(err)
			}
			doc.Text = cs.Apply(old)
			doc.Version++
			c.Change(doc, old, cs)
			if got := c.doc(t, doc.URI); got.Text != doc.Text.String() || got.Version != doc.Version {
				t.Errorf("%v: the server has %+v, want version %d of %q", modes, got, doc.Version, doc.Text.String())
			}
		}
		c.Save(doc)
		if got := c.doc(t, doc.URI); got.Saved != 1 || got.Language != "shellscript" {
			t.Errorf("%v: the server has %+v", modes, got)
		}
		c.Close(doc.URI)
		if c.doc(t, doc.URI).Open {
			t.Errorf("%v: it is still open", modes)
		}
		if !strings.Contains(c.log.String(), "test: this is the test server\n") {
			t.Errorf("the log is\n%s", c.log)
		}
		c.Stop(5 * time.Second)
		select {
		case err := <-c.exited:
			t.Errorf("stopping it counts as a crash: %v", err)
		default:
		}
	}
}

func TestAnswers(t *testing.T) {
	c := start(t, lsp.Server{Name: "test", Command: lsptest.Command(), Settings: map[string]any{"a": map[string]any{"b": 1}}})
	for _, s := range []struct{ method, params, want string }{
		{"workspace/configuration", `{"items":[{"section":"a.b"},{"section":"test"},{},{"section":"a.b.c"},{"section":"x"}]}`, `[[1,{"a":{"b":1}},{"a":{"b":1}},null,null],`},
		{"client/registerCapability", `{}`, `[null,`},
		{"no/such", `{}`, `heka has no no/such`},
	} {
		c.Notify("test/ask", map[string]any{"method": s.method, "params": json.RawMessage(s.params)})
		if got := wait(t, c.notified); !strings.Contains(got, s.want) {
			t.Errorf("%s is answered with %s, want %s", s.method, got, s.want)
		}
	}
}

func TestEnds(t *testing.T) {
	c := start(t, lsp.Server{Name: "test", Command: lsptest.Command()})
	c.Notify("test/crash", nil)
	if err := wait(t, c.exited); !strings.Contains(err.Error(), "exit status 3") {
		t.Errorf("it ended with %v", err)
	}
	// Nothing hangs now that it is gone.
	failed := make(chan error, 1)
	c.Call(context.Background(), "test/doc", nil, func(_ json.RawMessage, err error) { failed <- err })
	if wait(t, failed) == nil {
		t.Error("a server that is gone answers")
	}
	c.Stop(time.Second)

	// Nor does a server that does nothing hold up anyone.
	for _, mode := range []string{"deaf", "stubborn"} {
		c := start(t, lsp.Server{Name: "test", Command: lsptest.Command(mode)})
		began := time.Now()
		big := lsp.Doc{URI: "file:///a", Text: text.New(strings.Repeat("a line of text\n", 100_000))}
		for i := range 20 {
			big.URI = fmt.Sprintf("file:///a%d", i)
			c.Open(big)
		}
		if d := time.Since(began); d > time.Second {
			t.Errorf("sending to a %s server takes %v", mode, d)
		}
		began = time.Now()
		c.Stop(300 * time.Millisecond)
		if d := time.Since(began); d > 3*time.Second {
			t.Errorf("stopping a %s server takes %v", mode, d)
		}
	}
}

// What a server has started can live longer than it does, and has the same output.
func TestEndsBeforeItsChild(t *testing.T) {
	c := start(t, lsp.Server{Name: "test", Command: append([]string{"sh", "-c", `sleep 5 2>/dev/null & exec "$@"`, "sh"}, lsptest.Command()...)})
	asked := make(chan error, 1)
	c.Call(context.Background(), "test/slow", nil, func(_ json.RawMessage, err error) { asked <- err })
	c.Notify("test/crash", nil)
	began := time.Now()
	if err := wait(t, c.exited); !strings.Contains(err.Error(), "exit status 3") {
		t.Errorf("it ended with %v", err)
	}
	if err := wait(t, asked); err != nil {
		t.Errorf("what it was asked before is answered with %v", err) // it has said that by then
	}
	c.Call(context.Background(), "test/doc", nil, func(_ json.RawMessage, err error) { asked <- err })
	if wait(t, asked) == nil {
		t.Error("a server that is gone answers")
	}
	if d := time.Since(began); d > 4*time.Second {
		t.Errorf("that takes %v to notice", d)
	}
}

// What a server says besides the messages goes in the log.
func TestNoise(t *testing.T) {
	c := start(t, lsp.Server{Name: "test", Command: append([]string{"sh", "-c", `echo "loading: a"; echo; printf 'done\r\n'; exec "$@"`, "sh"}, lsptest.Command()...)})
	if got := c.log.String(); !strings.Contains(got, "test: loading: a\n") || !strings.Contains(got, "test: done\n") {
		t.Errorf("the log has\n%s", got)
	}
	c.Open(lsp.Doc{URI: "file:///a", Text: text.New("a")})
	if d := c.doc(t, "file:///a"); d.Text != "a" {
		t.Errorf("it has %+v", d)
	}

	run := func(script string) (notified chan string, exited chan error, log *lsp.Log) {
		notified, exited, log = make(chan string, 10), make(chan error, 1), &lsp.Log{}
		c, err := lsp.Start(lsp.Server{Name: "test", Command: []string{"sh", "-c", script}}, t.TempDir(), log, lsp.Events{
			Ready: func() {}, Exited: func(err error) { exited <- err }, Notified: func(m string, _ json.RawMessage) { notified <- m },
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Stop(time.Second) })
		return notified, exited, log
	}
	notified, exited, log := run(`printf 'content-length:33\nContent-Type: x\n\n{"jsonrpc":"2.0","method":"one"}\n'
		printf '\nContent-Length: 32\r\n\r\n{"jsonrpc":"2.0","method":"two"}gone wrong'; exit 3`)
	for _, want := range []string{"one", "two"} {
		if got := wait(t, notified); got != want {
			t.Errorf("it says %q, want %q", got, want)
		}
	}
	if wait(t, exited); !strings.Contains(log.String(), "test: gone wrong\n") {
		t.Errorf("the log has\n%s", log)
	}

	// A program that says anything but messages is no server, and is ended.
	_, exited, log = run("exec yes")
	if wait(t, exited); !strings.Contains(log.String(), "what it says is not the protocol") {
		t.Errorf("the log ends with\n%s", log.String()[max(0, len(log.String())-200):])
	}
}

func TestCancel(t *testing.T) {
	c := start(t, lsp.Server{Name: "test", Command: lsptest.Command()})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	c.Call(ctx, "test/slow", nil, func(_ json.RawMessage, err error) { done <- err })
	time.Sleep(20 * time.Millisecond)
	cancel()
	if err := wait(t, done); err != context.Canceled {
		t.Errorf("it ends with %v", err)
	}
	got := make(chan string, 1)
	c.Call(context.Background(), "test/cancelled", nil, func(data json.RawMessage, _ error) { got <- string(data) })
	if n := wait(t, got); n != "1" {
		t.Errorf("%s requests are cancelled", n)
	}
}

func TestPositions(t *testing.T) {
	doc := text.New("a🙂b\r\né\n")
	for _, c := range []struct {
		off         int
		utf16, utf8 lsp.Position
	}{
		{0, lsp.Position{}, lsp.Position{}},
		{5, lsp.Position{Character: 3}, lsp.Position{Character: 5}},
		{6, lsp.Position{Character: 4}, lsp.Position{Character: 6}},
		{10, lsp.Position{Line: 1, Character: 1}, lsp.Position{Line: 1, Character: 2}},
		{11, lsp.Position{Line: 2}, lsp.Position{Line: 2}},
	} {
		for enc, want := range map[lsp.Encoding]lsp.Position{lsp.UTF16: c.utf16, lsp.UTF8: c.utf8} {
			if got := enc.Position(doc, c.off); got != want {
				t.Errorf("%d is at %v, want %v", c.off, got, want)
			}
			if got := enc.Offset(doc, want); got != c.off {
				t.Errorf("%v is %d, want %d", want, got, c.off)
			}
		}
	}
	// What servers send can be outside the text.
	for _, enc := range []lsp.Encoding{lsp.UTF16, lsp.UTF8} {
		for p, want := range map[lsp.Position]int{{Line: 9}: 11, {Line: 1, Character: 99}: 10, {Line: 1, Character: math.MaxInt}: 10, {Line: -1, Character: 3}: 0, {Line: 1, Character: -1}: 8} {
			if got := enc.Offset(doc, p); got != want {
				t.Errorf("%v is %d, want %d", p, got, want)
			}
		}
	}
	if got := lsp.UTF8.Offset(doc, lsp.Position{Character: 3}); got != 1 {
		t.Errorf("the middle of a character is %d, want 1", got)
	}
}

func TestURI(t *testing.T) {
	for path, want := range map[string]string{"/a/b.go": "file:///a/b.go", "/a b/é#%.sv": "file:///a%20b/%C3%A9%23%25.sv"} {
		if got := lsp.URI(path); got != want {
			t.Errorf("%s is %s, want %s", path, got, want)
		}
		if got, ok := lsp.Path(want); !ok || got != path {
			t.Errorf("%s is %s, want %s", want, got, path)
		}
	}
	if got, _ := lsp.Path("file:///a/b/"); got != "/a/b" {
		t.Errorf("the path of a directory is %s", got)
	}
	if _, ok := lsp.Path("untitled:a"); ok {
		t.Error("untitled:a is a file")
	}
}

func TestRoot(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"go.work", "m/go.mod", "m/p/q/a.go", "other/a.go"} {
		path := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ file, roots, want string }{
		{"m/p/q/a.go", "go.mod", "m"},
		{"m/p/q/a.go", "go.work go.mod", ""},
		{"other/a.go", "go.mod", "other"},
		{"other/new/a.go", "", "other/new"},
	} {
		s := lsp.Server{Roots: strings.Fields(c.roots)}
		if got, want := s.Root(filepath.Join(dir, c.file)), filepath.Join(dir, c.want); got != want {
			t.Errorf("the root of %s by %q is %s, want %s", c.file, c.roots, got, want)
		}
	}
}
