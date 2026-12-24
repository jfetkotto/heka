package editor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/lsp"
)

// serverDoes has the server ask or tell the editor something.
func serverDoes(s *server, how, method, params string) {
	s.client.Notify("test/"+how, map[string]any{"method": method, "params": json.RawMessage(params), "log": true})
}

func wantAnswer(t *testing.T, e *Editor, want string) {
	t.Helper()
	for range 500 {
		if strings.Contains(e.servers.log.String(), "answered: "+want) {
			return
		}
		select {
		case m := <-e.Messages():
			e.Handle(m)
		case <-time.After(20 * time.Millisecond):
		}
	}
	t.Fatalf("it is never answered with %s\n%s", want, &e.servers.log)
}

func TestServerAsks(t *testing.T) {
	project(t, "go.mod=", "a.go=one\ntwo\n", "b.go=x\nyy\n")
	e := withServers(t, testServer())
	e.Resize(100, 30)
	opened := ""
	e.openURL = func(s string) error { opened = s; return nil }
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]

	serverDoes(s, "notify", "$/progress", `{"token":"a","value":{"kind":"begin","title":"Loading","percentage":0}}`)
	serverDoes(s, "notify", "$/progress", `{"token":"a","value":{"kind":"report","message":"x/y","percentage":40}}`)
	until(t, e, "going on", func() bool { return e.Progress() == "test: Loading 40% x/y" })
	serverDoes(s, "notify", "$/progress", `{"token":"a","value":{"kind":"end"}}`)
	until(t, e, "done", func() bool { return e.Progress() == "" })
	serverDoes(s, "notify", "window/showMessage", `{"type":1,"message":"oh\nno"}`)
	until(t, e, "said", func() bool { msg, isErr := e.Status(); return msg == "test: oh no" && isErr })

	// A question waits until what is typed cannot be taken for its answer.
	feed(t, e, "i")
	serverDoes(s, "ask", "window/showMessageRequest", `{"type":3,"message":"Which?","actions":[{"title":"A"},{"title":"B","x":1}]}`)
	until(t, e, "asked", func() bool { return len(e.questions) > 0 })
	if feed(t, e, "x"); e.Picker() != nil {
		t.Error("it asks while something is typed")
	}
	feed(t, e, "<esc>")
	if p := e.Picker(); p == nil || p.Title != "test: Which?" {
		t.Fatalf("it does not ask but has %+v", p)
	}
	feed(t, e, "<down><ret>")
	wantAnswer(t, e, `{"title":"B","x":1}`)

	serverDoes(s, "ask", "window/showDocument", `{"uri":"https://x.y/z","external":true}`)
	until(t, e, "asked", func() bool { return e.Picker() != nil })
	feed(t, e, "<esc>")
	wantAnswer(t, e, `{"success":false}`)
	if opened != "" {
		t.Error("it is opened without a yes")
	}
	serverDoes(s, "ask", "window/showDocument", `{"uri":"https://x.y/z","external":true}`)
	until(t, e, "asked", func() bool { return e.Picker() != nil })
	feed(t, e, "<ret>")
	wantAnswer(t, e, `{"success":true}`)
	if opened != "https://x.y/z" {
		t.Errorf("opened is %q", opened)
	}
	serverDoes(s, "ask", "window/showDocument", `{"uri":"ssh://x","external":true}`)
	until(t, e, "asked", func() bool { return e.Picker() != nil })
	feed(t, e, "<ret>")
	wantStatus(t, e, "heka does not open ssh://x")
	serverDoes(s, "ask", "window/showDocument", fmt.Sprintf(`{"uri":%q,"selection":%s}`, uriOf(t, "b.go"), rng(1, 1, 1)))
	until(t, e, "asked", func() bool { return e.Picker() != nil })
	feed(t, e, "<ret>")
	wantAt(t, e, "b.go:2:2")
}

