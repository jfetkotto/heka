package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// standIn has a script run in place of git.
func standIn(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// What git says is looked at, so it has to be in English. How text is encoded is not to
// change with that.
func TestLanguage(t *testing.T) {
	standIn(t, `echo "all=$LC_ALL messages=$LC_MESSAGES language=$LANGUAGE ctype=$LC_CTYPE lang=$LANG"`)
	for _, c := range []struct{ all, messages, language, ctype, want string }{
		{"", "", "", "", "all= messages=C language= ctype= lang=de_DE.UTF-8"},
		{"", "de_DE.UTF-8", "de:fr", "fr_FR.UTF-8", "all= messages=C language= ctype=fr_FR.UTF-8 lang=de_DE.UTF-8"},
		{"de_CH.UTF-8", "", "de", "fr_FR.UTF-8", "all= messages=C language= ctype=de_CH.UTF-8 lang=de_DE.UTF-8"},
	} {
		t.Setenv("LANG", "de_DE.UTF-8")
		t.Setenv("LC_ALL", c.all)
		t.Setenv("LC_MESSAGES", c.messages)
		t.Setenv("LANGUAGE", c.language)
		t.Setenv("LC_CTYPE", c.ctype)
		own, err := run(t.Context(), t.TempDir(), "", "status")
		if own = strings.TrimSpace(own); err != nil || own != c.want {
			t.Errorf("%+v: heka's own: %q, %v", c, own, err)
		}
		typed, err := Command(t.Context(), t.TempDir(), 80, "status")
		if typed = strings.TrimSpace(typed); err != nil || typed != c.want {
			t.Errorf("%+v: typed: %q, %v", c, typed, err)
		}
	}
}
