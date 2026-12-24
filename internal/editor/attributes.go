//go:build darwin || linux

package editor

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// copyAttributes gives a new file what is attached to another. On Linux the access list is among
// that. It fails if there is something that the new file cannot have.
func copyAttributes(from string, to *os.File) error {
	names, err := attributesOf(from)
	if err != nil {
		return err
	}
	there, err := attributesOf(to.Name())
	if err != nil {
		return err
	}
	for _, name := range names {
		value, err := attribute(from, name)
		if err != nil {
			return err
		}
		if slices.Contains(there, name) {
			// Such as the label that each file has with SELinux, which few may set.
			if now, err := attribute(to.Name(), name); err == nil && bytes.Equal(now, value) {
				continue
			}
		}
		if err := unix.Setxattr(to.Name(), name, value, 0); err != nil {
			return err
		}
	}
	for _, name := range there {
		// The access list that new files get in this directory is not that of the old one.
		if strings.HasPrefix(name, "system.") && !slices.Contains(names, name) {
			if err := unix.Removexattr(to.Name(), name); err != nil {
				return err
			}
		}
	}
	return nil
}

// attributesOf returns the names of what is attached to a file.
func attributesOf(path string) ([]string, error) {
	b, err := sized(func(b []byte) (int, error) { return unix.Listxattr(path, b) })
	if errors.Is(err, unix.ENOTSUP) {
		return nil, nil
	}
	names := strings.FieldsFunc(string(b), func(r rune) bool { return r == 0 })
	// macOS gives each file this, to know which program has made it.
	return slices.DeleteFunc(names, func(name string) bool { return name == "com.apple.provenance" }), err
}

func attribute(path, name string) ([]byte, error) {
	return sized(func(b []byte) (int, error) { return unix.Getxattr(path, name, b) })
}

// sized calls a function that says how much room it needs if there is none.
func sized(get func([]byte) (int, error)) ([]byte, error) {
	for {
		n, err := get(nil)
		if n <= 0 || err != nil {
			return nil, err
		}
		b := make([]byte, n)
		if n, err = get(b); err == nil {
			return b[:n], nil
		}
		if !errors.Is(err, unix.ERANGE) { // or there is more by now
			return nil, err
		}
	}
}
