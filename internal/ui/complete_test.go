package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/snippet"
	"github.com/jfetkotto/heka/internal/term"
)

func TestDrawCompletion(t *testing.T) {
	entries := []snippet.Entry{{Prefix: "dff_nocg_norst", Body: "always_ff @(posedge ${1:clk})\n\t${2:q} <= ${3:d};\n$0"}, {Prefix: "dff_cg", Body: "x"}}
	for i := range 20 {
		entries = append(entries, snippet.Entry{Prefix: "dzz" + string(rune('a'+i)), Body: "x"})
	}
	for _, size := range [][2]int{{100, 20}, {40, 8}, {24, 5}, {8, 3}, {3, 2}} {
		ed := editor.New(noClipboard{}, nil, editor.Options{Completion: editor.CompletionOptions(config.Default().Editor.Completion), Snippets: entries})
		ed.Resize(size[0], size[1])
		keys(t, ed, "i", "d", "f")
		s := term.NewScreen(size[0], size[1])
		draw(s, ed, plainLook)
		keys(t, ed, "tab", "tab")
		s = term.NewScreen(size[0], size[1])
		draw(s, ed, plainLook) // also where there is no room for it
		if size[0] < 100 {
			continue
		}
		got := s.String()
		for _, want := range []string{"dff_cg          snippet", "dff_nocg_norst  snippet", "│ always_ff @(posedge ${1:clk}) "} {
			if !strings.Contains(got, want) {
				t.Errorf("there is no %q in\n%s", want, got)
			}
		}
		keys(t, ed, "esc", "o", "d", "C-x")
		s = term.NewScreen(size[0], size[1])
		draw(s, ed, plainLook)
		if got := s.String(); !strings.Contains(got, "▐") || strings.Contains(got, "dzzt") {
			t.Errorf("a long list is\n%s", got)
		}
	}
}

func TestLoadSnippets(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "snippets", "verilog.json")
	if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte(`{"a": {"prefix": "p", "body": "b"}}`), 0o644)); err != nil {
		t.Fatal(err)
	}
	got, err := loadSnippets(dir)
	if err != nil || len(got) != 1 || got[0].Language != "systemverilog" {
		t.Errorf("got %+v, %v", got, err)
	}
}
