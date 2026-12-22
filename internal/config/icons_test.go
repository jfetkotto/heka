package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHasIcons(t *testing.T) {
	for in, want := range map[string]bool{
		"": false,
		"[editor]\nexplorer-icons = \"always\"\n":                                                     true,
		"[editor.statusline]\nsection-separators = \"slant\"\n":                                       true,
		"[editor.statusline]\nsection-separators = \"block\"\n":                                       false,
		"[editor.git]\nbranch-symbol = \"\\uE0A0\"\n":                                                 true,
		"[editor.diagnostics]\nerror = \"\\U000F0159\"\n":                                             true,
		"[editor]\nexplorer-icons = \"never\"\n[editor.bufferline]\nsection-separators = \"arrow\"\n": false,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(in), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Editor.HasIcons(); got != want {
			t.Errorf("%q has icons: %v", in, got)
		}
	}
	var s ShowIcons
	if s.UnmarshalText([]byte("yes")) == nil {
		t.Error("yes is taken")
	}
}
