package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestToggleWords(t *testing.T) {
	for in, want := range map[string]string{
		`[]`:                  "",
		`[["a", "b", "c"]]`:   "",
		`[["a", "b"], ["c"]]`: `["c"] has no other word`,
		`[["a", "b c"]]`:      `"b c" in ["a" "b c"] is not one word`,
		`[["a", ""]]`:         "is not one word",
		`[["a", "b", "a"]]`:   `"a" is in ["a" "b" "a"] twice`,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[editor]\ntoggle-words = "+in+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); (err != nil) != (want != "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s gives %v", in, err)
		}
	}
}
