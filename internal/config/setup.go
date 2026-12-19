package config

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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
