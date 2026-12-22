package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTodoWords(t *testing.T) {
	for in, want := range map[string]string{
		`[]`:                        "[]",
		`["TODO", "FIXME", "NOTE"]`: "[{TODO info} {FIXME error} {NOTE info}]",
		`[["TODO", "ui.linenr"], ["XXX"], "FIX"]`: "[{TODO ui.linenr} {XXX error} {FIX info}]",
		`[["TODO", "wood"], ["HACK", "warning"]]`: "[{TODO wood} {HACK warning}]",
		`[["TODO", "function", "bold"]]`:          "error: not a word with its colour",
		`[["TODO", ""]]`:                          "error: no name of a colour",
		`[["TODO", 1]]`:                           "error: no name of a colour",
		`[["TO DO", "info"]]`:                     "error: not a word with its colour",
		`[1]`:                                     "error: not a word with its colour",
		`[[]]`:                                    "error: not a word with its colour",
		`[["TODO", "editor.linenr"]]`:             "error: the theme has no colour \"editor.linenr\"",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("theme = \"zenbones\"\n[editor]\ntodo-words = "+in+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := Load(dir)
		if err == nil {
			var th *Theme
			if th, err = LoadTheme(dir, c.Theme); err == nil {
				err = c.Editor.CheckTheme(th)
			}
		}
		if mistake, ok := strings.CutPrefix(want, "error: "); ok {
			if err == nil || !strings.Contains(err.Error(), mistake) {
				t.Errorf("%s gives the error %v, want %q", in, err, mistake)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if words, _ := c.Editor.Todo(); fmt.Sprint(words) != want {
			t.Errorf("%s gives %v, want %s", in, words, want)
		}
	}
}
