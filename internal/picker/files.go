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

	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/worker"
)

// maxFiles is where to give up, as in a home directory by accident.
const maxFiles = 500_000

// Root returns the top of the project that dir is in: the nearest directory at
// or above it that has the first of the markers, or else the next of them. If
// there is none it is dir. The order is what lets a project have repositories in
// it, as their .git is nearer than what marks the whole.
func Root(dir string, markers []string) string {
	for _, m := range markers {
		if root, ok := above(dir, m); ok {
			return root
		}
	}
	return dir
}

// repository returns the top of the git repository that dir is in.
func repository(dir string) (string, bool) { return above(dir, gitDir) }

// gitDir is a file in a worktree or a submodule.
const gitDir = ".git"

func above(dir, name string) (string, bool) {
	for d := dir; ; {
		if _, err := os.Lstat(filepath.Join(d, name)); err == nil {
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
// out, also in one that is somewhere below dir. Elsewhere there is nothing to say
// what is of interest, but for hidden ones, which are not. What exclude has is left
// out everywhere, where base is the path of dir from the top of the project. With links,
// what is in linked directories is listed too, and otherwise only the link.
func Files(ctx context.Context, dir string, exclude Exclude, base string, links bool, found func(paths []string)) error {
	if links {
		return follow(ctx, dir, exclude, base, found, nil)
	}
	if _, ok := repository(dir); ok {
		// Without git, or if it refuses, there is still the other way. Nor does
		// git list anything in a directory that is ignored itself.
		if files, err := gitFiles(ctx, dir); err == nil && len(files) > 0 {
			out := exclude.matcher(base)
			found(slices.DeleteFunc(files, func(f string) bool { return out(f, false) }))
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return walk(ctx, dir, exclude, base, found)
}

func gitFiles(ctx context.Context, dir string) ([]string, error) {
	list := func(args ...string) ([]string, error) {
		args = slices.Concat([]string{"-C", dir}, git.Monitor(ctx, dir), []string{"ls-files", "-z"}, args)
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

// maxRepositories is about how many repositories git is asked about at once. A project can
// have hundreds.
const maxRepositories = 8

// walk lists files without git, but for the repositories it comes to. Those are asked
// at the same time, and yet everything is given in the order of the paths, for a list to
// look the same each time.
func walk(ctx context.Context, dir string, exclude Exclude, base string, found func([]string)) error {
	const often = 100 * time.Millisecond
	// The directory to list can be a link itself, which WalkDir would not go into.
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)

	parts := make(chan chan []string, maxRepositories)
	given := make(chan struct{})
	worker.Go(func() {
		defer close(given)
		var batch []string
		n, last := 0, time.Now()
		for part := range parts {
			files := <-part
			if ctx.Err() != nil {
				continue // until the walk has heard of it
			}
			files = files[:min(len(files), maxFiles-n)]
			n += len(files)
			batch = append(batch, files...)
			if len(batch) > 0 && (n == maxFiles || time.Since(last) > often) {
				found(batch)
				batch, last = nil, time.Now()
			}
			if n == maxFiles {
				stop(errTooMany)
			}
		}
		if len(batch) > 0 && ctx.Err() == nil {
			found(batch)
		}
	})
	// next adds a part that can be filled in later.
	next := func() (chan []string, error) {
		part := make(chan []string, 1)
		select {
		case parts <- part:
			return part, nil
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
	}
	var plain []string // files in no repository, not given yet
	last := time.Now()
	flush := func() error {
		if len(plain) == 0 {
			return nil
		}
		part, err := next()
		if err != nil {
			return err
		}
		part <- plain
		plain, last = nil, time.Now()
		return nil
	}

	out := exclude.matcher(base)
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return context.Cause(ctx)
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
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == dir {
				return nil // whoever calls this has asked git already
			}
			if out(rel, true) {
				return fs.SkipDir
			}
			if _, err := os.Lstat(filepath.Join(path, gitDir)); err != nil {
				return nil
			}
			if err := flush(); err != nil {
				return err
			}
			part, err := next()
			if err != nil {
				return err
			}
			worker.Go(func() {
				var all []string
				// What there is of it is worth having, also with an error.
				_ = Files(ctx, path, exclude, filepath.ToSlash(filepath.Join(base, rel)), false, func(files []string) {
					for _, f := range files {
						all = append(all, filepath.Join(rel, f))
					}
				})
				part <- all
			})
			return fs.SkipDir
		}
		if !d.Type().IsRegular() && d.Type() != fs.ModeSymlink || out(rel, false) {
			return nil
		}
		plain = append(plain, rel)
		if len(plain) >= maxFiles || time.Since(last) > often {
			return flush()
		}
		return nil
	})
	if err == nil {
		err = flush()
	}
	close(parts)
	<-given
	if cause := context.Cause(ctx); cause != nil {
		err = cause
	}
	if errors.Is(err, errTooMany) {
		return fmt.Errorf("only the first %d files are listed", maxFiles)
	}
	return err
}

var errTooMany = errors.New("too many files")
