package editor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/charset"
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
	changed     changedFiles
	asked       time.Time     // when git last had an answer
	took        time.Duration // how long that was in coming
	stale       bool          // something has changed since
}

// soonest is when to ask git again about what something else has changed. In a large repository
// it takes long to answer, and would do little else while files come and go.
func (r *repoFiles) soonest() time.Time { return r.asked.Add(5 * r.took) }

// due is when to ask git in any case, as it is not told of changes to files. With many
// repositories each has its turn less often.
func (r *repoFiles) due(repos int) time.Time {
	return r.asked.Add(max(gitSum, 20*r.took, time.Duration(repos)*gitTurn))
}

// gitTurn is how much time there is for each repository before git comes back to the first one.
const gitTurn = 200 * time.Millisecond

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
	if d := x.dirs[r.path]; d != nil {
		return x.above[d.Real]
	}
	return r.repo != "" && x.above[filepath.Join(r.repo, filepath.FromSlash(r.rel))]
}

// aboveChanged returns the directories that repositories are in with changes in them.
func (x *explorer) aboveChanged() map[string]bool {
	out := map[string]bool{}
	for top, repo := range x.repos {
		if len(repo.changed) == 0 {
			continue
		}
		for dir := filepath.Dir(top); !out[dir]; dir = filepath.Dir(dir) {
			out[dir] = true // the top of all is above itself
		}
	}
	return out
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
	r.busy, r.stale = true, false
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
		if m.err != nil {
			_, err := os.Stat(top)
			m.gone = errors.Is(err, fs.ErrNotExist)
		}
		m.asked, m.took = time.Now(), time.Since(began)
		send(m)
	})
}

// staleRepo is called when something else has changed something in a repository. If it is too early
// to ask git about that, the watcher does it later.
func (e *Editor) staleRepo(top string) {
	r := e.explorer.repos[top]
	if r == nil {
		return
	}
	r.stale = true
	if !r.busy && time.Now().After(r.soonest()) {
		e.readRepo(top, false)
	}
}

// staleFile does that for a file in any of the repositories that the explorer shows.
func (e *Editor) staleFile(path string) {
	if e.side == nil {
		return
	}
	for _, top := range e.explorer.reposOf(path) {
		e.staleRepo(top)
	}
}

// reposOf returns the repositories that a file or directory is in, or all of them for "".
func (x *explorer) reposOf(path string) []string {
	tops := slices.Collect(maps.Keys(x.repos))
	if path == "" {
		return tops
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil { // it is gone
		real, err = filepath.EvalSymlinks(filepath.Dir(path))
	}
	if err != nil {
		return tops
	}
	return slices.DeleteFunc(tops, func(top string) bool { return !within(top, real) })
}

type statusFound struct {
	x       *explorer
	watch   *dirWatcher
	top     string
	repo    *git.Repo
	stamp   string
	asked   time.Time
	took    time.Duration
	changed changedFiles
	err     error
	gone    bool // from the disk
}

func (m statusFound) apply(e *Editor) {
	x := m.x
	r := x.repos[m.top]
	if e.explorer != x || e.side == nil || x.watch != m.watch || r == nil {
		return
	}
	if m.gone {
		delete(x.repos, m.top)
		e.drawExplorer()
		return
	}
	again := r.again
	r.busy, r.again, r.stamp, r.asked, r.took = false, false, m.stamp, m.asked, m.took
	r.repo = m.repo
	news := false
	if m.err == nil {
		news = !maps.EqualFunc(r.changed, m.changed, maps.Equal[map[string]changedFile, map[string]changedFile])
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
	if news {
		e.drawExplorer()
	} else {
		x.watch.look(x)
	}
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
					if err := solvedOnDisk(ctx, f); err != nil {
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
func solvedOnDisk(ctx context.Context, f *git.File) error {
	if f.OneSided() {
		return fmt.Errorf("one side deleted %s: space g g asks which to take", f.Path)
	}
	data, err := os.ReadFile(f.Name())
	if err != nil {
		return err
	}
	if s, _ := charset.Decode(string(data)); stillMarked(ctx, f, s) {
		return errors.New("there still are conflicts in " + f.Path)
	}
	return nil
}