func TestServerFiles(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n", "b.go=b\n", "c.go=c\n", "d/x.go=x\n")
	e := withServers(t, testServer())
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	edits := func(s string, args ...any) {
		answer(e.view.doc.servers[0], "textDocument/rename", fmt.Sprintf(s, args...))
	}
	answer(s, "textDocument/prepareRename", rng(0, 0, 3))
	there := func(name string) bool { _, err := os.Stat(name); return err == nil }

	// A file is renamed, and changed by its new name.
	edits(`{"documentChanges":[{"kind":"rename","oldUri":%q,"newUri":%q},{"textDocument":{"uri":%[2]q},"edits":[%s]},{"textDocument":{"uri":%q},"edits":[%[3]s]}]}`,
		uriOf(t, "a.go"), uriOf(t, "new.go"), textEdit(0, 0, 0, "N"), uriOf(t, "d/x.go"))
	asked(t, e, "<space>r")
	asked(t, e, "x<ret>")
	if there("a.go") || !there("new.go") || e.view.doc.Name() != "new.go" || e.view.doc.text.String() != "None\n" || docText(e, t, "d/x.go") != "Nx\n" {
		msg, _ := e.Status()
		t.Errorf("it is %s with %q (%s)", e.view.doc.Name(), e.view.doc.text.String(), msg)
	}
	until(t, e, "ready", allReady(e))
	wantSynced(t, e.view.doc)
	feed(t, e, ":wa<ret>")

	// Deleting is asked about, and not done if there is something to lose.
	edits(`{"documentChanges":[{"kind":"delete","uri":%q},{"textDocument":{"uri":%q},"edits":[%s]}]}`, uriOf(t, "b.go"), uriOf(t, "c.go"), textEdit(0, 0, 0, "X"))
	for _, c := range []struct {
		keys string
		gone bool
	}{{"<esc>", false}, {"<ret>", false}, {"<down><ret>", true}} {
		asked(t, e, "<space>r")
		asked(t, e, "x<ret>")
		if p := e.Picker(); p == nil || !strings.Contains(p.Title, "wants to delete b.go") {
			t.Fatalf("it does not ask")
		}
		if docText(e, t, "c.go") != "not open" {
			t.Error("a part of it is done already")
		}
		feed(t, e, c.keys)
		if there("b.go") == c.gone || (docText(e, t, "c.go") == "Xc\n") != c.gone {
			t.Errorf("after %s there is %q", c.keys, docText(e, t, "c.go"))
		}
	}
	edits(`{"documentChanges":[{"kind":"delete","uri":%q}]}`, uriOf(t, "c.go"))
	asked(t, e, "<space>r")
	asked(t, e, "x<ret>")
	wantStatus(t, e, "c.go has changes that are not written")
	if !there("c.go") {
		t.Error("it is deleted")
	}
	edits(`{"documentChanges":[{"kind":"rename","oldUri":%q,"newUri":%q}]}`, uriOf(t, "new.go"), uriOf(t, "c.go"))
	asked(t, e, "<space>r")
	asked(t, e, "x<ret>")
	wantStatus(t, e, "c.go exists already")
}

// A directory is deleted while the user goes on, and what is to be done after it comes later.
func TestServerDeletesDirectory(t *testing.T) {
	for _, c := range []struct{ name, meanwhile, says, left string }{
		{"alone", "", "", "[scratch] main.go"},
		{"with a change", ":open d/x.go<ret>iy<esc>", "not written, of what is deleted: d/x.go", "[scratch] d/x.go main.go"},
		{"and the editor ends", "quit", "", "[scratch] main.go"},
	} {
		t.Run(c.name, func(t *testing.T) {
			project(t, "go.mod=", "a.go=one\n", "d/x.go=x\n", "d/y.go=y\n")
			e := withServers(t, testServer())
			e.Resize(100, 30)
			feed(t, e, ":open d/x.go<ret>:open a.go<ret>")
			until(t, e, "ready", allReady(e))
			s := e.view.doc.servers[0]
			s.commands = append(s.commands, &runningCommand{}) // or nobody has asked for it
			serverDoes(s, "ask", "workspace/applyEdit", fmt.Sprintf(`{"edit":{"documentChanges":[{"kind":"delete","uri":%q,"options":{"recursive":true}},{"kind":"rename","oldUri":%q,"newUri":%q}]}}`,
				uriOf(t, "d"), uriOf(t, "a.go"), uriOf(t, "main.go")))
			until(t, e, "asked", func() bool { return e.Picker() != nil })
			feed(t, e, "<down><ret>")
			if e.deleting != 1 || onDisk(t, "a.go") != "one\n" {
				t.Fatal("it does not go on while the directory is deleted")
			}
			if c.meanwhile == "quit" {
				e.Close()
			} else {
				feed(t, e, c.meanwhile)
			}
			until(t, e, "done", func() bool { return e.deleting == 0 })
			if msg, _ := e.Status(); !strings.Contains(msg, c.says) {
				t.Errorf("it says %q", msg)
			}
			if isDir("d") || onDisk(t, "main.go") != "one\n" {
				t.Error("a part of it is not done")
			}
			var names []string
			for _, d := range e.docs {
				names = append(names, d.Name())
			}
			if got := strings.Join(names, " "); got != c.left {
				t.Errorf("open are %q, want %q", got, c.left)
			}
		})
	}
}

