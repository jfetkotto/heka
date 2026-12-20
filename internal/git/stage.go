package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Stage has the index take a text for the file, which does not have to be what is on
// disk. Nothing else that is staged changes, and nor does the file.
func (f *File) Stage(ctx context.Context, text string) error {
	if f.Conflict {
		return errConflict
	}
	return f.take(ctx, text)
}

// Solve has the index take a text for a file with conflicts, in place of the versions
// that it has of it.
func (f *File) Solve(ctx context.Context, text string) error { return f.take(ctx, text) }

func (f *File) take(ctx context.Context, text string) error {
	id := ""
	for _, e := range []Entry{f.Head, f.Index} {
		if e.Exists() && e.Text == text {
			id = e.ID // exactly that, whatever filters would make of it
		}
	}
	if id == "" {
		out, err := run(ctx, f.Repo.Root, text, "hash-object", "-w", "--stdin", "--path="+f.Path)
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
	_, err := run(ctx, f.Repo.Root, "", "update-index", "--add", "--cacheinfo", mode+","+id+","+f.Path)
	return err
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
