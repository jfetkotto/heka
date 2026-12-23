package lsp_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/lsp/lsptest"
	"github.com/jfetkotto/heka/internal/text"
)

// asks has the server ask the client something, and returns the answer.
func (r running) asks(t *testing.T, method, params string) string {
	t.Helper()
	r.Notify("test/ask", map[string]any{"method": method, "params": json.RawMessage(params)})
	for {
		if said, ok := strings.CutPrefix(wait(t, r.notified), "test/answer "); ok {
			return said
		}
	}
}

func (r running) asked(t *testing.T, method string) string {
	t.Helper()
	got := make(chan map[string]json.RawMessage, 1)
	r.Call(context.Background(), "test/asked", nil, func(data json.RawMessage, _ error) {
		all := map[string]json.RawMessage{}
		_ = json.Unmarshal(data, &all)
		got <- all
	})
	return string(wait(t, got)[method])
}

func TestRegister(t *testing.T) {
	c := start(t, lsp.Server{Name: "test", Command: lsptest.Command(), Languages: []string{"bash"}})
	if c.Provides("inlayHintProvider") || c.ChangesOnSave() || c.Provides("documentRangeFormattingProvider") {
		t.Error("it can do too much already")
	}
	c.asks(t, "client/registerCapability", `{"registrations":[
		{"id":"1","method":"textDocument/inlayHint","registerOptions":{"resolveProvider":true}},
		{"id":"2","method":"textDocument/willSaveWaitUntil"},
		{"id":"3","method":"textDocument/rangeFormatting","registerOptions":{"documentSelector":[{"language":"shellscript"}]}},
		{"id":"4","method":"textDocument/foldingRange","registerOptions":{"documentSelector":[{"language":"tcl"}]}},
		{"id":"5","method":"workspace/willRenameFiles","registerOptions":{"filters":[{"scheme":"file","pattern":{"glob":"**/*.SH","matches":"file","options":{"ignoreCase":true}}}]}}]}`)
	if !c.Provides("inlayHintProvider") || !c.Resolves("inlayHintProvider") || !c.ChangesOnSave() || !c.Provides("documentRangeFormattingProvider") || !c.Provides("hoverProvider") {
		t.Error("it cannot do what it registered")
	}
	if c.Provides("foldingRangeProvider") {
		t.Error("it can do what is for another language")
	}
	if !c.WantsFile("willRename", "/x/a.sh", false) || c.WantsFile("willRename", "/x/a.sh", true) || c.WantsFile("willRename", "/x/a.c", false) || c.WantsFile("didRename", "/x/a.sh", false) {
		t.Error("it is told of the wrong files")
	}
	c.asks(t, "client/unregisterCapability", `{"unregisterations":[{"id":"1","method":"textDocument/inlayHint"}]}`)
	if c.Provides("inlayHintProvider") || !c.ChangesOnSave() {
		t.Error("taking one back goes wrong")
	}
	c.Configure(map[string]any{"a": 1})
	if got := c.asks(t, "workspace/configuration", `{"items":[{"section":"a"}]}`); !strings.HasPrefix(got, "[[1]") {
		t.Errorf("its settings are %s", got)
	}
	c.WillSave(lsp.Doc{URI: "file:///a", Text: text.New("")})
	if got := c.asked(t, "textDocument/willSave"); got != "" {
		t.Errorf("it hears of %s, which it did not want", got)
	}
}

func TestWatch(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, s string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.go", "a")
	write("sub/b.go", "b")
	write("sub/c.txt", "c")
	write("d.mod", "d")
	write(".git/e.go", "e")
	c := start(t, lsp.Server{Name: "test", Command: lsptest.Command()})
	c.asks(t, "client/registerCapability", `{"registrations":[{"id":"1","method":"workspace/didChangeWatchedFiles","registerOptions":{"watchers":[
		{"globPattern":{"baseUri":"`+lsp.URI(dir)+`","pattern":"**/*.{go,x}"}},{"globPattern":"`+dir+`/*.mod","kind":4}]}}]}`)
	time.Sleep(200 * time.Millisecond) // for it to see what there is
	write("a.go", "longer")
	write("sub/new.x", "")
	write("sub/c.txt", "longer")
	write("d.mod", "longer")
	write(".git/e.go", "longer")
	if err := os.Remove(filepath.Join(dir, "sub/b.go")); err != nil {
		t.Fatal(err)
	}
	c.Look()
	want := `{"changes":[{"type":2,"uri":"` + lsp.URI(filepath.Join(dir, "a.go")) + `"},{"type":3,"uri":"` + lsp.URI(filepath.Join(dir, "sub/b.go")) + `"},{"type":1,"uri":"` + lsp.URI(filepath.Join(dir, "sub/new.x")) + `"}]}`
	got := ""
	for range 100 {
		if got = c.asked(t, "workspace/didChangeWatchedFiles"); got != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got != want {
		t.Errorf("it hears of %s\nwant %s", got, want)
	}

	// What happens right before it wants to hear of more is not lost.
	write("sub/newer.x", "")
	if err := os.Remove(filepath.Join(dir, "a.go")); err != nil {
		t.Fatal(err)
	}
	c.asks(t, "client/registerCapability", `{"registrations":[{"id":"2","method":"workspace/didChangeWatchedFiles","registerOptions":{"watchers":[
		{"globPattern":{"baseUri":"`+lsp.URI(dir)+`","pattern":"**/*.txt"}}]}}]}`)
	want = `{"changes":[{"type":3,"uri":"` + lsp.URI(filepath.Join(dir, "a.go")) + `"},{"type":1,"uri":"` + lsp.URI(filepath.Join(dir, "sub/newer.x")) + `"}]}`
	for range 100 {
		if got = c.asked(t, "workspace/didChangeWatchedFiles"); got == want {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got != want {
		t.Errorf("after another registration it hears of %s\nwant %s", got, want)
	}
}

// A server can register something before it has answered, or right behind that, which is
// read on another goroutine. All of it adds to what it said to begin with.
func TestRegisterEarly(t *testing.T) {
	for range 20 {
		c := start(t, lsp.Server{Name: "test", Command: lsptest.Command("eager")})
		for _, command := range []string{"test/do", "test/before", "test/after"} {
			for enough := time.Now().Add(5 * time.Second); !c.Runs(command); time.Sleep(time.Millisecond) {
				if time.Now().After(enough) {
					t.Fatalf("it does not run %s\n%s", command, c.log)
				}
			}
		}
		c.Stop(time.Second)
	}
}
