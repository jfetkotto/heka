package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/term"
)

func TestSplitLines(t *testing.T) {
	for in, want := range map[string]struct {
		colour term.Color
		own    bool
		err    string
	}{
		"":                               {},
		`colour = "#5f87af"`:             {term.RGB(0x5f, 0x87, 0xaf), true, ""},
		`colour = "blue"`:                {term.Palette(4), true, ""},
		`colour = "67"`:                  {term.Palette(67), true, ""},
		"size = \"block\"\nstacked=true": {},
		`colour = "bleu"`:                {err: `editor.split-lines.colour: "bleu" is not a colour`},
		`size = "2"`:                     {err: "use thin, thick or block"},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[editor.split-lines]\n"+in+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := Load(dir)
		if want.err != "" {
			if err == nil || !strings.Contains(err.Error(), want.err) {
				t.Errorf("%s gives %v", in, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if got, own, _ := c.Editor.SplitLines.Own(); got != want.colour || own != want.own {
			t.Errorf("%s has %v, %v", in, got, own)
		}
	}
}
