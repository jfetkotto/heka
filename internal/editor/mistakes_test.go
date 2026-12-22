package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/state"
)

// A mistake is shown together with what else there is to say, or nobody would see it.
func TestConfiguredMistakeIsShown(t *testing.T) {
	const conf, mistake = "[*]\nindent_size=much\n", ".editorconfig:3: indent_size is a number"
	for _, c := range [][2]string{
		{":open new.txt<ret>", "new.txt is a new file; "},
		{":open bin<ret>", "bin is not text"},
		{"ix<esc>:w typed.txt<ret>", "typed.txt written, 1 lines; "},
	} {
		e := configTest(t, conf, "a.txt=a\n", "bin=a\x00b")
		feed(t, e, c[0])
		wantError(t, e, c[1])
		wantError(t, e, mistake)
		feed(t, e, "l")
		if m, _ := e.Status(); m != "" {
			t.Errorf("%q stays", m)
		}
		feed(t, e, ":open a.txt<ret>")
		if m, _ := e.Status(); strings.Contains(m, mistake) {
			t.Errorf("it is told again: %q", m)
		}
	}

	e := configTest(t, conf, "a.txt=a\n", "b.txt=b\n")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	s := &state.Session{Name: "work", Files: []state.Spot{{Path: filepath.Join(wd, "a.txt")}, {Path: filepath.Join(wd, "b.txt")}}}
	if err := e.restoreSession(s); err != nil {
		t.Fatal(err)
	}
	wantError(t, e, "session work: 2 files; ")
	wantError(t, e, mistake)
}
