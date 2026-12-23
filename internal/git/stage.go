package git

import (
	"context"
	"errors"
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
		out, err := run(ctx, f.Repo.Root, data, "hash-object", "-w", "--stdin", "--path="+f.Path)
		if err != nil {
			return err
		}
		id = strings.TrimSpace(out)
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
