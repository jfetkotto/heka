// Package disk writes files so that whatever happens meanwhile, either what was there or what is
// new is there after it, with all that the file had besides its text.
package disk

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// LinkedTo returns the file that a path leads to, which need not be there yet.
func LinkedTo(path string) string {
	const most = 40 // links to links, as they can go round
	for range most {
		if real, err := filepath.EvalSymlinks(path); err == nil {
			return real
		}
		to, err := os.Readlink(path)
		if err != nil {
			break
		}
		if !filepath.IsAbs(to) {
			dir := filepath.Dir(path)
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				dir = real // or .. would be of another one
			}
			to = filepath.Join(dir, to)
		}
		path = to
	}
	return path
}

// Text is what a file is to have, in parts. It can be asked for more than once.
type Text = iter.Seq[string]

// Write replaces the file's contents, so that a crash or a full disk
// leaves either the old or the new and never a part. old is nil if there is
// no such file yet. What a link leads to is for the caller to find.
func Write(path string, old fs.FileInfo, t Text) (err error) {
	// The new text goes in a new file that then takes the name. That would
	// cut a file with several names off from its others, or change whose it
	// is, so such a file is written over instead.
	if old != nil {
		if old.Mode()&fs.ModeNamedPipe != 0 {
			return writePipe(path, t, pipeLimit)
		}
		st, ok := old.Sys().(*syscall.Stat_t)
		if !old.Mode().IsRegular() || ok && (st.Nlink > 1 || int(st.Uid) != os.Geteuid()) {
			return overwrite(path, t)
		}
		// Renaming over a file would get round its being read-only.
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		f.Close()
	}
	f, err := newBeside(path, old)
	if err != nil {
		if old != nil && errors.Is(err, fs.ErrPermission) {
			return overwrite(path, t) // the directory is not ours to add to
		}
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	if old == nil {
		err = f.Chmod(newFileMode())
	} else if e := takeAfter(f, path, old); e != nil {
		f.Close()
		os.Remove(f.Name())
		return overwrite(path, t)
	}
	if e := writeText(f, t); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil && old != nil {
		// Something can be mounted there, or an access list can keep it from being deleted.
		os.Remove(f.Name())
		return overwrite(path, t)
	}
	return err
}

// newBeside makes the file that is to take the place of another, or a new one if old is nil.
func newBeside(path string, old fs.FileInfo) (*os.File, error) {
	if old != nil {
		if f, err := emptyClone(path, old); err == nil {
			return f, nil
		}
	}
	return os.CreateTemp(filepath.Dir(path), ".heka-*") // with the name of the file it could be too long
}

// takeAfter gives a file the group, the attributes and the mode of the one whose place it is to
// take. Some of that can be forbidden even if it is so already, as in a clone.
func takeAfter(f *os.File, path string, old fs.FileInfo) error {
	now, err := f.Stat()
	if err != nil {
		return err
	}
	// The group a new file gets need not be the one that shares the old one.
	from, ok := old.Sys().(*syscall.Stat_t)
	if to, ok2 := now.Sys().(*syscall.Stat_t); ok && ok2 && from.Gid != to.Gid {
		if err := f.Chown(-1, int(from.Gid)); err != nil {
			return err
		}
	}
	if err := copyAttributes(path, f); err != nil {
		return err
	}
	if now, err = f.Stat(); err != nil || now.Mode().Perm() == old.Mode().Perm() {
		return err
	}
	return f.Chmod(old.Mode().Perm()) // last, as an access list comes with a mode
}

// pipeLimit is how long a program can take to read all that is written to a pipe.
const pipeLimit = 5 * time.Second

var errPipeFull = errors.New("the program that reads from this pipe does not go on")

// writePipe gives a text to the program that reads from a pipe. Without one, opening it in the
// usual way would wait for one, and the editor would too.
func writePipe(path string, t Text, limit time.Duration) error {
	f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if errors.Is(err, syscall.ENXIO) {
		return errors.New("nothing reads from this pipe")
	}
	if err != nil {
		return err
	}
	defer f.Close()
	by := time.Now().Add(limit)
	_ = f.SetWriteDeadline(by) // macOS has none for pipes, and says at once that there is no room
	for s := range t {
		for s != "" {
			n, err := f.WriteString(s)
			switch s = s[n:]; {
			case errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, syscall.EAGAIN) && time.Now().After(by):
				return errPipeFull
			case errors.Is(err, syscall.EAGAIN):
				time.Sleep(time.Millisecond)
			case err != nil:
				return err
			}
		}
	}
	return nil
}

// overwrite writes to the file itself. What it had is kept in another one meanwhile, as there
// can be too little room for the new text.
func overwrite(path string, t Text) error {
	return overwriteWith(path, func(f *os.File) error { return writeParts(f, t) })
}

func overwriteWith(path string, write func(*os.File) error) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil {
		return err
	} else if !info.Mode().IsRegular() {
		return write(f) // a device has nothing to keep
	}
	kept, err := keepCopy(f, filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("nothing is written, as what is there cannot be kept meanwhile: %w", err)
	}
	defer kept.Close()
	if err := rewrite(f, write); err != nil {
		again := rewrite(f, func(f *os.File) error {
			if _, err := kept.Seek(0, io.SeekStart); err != nil {
				return err
			}
			_, err := io.Copy(f, kept)
			return err
		})
		if again != nil {
			return fmt.Errorf("%w: what was there is in %s", err, kept.Name())
		}
		os.Remove(kept.Name())
		return err
	}
	os.Remove(kept.Name())
	return nil
}

// keepCopy copies a file to one next to it, or if that cannot be to one for temporary files.
func keepCopy(f *os.File, dir string) (kept *os.File, err error) {
	const name = ".heka-before-*"
	if kept, err = os.CreateTemp(dir, name); err != nil {
		if kept, err = os.CreateTemp("", name); err != nil {
			return nil, err
		}
	}
	if _, err = io.Copy(kept, f); err == nil {
		err = kept.Sync()
	}
	if err != nil {
		kept.Close()
		os.Remove(kept.Name())
		return nil, err
	}
	return kept, nil
}

// rewrite has a function write all of a file, and makes sure that it is on the disk.
func rewrite(f *os.File, write func(*os.File) error) error {
	if err := f.Truncate(0); err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := write(f); err != nil {
		return err
	}
	return f.Sync()
}

// writeText writes the text, makes sure it is on the disk, and closes f.
func writeText(f *os.File, t Text) error {
	err := writeParts(f, t)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

func writeParts(f *os.File, t Text) error {
	for s := range t {
		if _, err := f.WriteString(s); err != nil {
			return err
		}
	}
	return nil
}

// newFileMode returns the permissions a new file gets. The only way to ask
// for the umask is to set it.
func newFileMode() fs.FileMode {
	mask := syscall.Umask(0)
	syscall.Umask(mask)
	return fs.FileMode(0o666 &^ mask)
}
