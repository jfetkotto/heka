package config

import (
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"

	"github.com/jfetkotto/heka/internal/disk"
)

//go:embed default.toml
var defaultFile []byte

// Files are the names of the files with settings.
var Files = []string{"config.toml", "languages.toml"}

// defaults returns what Setup puts in a file.
func defaults(file string) []byte {
	if file == "languages.toml" {
		return languagesFile
	}
	return defaultFile
}

// existsError is that of Setup for a file that is there, which is an fs.ErrExist.
type existsError struct{ path string }

func (e existsError) Error() string {
	return fmt.Sprintf("%s exists already, and was left as it is", e.path)
}

func (existsError) Is(target error) bool { return target == fs.ErrExist }

// Setup writes one of Files with the default settings in dir, and returns its
// path. It never replaces one that is there.
func Setup(dir, file string) (path string, err error) {
	path = filepath.Join(dir, file)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return path, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return path, existsError{path}
	}
	if err != nil {
		return path, err
	}
	_, err = f.Write(defaults(file))
	if err = cmp.Or(err, f.Sync(), f.Close()); err != nil {
		os.Remove(path) // or a part of the settings would be taken for all, and left as it is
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
	data, seen, err := read(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := Setup(dir, "config.toml"); err != nil {
			return err
		}
		data, seen, err = read(path)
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
	return replace(path, seen, text)
}

// read returns what is in a file, and what replace has to know of it.
func read(path string) (data []byte, seen fs.FileInfo, err error) {
	if seen, err = os.Stat(path); err != nil {
		return nil, nil, err
	}
	data, err = os.ReadFile(path)
	return data, seen, err
}

// replace writes a file that is still what was read, so that there is always either the old one or
// the new one, and not half of the settings when the disk is full. A link to it stays a link.
func replace(path string, seen fs.FileInfo, text string) error {
	_, err := disk.Write(disk.LinkedTo(path), seen, false, slices.Values([]string{text}))
	return err
}
