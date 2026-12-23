package editor

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/picker"
	"github.com/jfetkotto/heka/internal/worker"
)

// FileSign is what git has to say of a file in the explorer.
type FileSign struct {
	Text string
	// Kind is 0 for a conflict.
	Kind   GitKind
	Staged bool
}

// FileSigns returns those of a row of the explorer: that of what is staged goes first.
func (v *View) FileSigns(line int) []FileSign {
	if x := v.doc.explorer; x != nil && line < len(x.rows) {
		return x.rows[line].signs
	}
	return nil
}

// repoFiles is what git status says of a repository.
type repoFiles struct {
	busy, again bool
	repo        *git.Repo // nil until git was asked, and if it knows none
	stamp       string
	due         time.Time
	changed     changedFiles
}

// changedFiles are the files that have changed by the directory that they are in, which is ""
// for the top, and by their name in that. Directories with such files in them are there too,
// with a / after the name.
type changedFiles map[string]map[string]changedFile

type changedFile struct {
	// index and disk are as git status has them: a letter each, or '.' for no change.
	index, disk byte
	gone        bool // from the disk, or for a directory whether something in it is
}

// byDirectory sorts what git status found.
func byDirectory(files []*git.File) changedFiles {
	out := changedFiles{}
	put := func(p string, c changedFile) {
		dir, name := path.Split(p)
		dir = strings.TrimSuffix(dir, "/")
		if out[dir] == nil {
			out[dir] = map[string]changedFile{}
		}
		if was, ok := out[dir][name]; ok { // deleted in the index, and there again
			if c.index == '.' {
				c.index = was.index
			}
			c.gone = false
		}
		out[dir][name] = c
	}
	for _, f := range files {
		if strings.HasSuffix(f.Path, "/") {
			continue // another repository
		}
		c := changedFile{index: f.Staged, disk: f.OnDisk}
		c.gone = c.disk == 'D' || c.index == 'D' && c.disk == '.'
		put(f.Path, c)
		for p := path.Dir(f.Path); p != "."; p = path.Dir(p) {
			dir, name := path.Split(p)
			dir = strings.TrimSuffix(dir, "/")
			if out[dir] == nil {
				out[dir] = map[string]changedFile{}
			}
			up := out[dir][name+"/"]
			if up.index != 0 && (up.gone || !c.gone) {
				break // and so is what that is in
			}
			out[dir][name+"/"] = changedFile{index: '.', disk: 'M', gone: up.gone || c.gone}
		}
	}
	return out
}

// goneIn returns what git still has of a directory that may not be on disk any more.
func (x *explorer) goneIn(repo, rel string) (out []picker.Entry) {
	r := x.repos[repo]
	if repo == "" || r == nil {
		return nil
	}
	for name, c := range r.changed[rel] {
		if name, isDir := strings.CutSuffix(name, "/"); c.gone {
			out = append(out, picker.Entry{Name: name, Dir: isDir})
		}
	}
	return out
}

// sign finds out what git says of a row.
func (x *explorer) sign(r *fileRow) {
	if r.Dir && !r.Link {
		if x.changedIn(r) {
			r.signs = []FileSign{{Text: "●", Kind: GitChanged}}
		}
		return
	}
	repo := x.repos[r.repo]
	if repo == nil {
		return
	}
	dir, name := path.Split(r.rel)
	c, ok := repo.changed[strings.TrimSuffix(dir, "/")][name]
	if !ok {
		return
	}
	if c.disk == 'U' {
		r.signs = []FileSign{{Text: "U"}}
		return
	}
	add := func(letter byte, staged bool) {
		kind := GitChanged
		switch letter {
		case '.', 0:
			return
		case 'A', '?':
			kind = GitAdded
		case 'D':
			kind = GitDeleted
		case 'T':
			letter = 'M' // a file became a link, or the other way around
		}
		r.signs = append(r.signs, FileSign{Text: string(letter), Kind: kind, Staged: staged})
	}
	add(c.index, true)
	add(c.disk, false)
}

// changedIn reports whether anything in a directory has changed, also in the repositories
// that are in it, as far as they are known.
func (x *explorer) changedIn(r *fileRow) bool {
	if repo := x.repos[r.repo]; repo != nil {
		if r.rel == "" {
			if len(repo.changed) > 0 {
				return true
			}
		} else if dir, name := path.Split(r.rel); repo.changed[strings.TrimSuffix(dir, "/")][name+"/"].index != 0 {
			return true
		}
	}
	real := ""
	if d := x.dirs[r.path]; d != nil {
		real = d.Real
	} else if r.repo != "" {
		real = filepath.Join(r.repo, filepath.FromSlash(r.rel))
	}
	for top, repo := range x.repos {
		if real != "" && len(repo.changed) > 0 && below(real, top) {
			return true
		}
	}
	return false
}

// maxStatus is how many repositories git status looks through at once.
const maxStatus = 4

var statusFree = make(chan struct{}, maxStatus)

