package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/term"
)

func TestLoad(t *testing.T) {
	noPosition, shape := Default(), Default()
	noPosition.Editor.RestorePosition = false
	shape.Theme, shape.Editor.CursorShape.Select = "x", Shape(term.BarCursor)
	for _, c := range []struct {
		toml string
		want Config
		err  string
	}{
		{"", Default(), ""},
		{"[editor]\nrestore-position = false\n", noPosition, ""},
		{"theme = 'x'\n[editor.cursor-shape]\nselect = 'bar'\n", shape, ""},
		{"[editor.cursor-shape]\nselect = 'round'\n", Default(), "not a cursor shape"},
		{"[editor]\n\nrestore-postion = false\n", Default(), "config.toml:3: no such setting: editor.restore-postion"},
		{"[editor]\npersistent-undo = 3\n", Default(), "config.toml:2: "},
		{"\n[editor\n", Default(), "config.toml:2: "},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(c.toml), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := Load(dir)
		if got != c.want {
			t.Errorf("%q gives %+v", c.toml, got)
		}
		if (err == nil) != (c.err == "") || err != nil && !strings.Contains(err.Error(), c.err) {
			t.Errorf("%q gives error %v, want %q", c.toml, err, c.err)
		}
	}
	if got, err := Load(filepath.Join(t.TempDir(), "none")); err != nil || got != Default() {
		t.Errorf("without a file: %+v %v", got, err)
	}
}
