package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScrollOff(t *testing.T) {
	for in, want := range map[string]string{
		"scrolloff = 0\nhscrolloff = 12": "",
		"scrolloff = -1":                 "editor.scrolloff: it takes 0",
		"hscrolloff = -1":                "editor.hscrolloff: it takes 0",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[editor]\n"+in+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := Load(dir)
		if (err != nil) != (want != "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s gives %v", in, err)
		}
		if err == nil && (c.Editor.ScrollOff != 0 || c.Editor.HScrollOff != 12) {
			t.Errorf("%s gives %d and %d", in, c.Editor.ScrollOff, c.Editor.HScrollOff)
		}
	}
}
