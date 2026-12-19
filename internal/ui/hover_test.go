package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/lsp/lsptest"
	"github.com/jfetkotto/heka/internal/term"
)

func TestMain(m *testing.M) {
	lsptest.Main()
	os.Exit(m.Run())
}

func TestDrawHover(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.go")
	if err := os.WriteFile(file, []byte("package a\n\nfunc one() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	said, _ := json.Marshal(map[string]any{"contents": map[string]any{"kind": "markdown", "value": "```go\nfunc one()\n```\n\n---\n\nSome *text*."}})
	ed := editor.New(noClipboard{}, nil, editor.Options{Servers: []lsp.Server{{Name: "test", Languages: []string{"go"}, Command: lsptest.Command("hover=" + string(said))}}})
	defer ed.StopServers()
	if err := ed.Open(file); err != nil {
		t.Fatal(err)
	}
	limit := time.After(20 * time.Second)
	for ed.Hover() == nil {
		keys(t, ed, "space", "k")
		select {
		case m := <-ed.Messages():
			ed.Handle(m)
		case <-time.After(50 * time.Millisecond):
		case <-limit:
			t.Fatal("it never shows")
		}
	}
	s := term.NewScreen(40, 14)
	draw(s, ed, plainLook)
	for _, want := range []string{"│ func one() │", "├────────────┤", "│ Some text. │", "└────────────┘"} {
		if !strings.Contains(s.String(), want) {
			t.Errorf("there is no %q in\n%s", want, s)
		}
	}
	for w := range 60 {
		for h := range 20 {
			draw(term.NewScreen(w, h), ed, plainLook)
		}
	}
	for _, name := range config.Themes("") {
		draw(term.NewScreen(60, 20), ed, lookOf("", name))
	}
}
