package picker

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// linked is a link to follow: its path from the top, and what it leads to.
type linked struct {
	path, real string
	isDir      bool
}

// follow lists files with what links lead to. A linked directory has its files in it by the
// path of the link, and those that its own repository ignores are left out. dirs is told of
// each such directory, unless it is nil.
//
// A directory is followed to only once, and not from inside of it, or with a link to a
// directory above there would be no end.
func (l lister) follow(ctx context.Context, dir, base string, found func([]string), dirs func(linked)) error {
	top, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	if top, err = filepath.Abs(top); err != nil {
		return err
	}
	seen := map[string]bool{}
	places := []linked{{real: top}}
	n := 0
	for i := 0; i < len(places); i++ {
		at := places[i]
		out := l.exclude.matcher(path.Join(base, filepath.ToSlash(at.path)))
		here, stop := context.WithCancel(ctx)
		err := l.files(here, at.real, path.Join(base, filepath.ToSlash(at.path)), func(files []string) {
			links := linksIn(here, at.real, files)
			some := make([]string, 0, len(files))
			for i, f := range files {
				to := links[i]
				to.path = filepath.Join(at.path, f)
				if to.isDir {
					if !seen[to.real] && !out(f, true) && !within(to.real, filepath.Join(at.real, f)) && !within(to.real, top) {
						seen[to.real] = true
						places = append(places, to)
						if dirs != nil {
							dirs(to)
						}
					}
					continue // it is no file itself
				}
				some = append(some, to.path)
			}
			some = some[:min(len(some), maxFiles-n)]
			if n += len(some); len(some) > 0 {
				found(some)
			}
			if n >= maxFiles {
				stop()
			}
		})
		stop()
		if n >= maxFiles {
			return fmt.Errorf("only the first %d files are listed", maxFiles)
		}
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if err != nil && i == 0 {
			return err // what cannot be read elsewhere is no reason not to have the rest
		}
	}
	return nil
}

// linksIn returns what each of some files leads to, which is nothing for those that are
// no links, or links to what is not there.
func linksIn(ctx context.Context, dir string, files []string) []linked {
	out := make([]linked, len(files))
	inParts(len(files), func(from, to int) {
		for i := from; i < to && ctx.Err() == nil; i++ {
			full := filepath.Join(dir, files[i])
			if info, err := os.Lstat(full); err != nil || info.Mode()&os.ModeSymlink == 0 {
				continue
			}
			real, err := filepath.EvalSymlinks(full)
			if err != nil {
				continue
			}
			if info, err := os.Stat(real); err == nil {
				out[i] = linked{real: real, isDir: info.IsDir()}
			}
		}
	})
	return out
}

// within reports whether a path is a directory or in it.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
