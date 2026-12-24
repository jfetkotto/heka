//go:build !darwin

package editor

import (
	"errors"
	"io/fs"
	"os"
)

func emptyClone(string, fs.FileInfo) (*os.File, error) { return nil, errors.ErrUnsupported }