// readRepo asks git what has changed in a repository. If that is going on already it is
// asked once more after that with again.
func (e *Editor) readRepo(top string, again bool) {
	x := e.explorer
	if !e.options.Git || top == "" {
		return
	}
	r := x.repos[top]
	if r == nil {
		r = &repoFiles{}
		x.repos[top] = r
	}
	if r.busy {
		r.again = r.again || again
		return
	}
	r.busy = true
	send, w, all, repo := e.sender(x.watch.ctx), x.watch, x.watch.ctx, r.repo
	worker.Go(func() {
		m := statusFound{x: x, watch: w, top: top, repo: repo}
		select {
		case statusFree <- struct{}{}:
			defer func() { <-statusFree }()
		case <-all.Done():
			return
		}
		ctx, cancel := context.WithTimeout(all, gitLimit)
		defer cancel()
		if m.repo == nil {
			m.repo, _, m.err = git.Find(ctx, top)
		}
		began := time.Now()
		if m.err == nil {
			m.stamp = m.repo.Stamp() // before, for what comes after to be noticed
			var files []*git.File
			files, m.err = m.repo.Status(ctx)
			m.changed = byDirectory(files)
		}
		// What takes long is not done often, or it would do little else.
		m.due = time.Now().Add(max(gitSum, 20*time.Since(began)))
		send(m)
	})
}

type statusFound struct {
	x       *explorer
	watch   *dirWatcher
	top     string
	repo    *git.Repo
	stamp   string
	due     time.Time
	changed changedFiles
	err     error
}

func (m statusFound) apply(e *Editor) {
	x := m.x
	r := x.repos[m.top]
	if e.explorer != x || e.side == nil || x.watch != m.watch || r == nil {
		return
	}
	again := r.again
	r.busy, r.again, r.due, r.stamp = false, false, m.due, m.stamp
	r.repo = m.repo
	if m.err == nil {
		news := !maps.EqualFunc(r.changed, m.changed, maps.Equal[map[string]changedFile, map[string]changedFile])
		first := r.changed == nil
		r.changed = m.changed
		if news && !first {
			// What git ignores can be something else now.
			for path, d := range x.dirs {
				if d.known && d.Repo == m.top && x.open[path] {
					e.readDir(path, true)
				}
			}
		}
	}
	e.drawExplorer()
	if again {
		e.readRepo(m.top, false)
	}
}

// stageRows has the index take the selected files as they are on disk, or lets go of them.
// Of a directory that is all below it, but for what is in other repositories.
func (e *Editor) stageRows(unstage bool) {
	rows, err := e.selectedRows()
	if err != nil {
		e.fail(err)
		return
	}
	if !e.options.Git {
		e.fail(errors.New("git is not in use"))
		return
	}
	e.mode = Normal
	var tops []string
	in, names := map[string][]*fileRow{}, []string{}
	for _, r := range rows {
		if r.repo == "" {
			e.fail(fmt.Errorf("%s is in no git repository", oneLine(r.Name)))
			return
		}
		if in[r.repo] == nil {
			tops = append(tops, r.repo)
		}
		in[r.repo] = append(in[r.repo], r)
		names = append(names, oneLine(r.Name))
	}
	unwritten := map[string]bool{}
	for _, d := range e.docs {
		if real, err := filepath.EvalSymlinks(d.path); err == nil && d.path != "" && d.Modified() {
			unwritten[real] = true
		}
	}
	what := someFiles(names)
	e.gitDo(func(ctx context.Context) (string, error) {
		var done []string
		later := ""
		for _, top := range tops {
			repo, _, err := git.Find(ctx, top)
			if err != nil {
				return "", err
			}
			files, err := repo.Status(ctx)
			if err != nil {
				return "", err
			}
			under := func(p string) bool {
				return slices.ContainsFunc(in[top], func(r *fileRow) bool {
					return r.rel == "" || p == r.rel || r.Dir && !r.Link && strings.HasPrefix(p, r.rel+"/")
				})
			}
			files = slices.DeleteFunc(files, func(f *git.File) bool { return strings.HasSuffix(f.Path, "/") || !under(f.Path) })
			for p := range unwritten {
				if rel, ok := strings.CutPrefix(p, top+string(filepath.Separator)); ok && !unstage && under(filepath.ToSlash(rel)) {
					later = ", but " + filepath.Base(p) + " is not written yet"
				}
			}
			var some []*git.File
			for _, f := range files {
				switch {
				case f.Conflict && unstage:
					return "", fmt.Errorf("%s has conflicts, and nothing of it is staged", f.Path)
				case f.Conflict:
					if err := solvedOnDisk(f); err != nil {
						return "", err
					}
				case unstage && f.Staged == '.' || !unstage && f.OnDisk == '.':
					continue
				}
				some = append(some, f)
			}
			if unstage {
				err = repo.UnstageAll(ctx, some)
			} else {
				err = repo.StageAll(ctx, some)
			}
			if err != nil {
				return "", err
			}
			for _, f := range some {
				done = append(done, f.Path)
			}
		}
		slices.Sort(done)
		done = slices.Compact(done) // one can be deleted in the index, and there again
		switch {
		case len(done) == 0 && unstage:
			return "", fmt.Errorf("nothing of %s is staged", what)
		case len(done) == 0:
			return "", fmt.Errorf("there is nothing to stage in %s%s", what, later)
		case unstage:
			return someFiles(done) + " unstaged", nil
		}
		return someFiles(done) + " staged" + later, nil
	})
}

// solvedOnDisk returns an error if there still is a conflict to solve in a file.
func solvedOnDisk(f *git.File) error {
	if f.OneSided() {
		return fmt.Errorf("one side deleted %s: space g g asks which to take", f.Path)
	}
	data, err := os.ReadFile(f.Name())
	if err != nil {
		return err
	}
	if s, _ := charset.Decode(string(data)); diff.Marked(s) {
		return errors.New("there still are conflicts in " + f.Path)
	}
	return nil
}
