package config

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

//go:embed default.toml
var defaultFile []byte

// Setup writes a config.toml with the default settings in dir, and returns
// its path. It never replaces one that is there.
func Setup(dir string) (path string, err error) {
	path = filepath.Join(dir, "config.toml")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return path, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return path, fmt.Errorf("%s exists already, and was left as it is", path)
	}
	if err != nil {
		return path, err
	}
	_, err = f.Write(defaultFile)
	if e := f.Close(); err == nil {
		err = e
	}
	return path, err
}

// themeLine finds the theme setting. The group is its value, so that a comment
// after it can stay
var themeLine = regexp.MustCompile(`(?m)^[ \t]*theme[ \t]*=[ \t]*("[^"\n]*"|'[^'\n]*')`)

// SetTheme changes the theme in config.toml in dir, which it makes if there
// is none. It edits the text, as writing the settings anew would lose the comments
func SetTheme(dir, name string) error {
	path := filepath.Join(dir, "config.toml")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := Setup(dir); err != nil {
			return err
		}
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return err
	}
	c := Default()
	if err := decode(data, &c); err != nil {
		return fmt.Errorf("theme not saved: config.toml:%w", err)
	}
	text, value := string(data), strconv.Quote(name)
	if m := themeLine.FindStringSubmatchIndex(text); m != nil {
		text = text[:m[2]] + value + text[m[3]:]
	} else {
		// At the top, as further down it would be part of a table
		text = "theme = " + value + "\n" + text
	}
	// The pattern does not know all of TOML, so see what came of it.
	c = Default()
	if err := decode([]byte(text), &c); err != nil || c.Theme != name {
		return fmt.Errorf("theme not saved: set it in %s by hand", path)
	}
	// Not by renaming a new file, which would replace a link to one elsewhere.
	return os.WriteFile(path, []byte(text), 0o644)
}
