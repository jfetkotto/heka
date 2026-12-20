package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
)

func TestConfigCommands(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "heka")
	th := &themes{dir: dir, editor: config.Default().Editor}
	if err := th.Use("default"); err != nil {
		t.Fatal(err)
	}
	ed := editor.New(noClipboard{}, nil, settings{th}.options(config.Default().Editor, config.Languages{}, nil))
	ed.Resize(80, 20)
	run := func(line string) (message string, isErr bool) {
		t.Helper()
		keys(t, ed, append(append([]string{":"}, strings.Split(line, "")...), "ret")...)
		return ed.Status()
	}

	if msg, isErr := run("config-open"); isErr {
		t.Fatal(msg)
	}
	path := filepath.Join(dir, "config.toml")
	if got := ed.View().Doc(); got.Path() != path || !strings.Contains(got.Text().String(), "[editor.statusline]") {
		t.Errorf("it opens %s", got.Path())
	}

	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("theme = 'zenbones'\n[editor.indent-guides]\nshow = false\n[editor.bufferline]\nshow = 'always'\n")
	if msg, isErr := run("config-reload"); isErr || msg != "settings read again" {
		t.Errorf("it says %q", msg)
	}
	if th.Current() != "zenbones" || th.look.guides.Show || len(ed.Tabs()) == 0 {
		t.Errorf("theme %s, guides %v and %d tabs are in use", th.Current(), th.look.guides.Show, len(ed.Tabs()))
	}

	// A mistake changes nothing.
	for _, c := range [][2]string{
		{"theme = 'nord'\n[editor]\nno-such = 1\n", "config.toml:3: no such setting: editor.no-such"},
		{"theme = 'no-such'\n", "no-such"},
	} {
		write(c[0])
		if msg, isErr := run("config-reload"); !isErr || !strings.Contains(msg, c[1]) {
			t.Errorf("%q says %q", c[0], msg)
		}
		if th.Current() != "zenbones" || len(ed.Tabs()) == 0 {
			t.Errorf("%q changes the settings in use", c[0])
		}
	}

	// It can be read again after that, and not while it is being changed.
	write("theme = 'nord'\n")
	if msg, isErr := run("config-reload"); isErr || th.Current() != "nord" {
		t.Errorf("theme is %s, and it says %q", th.Current(), msg)
	}
	keys(t, ed, "i", "#", "esc")
	if msg, isErr := run("config-reload"); !isErr || !strings.Contains(msg, "not written") {
		t.Errorf("with changes it says %q", msg)
	}
}
