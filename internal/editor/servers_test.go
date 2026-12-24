package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/lsp/lsptest"
)

func TestMain(m *testing.M) {
	lsptest.Main()
	os.Exit(m.Run())
}

func testServer(modes ...string) lsp.Server {
	return lsp.Server{Name: "test", Command: lsptest.Command(modes...), Languages: []string{"go"}, Roots: []string{"go.mod"}}
}

func withServers(t *testing.T, servers ...lsp.Server) *Editor {
	t.Helper()
	e := newTest(t, "#[x|]#")
	e.options.Servers = servers
	t.Cleanup(e.StopServers)
	return e
}

// until takes messages until something is so.
func until(t *testing.T, e *Editor, what string, ok func() bool) {
	t.Helper()
	limit := time.After(30 * time.Second)
	for !ok() {
		select {
		case m := <-e.Messages():
			e.Handle(m)
		case <-limit:
			t.Fatalf("never %s\n%s", what, &e.servers.log)
		}
	}
}

func allReady(e *Editor) func() bool {
	return func() bool {
		for _, s := range e.servers.running {
			if !s.ready {
				return false
			}
		}
		return len(e.servers.running) > 0
	}
}

// ask sends a request and returns the reply.
func ask(t *testing.T, s *server, method string, params, out any) {
	t.Helper()
	done := make(chan error, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s.client.Call(ctx, method, params, func(data json.RawMessage, err error) {
		if err == nil {
			err = json.Unmarshal(data, out)
		}
		done <- err
	})
	if err := <-done; err != nil {
		t.Fatalf("%s: %v", method, err)
	}
}

func serverDoc(t *testing.T, s *server, uri string) (d lsptest.Doc) {
	t.Helper()
	ask(t, s, "test/doc", map[string]any{"textDocument": map[string]any{"uri": uri}}, &d)
	return d
}

func wantSynced(t *testing.T, d *Document) {
	t.Helper()
	if len(d.servers) != 1 || !d.servers[0].ready {
		t.Fatalf("%s has no server that is ready", d.Name())
	}
	got := serverDoc(t, d.servers[0], d.uri)
	if !got.Open || got.Text != d.text.String() || got.Version != d.version {
		t.Errorf("the server has %+v of %s, want version %d of %q", got, d.Name(), d.version, d.text.String())
	}
}

func TestServerFollows(t *testing.T) {
	for _, modes := range [][]string{nil, {"utf8"}, {"full"}} {
		t.Run(strings.Join(modes, ","), func(t *testing.T) {
			project(t, "go.mod=", "a.go=one 🙂 two\none 🙂 two\n\tthrée\n", "b/b.go=b\n", "c.txt=c\n")
			e := withServers(t, testServer(modes...))
			e.options.TrimWhitespace = true
			feed(t, e, ":open a.go<ret>ix<esc>") // also before the server is ready
			a := e.view.doc
			until(t, e, "ready", allReady(e))
			wantSynced(t, a)
			for _, keys := range []string{
				"ggeaé🙂<esc>", "%sone<ret>cOne🙂<esc>", ",ggdd", "u", "uu", "U", "ggoa<ret>b<esc>", "%>", "xypp", ".", "gedd",
				":earlier 5<ret>", ":later 5<ret>", "o   <esc>:w<ret>", "ggia<esc>:reload!<ret>",
			} {
				feed(t, e, keys)
				wantSynced(t, a)
			}
			if got := serverDoc(t, a.servers[0], a.uri); got.Saved != 1 || got.Language != "go" {
				t.Errorf("the server has %+v", got)
			}

			// A second file of the project has the same server, another language none.
			feed(t, e, ":open b/b.go<ret>")
			b := e.view.doc
			wantSynced(t, b)
			if b.servers[0] != a.servers[0] || len(e.servers.running) != 1 {
				t.Error("one project has two servers")
			}
			feed(t, e, ":open c.txt<ret>ix<esc>")
			if len(e.view.doc.servers) != 0 {
				t.Error("a text file has a server")
			}
			s := b.servers[0]
			feed(t, e, ":open b/b.go<ret>:bc<ret>")
			if serverDoc(t, s, b.uri).Open {
				t.Error("a closed file is still open")
			}

			// With another name it is another document.
			was := a.uri
			feed(t, e, ":open a.go<ret>ix<esc>:w new.go<ret>iy<esc>")
			wantSynced(t, a)
			if a.uri == was || serverDoc(t, s, was).Open {
				t.Errorf("after :w new.go it is open as %s", a.uri)
			}
		})
	}
}

func TestServerCrash(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n", "b.go=two\n")
	e := withServers(t, testServer())
	feed(t, e, ":open b.go<ret>:open a.go<ret>")
	until(t, e, "ready", allReady(e))
	d := e.view.doc
	for i := range maxCrashes {
		s := d.servers[0]
		s.client.Notify("test/crash", nil)
		feed(t, e, "ix<esc>") // it may be gone, and nobody knows yet
		until(t, e, "gone", func() bool { return s.client == nil })
		if i == maxCrashes-1 {
			break
		}
		if msg, isErr := e.Status(); isErr || !strings.Contains(msg, "started again") {
			t.Errorf("it says %q", msg)
		}
		until(t, e, "ready again", allReady(e))
		for _, d := range e.docs {
			if d.path != "" {
				wantSynced(t, d)
			}
		}
	}
	wantError(t, e, "test keeps ending")
	feed(t, e, "iy<esc>:lsp-restart<ret>")
	if msg, _ := e.Status(); msg != "started: test" {
		t.Errorf("it says %q", msg)
	}
	until(t, e, "ready", allReady(e))
	wantSynced(t, d)

	// The log shows it all, and nothing has to be written because of it.
	feed(t, e, ":lsp-log<ret>")
	log := e.view.doc
	if got := log.text.String(); log.Name() != logTitle || log.Modified() || strings.Count(got, "this is the test server") != maxCrashes+1 || !strings.Contains(got, "exit status 3") {
		t.Errorf("%s (modified: %v) is\n%s", log.Name(), log.Modified(), got)
	}
	feed(t, e, ":open a.go<ret>:lsp-stop<ret>:lsp-log<ret>")
	if e.view.doc != log || !strings.Contains(log.text.String(), "test: stopped") {
		t.Errorf("the log is now\n%s", log.text.String())
	}
	if len(d.servers) != 0 {
		t.Error("the file still has a server")
	}
	feed(t, e, ":lsp-stop<ret>")
	wantError(t, e, "no language server is running")
}

// A server can ask for documents while it is told of them, and hears of each only once.
func TestServerAsksForDocuments(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n")
	e := withServers(t, testServer("late"))
	feed(t, e, ":open a.go<ret>")
	var all []Message
	for ready, asked := false, false; !ready || !asked; {
		select {
		case m := <-e.Messages():
			_, is := m.(serverReady)
			_, asks := m.(registered)
			ready, asked, all = ready || is, asked || asks, append(all, m)
		case <-time.After(10 * time.Second):
			t.Fatalf("it is ready: %v, and has asked: %v\n%s", ready, asked, &e.servers.log)
		}
	}
	feed(t, e, "ix<esc>") // which is told of along with the rest
	for _, m := range all {
		e.Handle(m)
	}
	wantSynced(t, e.view.doc)
	feed(t, e, "iy<esc>")
	wantSynced(t, e.view.doc)
	feed(t, e, ":move b.go<ret>iz<esc>") // it is another document for the server
	wantSynced(t, e.view.doc)
}

func TestServerMissing(t *testing.T) {
	project(t, "a.go=one\n", "b.go=two\n")
	e := withServers(t, lsp.Server{Name: "none", Command: []string{"no-such-program"}, Languages: []string{"go"}})
	feed(t, e, ":open a.go<ret>")
	if msg, isErr := e.Status(); isErr || msg != "no-such-program is not installed, so there is no language server for go" {
		t.Errorf("it says %q", msg)
	}
	feed(t, e, "ix<esc>:open b.go<ret>")
	if msg, _ := e.Status(); strings.Contains(msg, "installed") {
		t.Errorf("it says again %q", msg)
	}

	// Nobody has to hear of those that were not asked for, or not again and again.
	e = withServers(t, lsp.Server{Name: "none", Command: []string{"no-such-program"}, Languages: []string{"go"}, Optional: true})
	feed(t, e, ":open a.go<ret>")
	if msg, _ := e.Status(); strings.Contains(msg, "installed") {
		t.Errorf("of one that nobody asked for it says %q", msg)
	}
	feed(t, e, "<space>h") // but of what needs it
	wantError(t, e, "no-such-program is not installed, so there is no language server for go")
	e = withServers(t, lsp.Server{Name: "shim", Command: []string{"false"}, Languages: []string{"go"}, Optional: true})
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ended", func() bool { msg, _ := e.Status(); return strings.Contains(msg, "shim does not start") })
	for _, s := range e.servers.running {
		if s.client != nil {
			t.Error("it was started again")
		}
	}

	e = withServers(t, testServer("crash"))
	feed(t, e, ":open a.go<ret>")
	until(t, e, "given up", func() bool { _, isErr := e.Status(); return isErr })
	wantError(t, e, "keeps ending")
}

// wantNames waits until a server finds names in a file. sigils is ready before it has read the
// project, and for a moment while it does that it can answer from before the last change.
func wantNames(t *testing.T, e *Editor, s *server, uri string, names ...string) {
	t.Helper()
	got := ""
	for limit := time.Now().Add(10 * time.Second); time.Now().Before(limit); time.Sleep(10 * time.Millisecond) {
		var symbols any
		ask(t, s, "textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": uri}}, &symbols)
		got = fmt.Sprint(symbols)
		if !slices.ContainsFunc(names, func(name string) bool { return !strings.Contains(got, "name:"+name+" ") }) {
			return
		}
	}
	t.Errorf("of %q it finds %s\n%s", names, got, &e.servers.log)
}

