package picker

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/jfetkotto/heka/internal/worker"
)

// linked is a link to follow: its path from the top, and what it leads to.
type linked struct {
	path, real string
	isDir      bool
}

// maxLooked is how many files are looked at at once, as a disk can be far away.
const maxLooked = 16

// follow is Files with what links lead to. A linked directory has its files in it by the
// path of the link, and those that its own repository ignores are left out. link is told of
// each link, unless it is nil.
//
// A directory is followed to only once, and not from inside of it, or with a link to a
// directory above there would be no end.
func follow(ctx context.Context, dir string, exclude Exclude, base string, found func([]string), link func(linked)) error {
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
		out := exclude.matcher(path.Join(base, filepath.ToSlash(at.path)))
		here, stop := context.WithCancel(ctx)
		err := Files(here, at.real, exclude, path.Join(base, filepath.ToSlash(at.path)), false, func(files []string) {
			links := linksIn(here, at.real, files)
			some := make([]string, 0, len(files))
			for i, f := range files {
				l := links[i]
				l.path = filepath.Join(at.path, f)
				if l.isDir {
					if !seen[l.real] && !out(f, true) && !within(l.real, filepath.Join(at.real, f)) && !within(l.real, top) {
						seen[l.real] = true
						places = append(places, l)
						if link != nil {
							link(l)
						}
					}
					continue // it is no file itself
				}
				if l.real != "" && link != nil {
					link(l)
				}
				some = append(some, l.path)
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
	size := max(len(files)/maxLooked+1, 64)
	var wg sync.WaitGroup
	for from := 0; from < len(files); from += size {
		wg.Go(func() {
			defer worker.Catch()
			for i := from; i < min(from+size, len(files)) && ctx.Err() == nil; i++ {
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
	}
	wg.Wait()
	return out
}

// within reports whether a path is a directory or in it.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
