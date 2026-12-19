package ui

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
)

// settings lets the editor open the config file and read it again.
type settings struct{ themes *themes }

// options returns what the editor has to know of the settings.
func (s settings) options(c config.Editor) editor.Options {
	return editor.Options{
		RestorePosition: c.RestorePosition,
		PersistentUndo:  c.PersistentUndo,
		AutoPairs:       c.AutoPairs,
		TrimWhitespace:  c.TrimWhitespace,
		KeyHints:        c.KeyHints,
		Tabs: map[config.ShowBufferline]editor.ShowTabs{
			config.BufferlineAlways:   editor.TabsAlways,
			config.BufferlineMultiple: editor.TabsMultiple,
		}[c.Bufferline.Show],
		Themes:   s.themes,
		Settings: s,
	}
}

// File returns the path of config.toml. If there is none it is made first, for
// all the settings to be there to see.
func (s settings) File() (string, error) {
	if s.themes.dir == "" {
		return "", errors.New("there is no place for settings: HOME is not set")
	}
	path := filepath.Join(s.themes.dir, "config.toml")
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return config.Setup(s.themes.dir)
	}
	return path, nil
}

// Reload reads config.toml again, and the theme with it. If either has a
// mistake everything stays as it was.
func (s settings) Reload() (editor.Options, error) {
	cfg, err := config.Load(s.themes.dir)
	if err != nil {
		return editor.Options{}, err
	}
	next := &themes{dir: s.themes.dir, editor: cfg.Editor}
	if err := next.Use(cfg.Theme); err != nil {
		return editor.Options{}, err
	}
	*s.themes = *next
	return s.options(cfg.Editor), nil
}