// TestRealServers opens a file, changes it without writing it, and asks what is
// in it.
func TestRealServers(t *testing.T) {
	for _, c := range []struct{ server, lang, root, files, keys, want string }{
		{"gopls", "go", "go.mod", "go.mod=module x\n\ngo 1.26\n|a.go=package x\n\n// é🙂\nfunc one() {}\n", "geOfunc two() {}<esc>", "two"},
		{"sigils", "systemverilog", ".sigils.yaml", ".sigils.yaml=filelists: [f.f]\n|f.f=a.sv\n|a.sv=// é🙂\nmodule one; endmodule\n", "geOmodule two; endmodule<esc>", "two"},
	} {
		t.Run(c.server, func(t *testing.T) {
			if _, err := exec.LookPath(c.server); err != nil || testing.Short() {
				t.Skip("not installed, or the test is to be short")
			}
			files := strings.Split(c.files, "|")
			project(t, files...)
			name, _, _ := strings.Cut(files[len(files)-1], "=")
			e := withServers(t, lsp.Server{Name: c.server, Command: []string{c.server}, Languages: []string{c.lang}, Roots: []string{c.root}})
			feed(t, e, ":open "+name+"<ret>")
			d := e.view.doc
			until(t, e, "ready", allReady(e))
			if wd, _ := os.Getwd(); filepath.Base(d.servers[0].key.root) != filepath.Base(wd) {
				t.Errorf("it works in %s", d.servers[0].key.root)
			}
			feed(t, e, c.keys)
			wantNames(t, e, d.servers[0], d.uri, "one", c.want)
			began := time.Now()
			e.StopServers()
			if d := time.Since(began); d > stopTime/2 {
				t.Errorf("it takes %v to end", d)
			}
		})
	}
}

// One that is still starting does not keep another from doing what it can.
func TestProviderReady(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n")
	e := withServers(t, testServer())
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	d := e.view.doc
	s := d.servers[0]
	d.servers = []*server{{key: serverKey{"slow", ""}, client: &lsp.Client{}}, s}
	if got, err := d.provider("documentFormattingProvider"); got != s || err != nil {
		t.Errorf("it is %+v, %v", got, err)
	}
	if got, err := d.provider("noSuchProvider"); got != nil || err == nil || !strings.Contains(err.Error(), "slow is still starting") {
		t.Errorf("of what no other has it is %+v, %v", got, err)
	}
	d.servers = d.servers[1:]
}