func TestMoveAndDelete(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n", "b.go=b\n", "d/x.go=x\n")
	e := withServers(t, testServer())
	e.Resize(100, 30)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	filter := `"registerOptions":{"filters":[{"pattern":{"glob":"**/*.go"}}]}`
	serverDoes(s, "ask", "client/registerCapability", `{"registrations":[{"id":"1","method":"workspace/willRenameFiles",`+filter+`},{"id":"2","method":"workspace/didDeleteFiles",`+filter+`},
		{"id":"3","method":"workspace/didCreateFiles",`+filter+`},{"id":"4","method":"textDocument/willSaveWaitUntil"}]}`)
	wantAnswer(t, e, "null")
	answer(s, "workspace/willRenameFiles", fmt.Sprintf(`{"changes":{%q:[%s]}}`, uriOf(t, "b.go"), textEdit(0, 0, 1, "moved")))
	said := func(method string) string {
		all := map[string]json.RawMessage{}
		ask(t, e.view.doc.servers[0], "test/asked", nil, &all)
		return string(all[method])
	}
	feed(t, e, "ix<esc>:move b.go<ret>")
	wantStatus(t, e, "b.go exists")
	feed(t, e, ":move d<ret>")
	if got := e.view.doc.Name(); got != filepath.Join("d", "a.go") || onDisk(t, "d/a.go") != "one\n" || e.view.doc.text.String() != "xone\n" || docText(e, t, "b.go") != "moved\n" {
		msg, _ := e.Status()
		t.Errorf("it is %s, and b.go has %q (%s)", got, docText(e, t, "b.go"), msg)
	}
	if got, want := said("workspace/willRenameFiles"), fmt.Sprintf(`{"files":[{"newUri":%q,"oldUri":%q}]}`, uriOf(t, "d/a.go"), uriOf(t, "a.go")); got != want {
		t.Errorf("it hears %s, want %s", got, want)
	}
	answer(s, "textDocument/willSaveWaitUntil", "["+textEdit(0, 0, 0, "saved ")+"]")
	feed(t, e, ":w<ret>")
	if got := onDisk(t, "d/a.go"); got != "saved xone\n" {
		t.Errorf("written is %q", got)
	}
	feed(t, e, ":open new.go<ret>:w<ret>")
	if got := said("workspace/didCreateFiles"); !strings.Contains(got, "new.go") {
		t.Errorf("of a new file it hears %q", got)
	}
	feed(t, e, ":delete<ret>")
	wantStatus(t, e, "use :delete!")
	feed(t, e, ":delete!<ret>")
	if _, err := os.Stat("new.go"); err == nil || e.view.doc.Name() == "new.go" {
		t.Error("it is still there")
	}
	if got := said("workspace/didDeleteFiles"); !strings.Contains(got, "new.go") {
		t.Errorf("of a deleted file it hears %q", got)
	}
	// What is shown in hex is moved as well, and no server hears of the dump.
	feed(t, e, ":open b.go<ret>:xxd<ret>:move c.go<ret>")
	if d := e.view.doc; d.Name() != "c.go" || len(d.servers) != 0 || d.syntax.lang != nil {
		t.Errorf("the dump is now %s with %d servers, in %q", d.Name(), len(d.servers), d.Language())
	}
	feed(t, e, ":xxd<ret>")
	if d := e.view.doc; d.Language() != "go" || len(d.servers) != 1 {
		t.Errorf("as text it has %d servers, and is in %q", len(d.servers), d.Language())
	}
	wantSynced(t, e.view.doc)
}

func TestConfigureServers(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n")
	conf := testServer()
	e := withServers(t, conf)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	next := conf
	next.Settings = map[string]any{"a": 1}
	if !e.configureServers([]lsp.Server{conf}, []lsp.Server{next}) {
		t.Error("it would be started again for its settings")
	}
	all := map[string]json.RawMessage{}
	ask(t, s, "test/asked", nil, &all)
	if got := string(all["workspace/didChangeConfiguration"]); got != `{"settings":{"a":1}}` {
		t.Errorf("it hears %s", got)
	}
	next.Command = []string{"x"}
	if e.configureServers([]lsp.Server{conf}, []lsp.Server{next}) {
		t.Error("another command needs another server")
	}
}

// One that is still starting has the settings that there are once it is ready.
func TestConfigureStartingServer(t *testing.T) {
	for _, c := range []struct {
		name     string
		was, now map[string]any
		want     string
	}{
		{"others", map[string]any{"a": "old"}, map[string]any{"a": "new"}, `{"settings":{"a":"new"}}`},
		{"the first", nil, map[string]any{"a": "new"}, `{"settings":{"a":"new"}}`},
		{"none any more", map[string]any{"a": "old"}, nil, `{"settings":null}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			project(t, "go.mod=", "a.go=one\n")
			conf := testServer()
			conf.Settings = c.was
			e := withServers(t, conf)
			feed(t, e, ":open a.go<ret>")
			next := conf
			next.Settings = c.now
			if s := e.view.doc.servers[0]; s.ready || !e.configureServers([]lsp.Server{conf}, []lsp.Server{next}) {
				t.Fatal("it is ready, or would be started again for its settings")
			}
			until(t, e, "ready", allReady(e))
			all := map[string]json.RawMessage{}
			ask(t, e.view.doc.servers[0], "test/asked", nil, &all)
			if got := string(all["workspace/didChangeConfiguration"]); got != c.want {
				t.Errorf("it hears %s, want %s", got, c.want)
			}
		})
	}
}
