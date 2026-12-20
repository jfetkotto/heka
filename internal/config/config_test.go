package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/term"
)

func TestLoad(t *testing.T) {
	noPosition, shape := Default(), Default()
	noPosition.Editor.RestorePosition = false
	shape.Theme, shape.Editor.CursorShape.Select = "x", Shape(term.BarCursor)
	status, symbols := Default(), Default()
	status.Editor.Statusline.B, status.Editor.Statusline.Z = []Component{"lines"}, []Component{}
	status.Editor.Statusline.SectionSeparators = SectionSeparators{"\ue0b4", "\ue0b6"}
	status.Editor.Statusline.ComponentSeparators = ComponentSeparators{"»", "«"}
	symbols.Editor.Statusline.SectionSeparators = SectionSeparators{"|", "|"}
	symbols.Editor.Statusline.ComponentSeparators = ComponentSeparators{}
	tabs := Default()
	tabs.Editor.Bufferline.Show = BufferlineAlways
	tabs.Editor.Bufferline.SectionSeparators = SectionSeparators{"\ue0b0", "\ue0b2"}
	guides := Default()
	guides.Editor.IndentGuides.Show = false
	guides.Editor.Rulers = Rulers{true, []int{80, 100}, " "}
	guides.Editor.VisibleTabs = VisibleTabs{true, "▸"}
	markers := Default()
	markers.Editor.ProjectMarkers = []string{".top", ".git"}
	exclude := Default()
	exclude.Editor.Exclude = []string{"build/", "ip/*/docs"}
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
		{"[editor.statusline]\nb = ['lines']\nz = []\nsection-separators = 'round'\ncomponent-separators = '» «'\n", status, ""},
		{"[editor.statusline]\nsection-separators = '|'\ncomponent-separators = 'none'\n", symbols, ""},
		{"[editor.statusline]\n\nb = ['clock']\n", Default(), "editor.statusline.b: there is no \"clock\", only branch, diagnostics, encoding, file, "},
		{"[editor.statusline]\nsection-separators = 'arow'\n", Default(), "config.toml:2: "},
		{"[editor.statusline]\nsection-separators = 'a b c'\n", Default(), "is not a separator: use arrow, "},
		{"[editor.bufferline]\nshow = 'always'\nsection-separators = 'arrow'\n", tabs, ""},
		{"[editor.bufferline]\nshow = 'often'\n", Default(), "there are always, multiple and never"},
		{"[editor]\nindent-guides.show = false\nrulers = {show = true, columns = [80, 100], symbol = ' '}\nvisible-tabs = {show = true, symbol = '▸'}\n", guides, ""},
		{"[editor.rulers]\ncolumns = [0]\n", Default(), "there is no column 0"},
		{"[editor.visible-tabs]\nsymbol = '->'\n", Default(), "editor.visible-tabs.symbol: \"->\" is not one symbol"},
		{"[editor.indent-guides]\nsymbol = ''\n", Default(), "is not one symbol"},
		{"[editor.indent-guides]\nsymbol = '界'\n", Default(), "is not one symbol"},
		{"[editor.indent-guides]\nsymbol = \"\\t\"\n", Default(), "is not one symbol"},
		{"[editor]\nproject-markers = ['.top', '.git']\n", markers, ""},
		{"[editor]\nproject-markers = ['']\n", Default(), "editor.project-markers: \"\" is not the name"},
		{"[editor]\nexclude = ['build/', 'ip/*/docs']\n", exclude, ""},
		{"[editor]\nexclude = ['a{b']\n", Default(), "editor.exclude: \"a{b\": a { is not closed"},
		{"\n[editor\n", Default(), "config.toml:2: "},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(c.toml), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := Load(dir)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q gives %+v", c.toml, got)
		}
		if (err == nil) != (c.err == "") || err != nil && !strings.Contains(err.Error(), c.err) {
			t.Errorf("%q gives error %v, want %q", c.toml, err, c.err)
		}
	}
	if got, err := Load(filepath.Join(t.TempDir(), "none")); err != nil || !reflect.DeepEqual(got, Default()) {
		t.Errorf("without a file: %+v %v", got, err)
	}
}
