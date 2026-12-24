package editor

import (
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// These are CLONE_ACL and _DELETE_OK, which the package unix does not have.
const (
	cloneAccess = 0x4
	deleteOK    = 1 << 12
)

// emptyClone makes a file next to another that has all that this has but the text. The access
// lists of macOS cannot be read without calling C, but the system copies them with a clone. Not
// all file systems can do that.
func emptyClone(path string, old fs.FileInfo) (*os.File, error) {
	// With a list that keeps the old one from being deleted, nobody would get rid of this.
	if err := unix.Access(path, deleteOK); err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	// It has the old text for a moment, and the group of the directory, which can be one that
	// may not read that.
	from, ok := old.Sys().(*syscall.Stat_t)
	in, ok2 := info.Sys().(*syscall.Stat_t)
	if !ok || !ok2 || from.Gid != in.Gid && old.Mode().Perm()&0o070 != 0 {
		return nil, errors.ErrUnsupported
	}
	name := filepath.Join(dir, ".heka-"+strconv.FormatUint(rand.Uint64(), 36))
	if err := unix.Clonefile(path, name, cloneAccess); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		os.Remove(name)
		return nil, err
	}
	return f, nil
}
