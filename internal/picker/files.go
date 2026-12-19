package picker

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// maxFiles is where to give up, as in a home directory by accident.
const maxFiles = 500_000

// Root returns the top of the git repository that dir is in, or dir if it is
// in none.
func Root(dir string) string {
	if root, ok := repository(dir); ok {
		return root
	}
	return dir
}

func repository(dir string) (string, bool) {
	for d := dir; ; {
		// It is a file in a worktree or a submodule.
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return d, true
		}
		up := filepath.Dir(d)
		if up == d {
			return "", false
		}
		d = up
	}
}

// Files finds the files in and below dir, and gives their paths from there to
// found, some at a time. In a git repository those that git ignores are left
// out. Elsewhere there is nothing to say what is of interest, but for hidden
// ones, which are not.
func Files(ctx context.Context, dir string, found func(paths []string)) error {
	if _, ok := repository(dir); ok {
		// Without git, or if it refuses, there is still the other way. Nor does
		// git list anything in a directory that is ignored itself.
		if files, err := gitFiles(ctx, dir); err == nil && len(files) > 0 {
			found(files)
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return walk(ctx, dir, found)
}

func gitFiles(ctx context.Context, dir string) ([]string, error) {
	list := func(args ...string) ([]string, error) {
		args = append([]string{"-C", dir, "ls-files", "-z"}, args...)
		out, err := exec.CommandContext(ctx, "git", args...).Output()
		if err != nil {
			return nil, err
		}
		return strings.FieldsFunc(string(out), func(c rune) bool { return c == 0 }), nil
	}
	files, err := list("--cached", "--recurse-submodules")
	if err != nil {
		return nil, err
	}
	others, err := list("--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	for _, f := range others {
		nested, ok := strings.CutSuffix(f, "/")
		if !ok {
			files = append(files, f)
			continue
		}
		// Another repository in this one, of which git says no more.
		in, err := gitFiles(ctx, filepath.Join(dir, nested))
		if err != nil {
			continue
		}
		for _, g := range in {
			files = append(files, f+g)
		}
	}
	deleted, err := list("--deleted")
	if err != nil {
		return nil, err
	}
	if len(deleted) > 0 {
		gone := map[string]bool{}
		for _, f := range deleted {
			gone[f] = true
		}
		files = slices.DeleteFunc(files, func(f string) bool { return gone[f] })
	}
	slices.Sort(files)
	return slices.Compact(files), nil // one in a merge conflict is there several times
}

func walk(ctx context.Context, dir string, found func([]string)) error {
	const often = 100 * time.Millisecond
	var batch []string
	n, last := 0, time.Now()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if path == dir {
				return err
			}
			return nil // the rest can still be listed
		}
		if path != dir && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() && d.Type() != fs.ModeSymlink {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		batch = append(batch, rel)
		if n++; n >= maxFiles {
			return errTooMany
		}
		if time.Since(last) > often {
			found(batch)
			batch, last = nil, time.Now()
		}
		return nil
	})
	if len(batch) > 0 && ctx.Err() == nil {
		found(batch)
	}
	if errors.Is(err, errTooMany) {
		return fmt.Errorf("only the first %d files are listed", maxFiles)
	}
	return err
}

var errTooMany = errors.New("too many files")
