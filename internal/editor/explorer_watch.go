package editor

import (
	"context"
	"maps"
	"os"
	"sync"
	"time"

	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/worker"
)

const (
	// dirWatch is how often to look whether something else has changed the directories that
	// the explorer shows. As with fileWatch, the system would not tell for a network drive.
	dirWatch = time.Second
	// dirSettled is how old the time of a directory has to be for the next change to it to
	// give it another one, also on disks that only count seconds.
	dirSettled = 2 * time.Second
)

// dirStamp is by what to see that a directory has changed.
type dirStamp struct {
	time time.Time // of its last change, or zero if there is none to see
	// settled is set if it was old enough when the directory was read. If not, that has to
	// be done once more to be sure that nothing was missed.
	settled bool
}

func stampOf(path string) dirStamp {
	info, err := os.Stat(path)
	if err != nil {
		return dirStamp{}
	}
	return dirStamp{info.ModTime(), time.Since(info.ModTime()) > dirSettled}
}

// changed reports whether a directory is to be read again that has another stamp now.
func (was dirStamp) changed(now dirStamp) bool {
	return !was.time.Equal(now.time) || !was.settled && now.settled
}

// dirWatcher looks for what something else changes in the explorer. There is one for as long
// as that is shown.
type dirWatcher struct {
	ctx  context.Context
	stop context.CancelFunc

	mu    sync.Mutex
	dirs  map[string]dirStamp
	repos map[string]repoStamp
}

type repoStamp struct {
	repo         *git.Repo
	stamp        string
	stale        bool
	soonest, due time.Time
}

func watchDirs(x *explorer, messages chan<- Message) *dirWatcher {
	w := &dirWatcher{}
	w.ctx, w.stop = context.WithCancel(context.Background())
	worker.Go(func() {
		tick := time.NewTicker(dirWatch)
		defer tick.Stop()
		for {
			select {
			case <-w.ctx.Done():
				return
			case <-tick.C:
			}
			m := w.find()
			if len(m.dirs) == 0 && len(m.repos) == 0 {
				continue
			}
			m.x = x
			select {
			case messages <- m:
			case <-w.ctx.Done():
				return
			}
		}
	})
	return w
}

// find returns what is not as it was.
func (w *dirWatcher) find() (m explorerStale) {
	w.mu.Lock()
	dirs, repos := maps.Clone(w.dirs), maps.Clone(w.repos)
	w.mu.Unlock()
	for path, was := range dirs {
		if was.changed(stampOf(path)) {
			m.dirs = append(m.dirs, path)
		}
	}
	for top, was := range repos {
		if now := time.Now(); now.After(was.due) || now.After(was.soonest) && (was.stale || was.repo.Stamp() != was.stamp) {
			m.repos = append(m.repos, top)
		}
	}
	return m
}

// look has it look at the directories that are in the tree by now.
func (w *dirWatcher) look(x *explorer) {
	dirs, repos := map[string]dirStamp{}, map[string]repoStamp{}
	for _, r := range x.rows {
		if d := x.dirs[r.path]; r.Dir && x.open[r.path] && d != nil && d.known && !d.busy {
			dirs[r.path] = d.stamps
		}
	}
	for top, r := range x.repos {
		if r.repo != nil && !r.busy {
			repos[top] = repoStamp{r.repo, r.stamp, r.stale, r.soonest(), r.due(len(x.repos))}
		}
	}
	w.mu.Lock()
	w.dirs, w.repos = dirs, repos
	w.mu.Unlock()
}

type explorerStale struct {
	x           *explorer
	dirs, repos []string
}

func (m explorerStale) apply(e *Editor) {
	if e.explorer != m.x || e.side == nil {
		return
	}
	for _, path := range m.dirs {
		if m.x.dirs[path] == nil {
			continue // it is gone by now
		}
		e.readDir(path, false)
		e.staleRepo(m.x.dirs[path].Repo) // files that came or went are news for git too
	}
	for _, top := range m.repos {
		e.readRepo(top, false)
	}
	m.x.watch.look(m.x)
}
