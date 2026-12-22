package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/term"
)

func TestSplitLines(t *testing.T) {
	for in, want := range map[string]string{
		"": "",
		"vertical = false\nhorizontal = true\nsize = \"block\"\ncolour = \"function\"": "",
		`size = "2"`: "use thin, thick or block",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[editor.split-lines]\n"+in+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); (err != nil) != (want != "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s gives %v", in, err)
		}
	}
}

func TestThemeColour(t *testing.T) {
	th, err := LoadTheme("", "zenbones")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]term.Color{"water": term.RGB(0x60, 0x99, 0xc0), "function": th.Style("function").Fg, "ui.window": th.Style("ui.window").Fg, "blue": term.Palette(4)} {
		if got, err := th.Colour(name); got != want || err != nil {
			t.Errorf("%s is %v, %v, want %v", name, got, err, want)
		}
	}
	for _, name := range []string{"#5f87af", "67", "watr", ""} {
		if _, err := th.Colour(name); err == nil || !strings.Contains(err.Error(), "or one of its own: bg, ") {
			t.Errorf("%q gives %v", name, err)
		}
	}
	// What the comment in the settings says of every theme.
	for _, theme := range Themes("") {
		th, err := LoadTheme("", theme)
		if err != nil {
			t.Fatal(err)
		}
		for _, scope := range []string{"function", "comment", "ui.linenr"} {
			if _, err := th.Colour(scope); err != nil {
				t.Errorf("%s: %v", theme, err)
			}
		}
	}
}
