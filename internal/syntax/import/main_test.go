package main

import (
	"os"
	"strings"
	"testing"
)

// A mistake in what is changed by hand has to be found before anything is written.
func TestReadLanguages(t *testing.T) {
	good, err := os.ReadFile("../languages.toml")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	for add, want := range map[string]string{
		"": "",
		"\n[files]\n'no such language' = ['x']\n": "no such language is not a language in language.go",
	} {
		s := string(good)
		if add != "" {
			s = add
		}
		if err := os.WriteFile("languages.toml", []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := readLanguages()
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("with %q the error is %v, want %q", add, err, want)
		}
	}
}
