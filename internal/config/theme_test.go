package config

import (
	"os"
	"path/filepath"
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
	if got := Themes(dir); len(got) != 3 || got[0] != "base" {
		t.Errorf("themes are %v", got)
	}
}

func TestThemeErrors(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "loop", `inherits = "loop"`)
	writeTheme(t, dir, "colour", `comment = "nocolour"`)
	writeTheme(t, dir, "syntax", "a = 1\nb =\n")
	writeTheme(t, dir, "orphan", `inherits = "none"`)
	for name, want := range map[string]string{
		"loop": "itself", "colour": `comment: "nocolour"`, "syntax": "syntax.toml:2", "orphan": "no theme none", "../x": "not the name",
	} {
		if _, err := LoadTheme(dir, name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", name, err, want)
		}
	}
}

func TestDefaultTheme(t *testing.T) {
	th, err := LoadTheme(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if th.Style("ui.statusline").Attrs != term.Reverse {
		t.Error("the status line has no style")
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
