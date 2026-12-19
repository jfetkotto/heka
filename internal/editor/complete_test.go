package editor

import (
	"errors"
	"slices"
	"testing"
)

type fakeThemes struct {
	names   []string
	current string
	saved   string
}

func (f *fakeThemes) Names() []string { return f.names }
func (f *fakeThemes) Current() string { return f.current }
func (f *fakeThemes) Save() error     { f.saved = f.current; return nil }
func (f *fakeThemes) Use(name string) error {
	if !slices.Contains(f.names, name) {
		return errors.New("there is no theme " + name)
	}
	f.current = name
	return nil
}

func TestBrowseThemes(t *testing.T) {
	themes := &fakeThemes{names: []string{"light-nord", "nord", "nord-night", "rose_pine"}, current: "rose_pine"}
	e := newTest(t, "#[a|]#")
	e.options.Themes = themes
	for _, c := range []struct{ keys, line, theme string }{
		{":theme ", "theme ", "rose_pine"},
		{"<tab>", "theme light-nord", "light-nord"},
		{"<tab>", "theme nord", "nord"},
		{"<S-tab><S-tab>", "theme ", "rose_pine"}, // back to what was typed
		{"<S-tab>", "theme rose_pine", "rose_pine"},
		{"<C-w>no", "theme no", "rose_pine"},
		{"<tab>", "theme nord", "nord"}, // what starts with it is first
		{"<tab>", "theme nord-night", "nord-night"},
		{"<tab>", "theme light-nord", "light-nord"},
		{"x", "theme light-nordx", "rose_pine"},
		{"<C-u>theme rose pi<tab>", "theme rose_pine", "rose_pine"},
		{"<C-u>theme nord", "theme nord", "nord"},
		{"<esc>", "", "rose_pine"},
		{":theme nord<ret>", "", "nord"},
		{":theme bad<ret>", "", "nord"},
	} {
		feed(t, e, c.keys)
		line := ""
		if p := e.Prompt(); p != nil {
			line, _ = p.Line()
		}
		if line != c.line || themes.current != c.theme {
			t.Errorf("after %q: line %q with %s, want %q with %s", c.keys, line, themes.current, c.line, c.theme)
		}
	}
	wantError(t, e, "no theme bad")
}

func TestSetTheme(t *testing.T) {
	themes := &fakeThemes{names: []string{"nord", "rose_pine"}, current: "rose_pine"}
	e := newTest(t, "#[a|]#")
	e.options.Themes = themes
	for _, c := range []struct{ keys, current, saved string }{
		{":set-theme no<tab>", "nord", ""}, // only shown so far
		{"<esc>", "rose_pine", ""},
		{":set-theme bad<ret>", "rose_pine", ""},
		{":set-theme no<tab><ret>", "nord", "nord"},
		{":theme rose_pine<ret>", "rose_pine", "nord"},
		{":set-theme<ret>", "rose_pine", "rose_pine"},
	} {
		feed(t, e, c.keys)
		if themes.current != c.current || themes.saved != c.saved {
			t.Errorf("after %q: %q with %q saved, want %q with %q", c.keys, themes.current, themes.saved, c.current, c.saved)
		}
	}
}

func TestCompleteCommand(t *testing.T) {
	e := newTest(t, "#[a|]#")
	feed(t, e, ":")
	if items, chosen := e.Prompt().Menu(); len(items) != len(typedCommands) || chosen != -1 {
		t.Errorf("%d items, chosen %d", len(items), chosen)
	}
	feed(t, e, "vs<tab>")
	if line, _ := e.Prompt().Line(); line != "vsplit" {
		t.Errorf("an alias gives %q", line)
	}
	feed(t, e, "<C-u>buffer<tab><tab>")
	if line, _ := e.Prompt().Line(); line != "buffer-next" {
		t.Errorf("line is %q", line)
	}
	feed(t, e, "<esc>/<tab>") // a prompt with nothing to choose from
	if line, _ := e.Prompt().Line(); line != "" {
		t.Errorf("line is %q", line)
	}
}
