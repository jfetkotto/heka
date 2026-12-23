package picker

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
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
	l := lister{exclude: exclude}
	if links {
		return l.follow(ctx, dir, base, found, nil)
	}
	return l.files(ctx, dir, base, found)
}

// lister lists files as Files does.
type lister struct {
	exclude Exclude
	// onlyGit leaves out the files of a repository that git says nothing about. It can be that of
	// somebody else, which git refuses, and what is ignored in there would be listed too.
	onlyGit bool
}

func (l lister) files(ctx context.Context, dir, base string, found func([]string)) error {
	if _, ok := repository(dir); ok {
		// Without git, or if it refuses, there is still the other way. Nor does
		// git list anything in a directory that is ignored itself.
		if files, err := gitFiles(ctx, dir, make(chan struct{}, maxRepositories)); err == nil && len(files) > 0 {
			out := l.exclude.matcher(base)
			found(slices.DeleteFunc(files, func(f string) bool { return out(f, false) }))
			return nil
		}
		if err := ctx.Err(); err != nil || l.onlyGit {
			return err
		}
	}
	return l.walk(ctx, dir, base, found)
}

// gitFiles lists what git has in a directory and is still there, and what is new there and not
// ignored, also in the repositories in it. turns has room for as many processes as can run at once.
func gitFiles(ctx context.Context, dir string, turns chan struct{}) ([]string, error) {
	var wg sync.WaitGroup
	list := func(files *[]string, err *error, args ...string) {
		wg.Go(func() {
			defer worker.Catch()
			turns <- struct{}{}
			defer func() { <-turns }()
			var out []byte
			out, *err = git.Looking(ctx, dir, append([]string{"ls-files", "-z"}, args...)...).Output()
			*files = strings.FieldsFunc(string(out), func(c rune) bool { return c == 0 })
		})
	}
	var had, others []string
	var err, err2 error
	list(&had, &err, "--cached")
	list(&others, &err2, "--others", "--exclude-standard")
	wg.Wait()
	if err = cmp.Or(err, err2); err != nil {
		return nil, err
	}
	files, nested := stillThere(ctx, dir, slices.Compact(had)) // one in a merge conflict is there several times
	for _, f := range others {
		if in, ok := strings.CutSuffix(f, "/"); ok {
			nested = append(nested, in)
		} else {
			files = append(files, f)
		}
	}
	// Of another repository in this one git says no more than that, be it a submodule or not.
	in := make([][]string, len(nested))
	for i, n := range nested {
		wg.Go(func() {
			defer worker.Catch()
			// One that is broken is no reason not to have the rest.
			in[i], _ = gitFiles(ctx, filepath.Join(dir, n), turns)
		})
	}
	wg.Wait()
	for i, n := range nested {
		for _, f := range in[i] {
			files = append(files, n+"/"+f)
		}
	}
	slices.Sort(files)
	return files, ctx.Err()
}

// stillThere returns which of the files that git has are on the disk, and which are repositories.
// It could be asked which ones are deleted, but would take longer, and say nothing about those
// that a sparse checkout is without.
func stillThere(ctx context.Context, dir string, had []string) (files, repositories []string) {
	const file, repository = 1, 2
	is := make([]byte, len(had))
	inParts(len(had), func(from, to int) {
		// Something can be there with a link in its path, but then that is what git lists.
		dirs := map[string]bool{".": true}
		var isDir func(string) bool
		isDir = func(d string) bool {
			yes, ok := dirs[d]
			if !ok {
				info, err := os.Lstat(filepath.Join(dir, d))
				yes = err == nil && info.IsDir() && isDir(path.Dir(d))
				dirs[d] = yes
			}
			return yes
		}
		for i, f := range had[from:to] {
			if ctx.Err() != nil {
				return
			}
			full := filepath.Join(dir, f)
			info, err := os.Lstat(full)
			if err != nil || !isDir(path.Dir(f)) {
				continue
			}
			if !info.IsDir() {
				is[from+i] = file
			} else if _, err := os.Lstat(filepath.Join(full, gitDir)); err == nil {
				is[from+i] = repository
			}
		}
	})
	for i, f := range had {
		switch is[i] {
		case file:
			files = append(files, f)
		case repository:
			repositories = append(repositories, f)
		}
	}
	return files, repositories
}

// maxLooked is how many files are looked at at once, as a disk can be far away.
const maxLooked = 16

// inParts calls f for parts of n files at the same time.
func inParts(n int, f func(from, to int)) {
	size := max(n/maxLooked+1, 64)
	var wg sync.WaitGroup
	for from := 0; from < n; from += size {
		wg.Go(func() {
			defer worker.Catch()
			f(from, min(from+size, n))
		})
	}
	wg.Wait()
}

// maxRepositories is about how many repositories git is asked about at once. A project can
// have hundreds.
const maxRepositories = 8

// walk lists files without git, but for the repositories it comes to. Those are asked
// at the same time, and yet everything is given in the order of the paths, for a list to
// look the same each time.
func (l lister) walk(ctx context.Context, dir, base string, found func([]string)) error {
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

	out := l.exclude.matcher(base)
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
				_ = l.files(ctx, path, filepath.ToSlash(filepath.Join(base, rel)), func(files []string) {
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
