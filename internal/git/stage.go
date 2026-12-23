package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jfetkotto/heka/internal/charset"
)

// Stage has the index take a text for the file, which does not have to be what is on
// disk. Nothing else that is staged changes, and nor does the file.
func (f *File) Stage(ctx context.Context, text string) error {
	if f.Conflict {
		return errConflict
	}
	return f.take(ctx, text)
}

// StageWhole is Stage for all there is of a file that Status returned, which its mode is a part of.
func (f *File) StageWhole(ctx context.Context, text string) error {
	now := *f
	if f.ModeChanged() {
		now.Index.Mode = f.Mode
	}
	return now.Stage(ctx, text)
}

// StageMode has the index take only a mode for a file that is in it, and leaves its text as it
// is there. With --chmod git would take that from the disk as well.
func (f *File) StageMode(ctx context.Context, mode string) error {
	_, err := run(ctx, f.Repo.Root, "", "update-index", "--cacheinfo", mode+","+f.Index.ID+","+f.Path)
	return err
}

func (f *File) take(ctx context.Context, text string) error {
	if err := f.Repo.filtered(ctx, f.Path); err != nil {
		return err
	}
	data, err := f.encoded(ctx, text)
	if err != nil {
		return err
	}
	id := ""
	for _, e := range []Entry{f.Head, f.Index} {
		if e.Exists() && e.Text == text {
			if has, err := f.Repo.data(ctx, f.Path, e.ID); err == nil && has == data {
				id = e.ID // exactly that, whatever filters would make of it
			}
		}
	}
	if id == "" {
		if id, err = f.write(ctx, text, data); err != nil {
			return err
		}
	}
	mode := f.Index.Mode
	if mode == "" {
		mode = f.Head.Mode
	}
	if mode == "" {
		mode = "100644"
		if info, err := os.Stat(filepath.Join(f.Repo.Root, filepath.FromSlash(f.Path))); err == nil && info.Mode()&0o100 != 0 {
			mode = "100755"
		}
	}
	_, err = run(ctx, f.Repo.Root, "", "update-index", "--add", "--cacheinfo", mode+","+id+","+f.Path)
	return err
}

// write puts a text in the repository as git add would, and returns the id that it has there.
// data is the text as the file has it on disk.
func (f *File) write(ctx context.Context, text, data string) (string, error) {
	hash := func(data string, args ...string) (string, error) {
		out, err := run(ctx, f.Repo.Root, data, args...)
		return strings.TrimSpace(out), err
	}
	path := "--path=" + f.Path
	keeps, err := f.keepsEnds(ctx, data)
	if err != nil {
		return "", err
	}
	if !keeps {
		return hash(data, "hash-object", "-w", "--stdin", path)
	}
	// Only all of the filters can be left out, so there must be none that does anything else.
	lf, err := f.encoded(ctx, strings.ReplaceAll(text, "\r\n", "\n"))
	if err != nil {
		return "", err
	}
	with, err := hash(lf, "-c", "core.safecrlf=false", "hash-object", "--stdin", path)
	if err != nil {
		return "", err
	}
	without, err := hash(lf, "hash-object", "--stdin", "--no-filters")
	if err != nil {
		return "", err
	}
	if with != without {
		return "", fmt.Errorf("%s has CR LF in the repository, and goes through a filter as well: git add stages all of it", f.Path)
	}
	return hash(data, "hash-object", "-w", "--stdin", "--no-filters")
}

// keepsEnds reports whether git add would leave line ends of CR LF as they are. It does if the
// index has some already, unless the file is marked as text: one that was there before the
// setting would be another in each line. hash-object does not know that, as it leaves the index
// alone.
func (f *File) keepsEnds(ctx context.Context, data string) (bool, error) {
	if !strings.Contains(data, "\r") {
		return false, nil
	}
	out, err := run(ctx, f.Repo.Root, "", "ls-files", "--eol", "-z", "--", f.Path)
	// It is i/crlf w/crlf attr/text=auto, with spaces after each, a tab and the path.
	about, _, _ := strings.Cut(out, "\t")
	index, about, _ := strings.Cut(about, " ")
	_, attr, _ := strings.Cut(about, "attr/")
	attr = strings.TrimSpace(attr)
	return (index == "i/crlf" || index == "i/mixed") && (attr == "" || strings.HasPrefix(attr, "text=auto")), err
}

// encoded returns a text as the file has it on disk. If that has nothing left to tell its
// encoding by, it is as in the index: what is staged can still have it.
func (f *File) encoded(ctx context.Context, text string) (string, error) {
	in := encodingOf(f.Name())
	if _, plain := charset.Decode(text); in == charset.ASCII && plain != charset.ASCII {
		for _, e := range []Entry{f.Index, f.Head} {
			if data, err := f.Repo.data(ctx, f.Path, e.ID); e.Exists() && err == nil && in == charset.ASCII {
				_, in = charset.Decode(data)
			}
		}
	}
	return in.Encode(text)
}

func encodingOf(path string) charset.Encoding {
	data, _ := os.ReadFile(path)
	_, in := charset.Decode(string(data))
	return in
}

// Forget takes the file out of the index, but leaves it where it is.
func (f *File) Forget(ctx context.Context) error {
	if f.Conflict {
		return errConflict
	}
	_, err := run(ctx, f.Repo.Root, "", "update-index", "--force-remove", "--", f.Path)
	return err
}

var errConflict = errors.New("this file has conflicts: once they are solved, git add stages all of it")
