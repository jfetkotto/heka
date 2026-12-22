package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/term"
)

func writeTheme(t *testing.T, dir, name, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "themes", name+".toml"), []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTheme(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "base", `
comment = "gray"
"ui.text" = { fg = "mine", bg = "#010203" }
keyword = "red"
[palette]
mine = "#ffffff"
other = "12"
`)
	writeTheme(t, dir, "child", `
inherits = "base"
function = "clear"
keyword = { modifiers = ["bold", "italic", "slow_blink"] }
"diagnostic.error" = { underline = { color = "other", style = "curl" }, future = 1 }
string = { modifiers = ["underlined"] }
[palette]
mine = "#abc"
clear = "#01020380"
`)
	th, err := LoadTheme(dir, "child")
	if err != nil {
		t.Fatal(err)
	}
	for scope, want := range map[string]term.Style{
		"comment":          {Fg: term.Palette(8)},
		"comment.line.doc": {Fg: term.Palette(8)},
		"ui.text":          {Fg: term.RGB(0xaa, 0xbb, 0xcc), Bg: term.RGB(1, 2, 3)},
		"ui":               {},
		"function":         {Fg: term.RGB(1, 2, 3)},
		"keyword":          {Attrs: term.Bold | term.Italic},
		"diagnostic.error": {Underline: term.CurlUnderline, UnderlineColor: term.Palette(12)},
		"string":           {Underline: term.LineUnderline},
	} {
		if got := th.Style(scope); got != want {
			t.Errorf("%s is %+v, want %+v", scope, got, want)
		}
	}
	if _, ok := th.Find("ui"); ok {
		t.Error("found a scope there is none for")
	}
	names := Themes(dir)
	for _, name := range []string{"base", "child", "default", "nord", "zenbones"} {
		if !slices.Contains(names, name) {
			t.Errorf("%s is not among the themes", name)
		}
	}
}

func TestThemeErrors(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "loop", `inherits = "loop2"`)
	writeTheme(t, dir, "loop2", `inherits = "loop"`)
	writeTheme(t, dir, "self", `inherits = "self"`)
	writeTheme(t, dir, "colour", `comment = "nocolour"`)
	writeTheme(t, dir, "syntax", "a = 1\nb =\n")
	writeTheme(t, dir, "orphan", `inherits = "none"`)
	for name, want := range map[string]string{
		"loop": "itself", "self": "no theme self", "colour": `comment: "nocolour"`, "syntax": "syntax.toml:2", "orphan": "no theme none", "../x": "not the name",
	} {
		if _, err := LoadTheme(dir, name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", name, err, want)
		}
	}
}

// All that come with heka must load, and have what tells text and selection
// apart.
func TestBuiltinThemes(t *testing.T) {
	names := Themes("")
	for _, name := range names {
		th, err := LoadTheme("", name)
		if err != nil {
			t.Error(err)
			continue
		}
		if _, ok := th.Find("ui.selection"); !ok {
			t.Errorf("%s has no style for the selection", name)
		}
	}
	if len(names) < 50 {
		t.Errorf("only %d themes", len(names))
	}
}

func TestChangeBuiltinTheme(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "nord", "inherits = \"nord\"\ncomment = \"red\"\n")
	mine, err := LoadTheme(dir, "nord")
	if err != nil {
		t.Fatal(err)
	}
	nord, err := LoadTheme("", "nord")
	if err != nil {
		t.Fatal(err)
	}
	if mine.Style("comment").Fg != term.Palette(1) || mine.Style("keyword") != nord.Style("keyword") {
		t.Error("it should be nord with red comments")
	}
}

func TestDefaultTheme(t *testing.T) {
	th, err := LoadTheme(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if th.Style("ui.selection").Bg == 0 {
		t.Error("the selection has no style")
	}
}

// Point HEKA_THEMES at a directory with a themes directory in it, such as the
// runtime of Helix, to see that all of them load.
func TestThemesElsewhere(t *testing.T) {
	dir := os.Getenv("HEKA_THEMES")
	if dir == "" {
		t.Skip("HEKA_THEMES is not set")
	}
	names := Themes(dir)
	for _, name := range names {
		if _, err := LoadTheme(dir, name); err != nil {
			t.Error(err)
		}
	}
	t.Logf("%d themes", len(names))
}

func TestRainbow(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "own", "rainbow = [\"a\", { fg = \"#010203\", modifiers = [\"bold\"] }]\n[palette]\na = \"#0a0b0c\"\n")
	writeTheme(t, dir, "heir", "inherits = \"own\"\n")
	writeTheme(t, dir, "bad", "rainbow = [\"nocolour\"]\n")
	writeTheme(t, dir, "worse", "rainbow = \"red\"\n")
	for _, name := range []string{"own", "heir"} {
		th, err := LoadTheme(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		if r := th.Rainbow(); len(r) != 2 || r[0].Fg != term.RGB(10, 11, 12) || r[1].Attrs != term.Bold {
			t.Errorf("%s has %+v", name, r)
		}
	}
	for _, name := range []string{"bad", "worse"} {
		if _, err := LoadTheme(dir, name); err == nil || !strings.Contains(err.Error(), "rainbow") {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range Themes("") {
		th, err := LoadTheme("", name)
		if err != nil {
			t.Fatal(err)
		}
		r := th.Rainbow()
		for i, s := range r {
			if s.Fg == 0 || s.Fg == r[(i+1)%len(r)].Fg {
				t.Errorf("%s has %+v", name, r)
				break
			}
		}
		if len(r) < 3 {
			t.Errorf("%s has only %d", name, len(r))
		}
	}
}
