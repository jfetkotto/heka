package lsp

import (
	"encoding/json"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/glob"
	"github.com/jfetkotto/heka/internal/worker"
)

// Servers want to hear of files that change outside of the editor, as when a
// branch is switched. The files are looked at every so often: what systems have to
// tell of changes does not see those that another machine makes on a network
// drive, and on some it takes an open file for each.

// pollEvery is the least time between two looks. One that takes long is done less
// often.
const pollEvery = 2 * time.Second

// watcher is files that a server wants to hear of.
type watcher struct {
	base string // where to look
	glob *regexp.Regexp
	// whole is set if the pattern is for all of a path, not for what is below base.
	whole bool
	kinds int // of created (1), changed (2) and deleted (4)
}

type stamp struct {
	size int64
	time time.Time
}

const (
	fileCreated = iota + 1
	fileChanged
	fileDeleted
)

type fileEvent struct {
	URI  string `json:"uri"`
	Type int    `json:"type"`
}

// watchers reads what a registration is for.
func (c *Client) watchers(r registration) (out []watcher) {
	var o struct {
		Watchers []struct {
			Glob json.RawMessage `json:"globPattern"`
			Kind *int            `json:"kind"`
		} `json:"watchers"`
	}
	if err := json.Unmarshal(r.Options, &o); err != nil {
		c.log.Add(c.server.Name, "the files to watch make no sense: %v", err)
		return nil
	}
	for _, x := range o.Watchers {
		w := watcher{base: c.root, kinds: 7}
		if x.Kind != nil {
			w.kinds = *x.Kind
		}
		var pattern string
		if json.Unmarshal(x.Glob, &pattern) != nil {
			var rel struct {
				Base    json.RawMessage `json:"baseUri"` // or a folder with one
				Pattern string          `json:"pattern"`
			}
			_ = json.Unmarshal(x.Glob, &rel)
			var uri string
			if json.Unmarshal(rel.Base, &uri) != nil {
				var f folder
				_ = json.Unmarshal(rel.Base, &f)
				uri = f.URI
			}
			base, ok := Path(uri)
			if !ok {
				c.log.Add(c.server.Name, "cannot watch %s", x.Glob)
				continue
			}
			w.base, pattern = base, rel.Pattern
		} else if strings.HasPrefix(pattern, "/") {
			w.whole = true
			fixed := pattern
			if i := strings.IndexAny(fixed, "*?{["); i >= 0 {
				fixed = fixed[:i]
			}
			w.base = filepath.Dir(fixed + "x")
		}
		re, err := glob.Compile(pattern, false)
		if err != nil {
			c.log.Add(c.server.Name, "%v", err)
			continue
		}
		w.glob = re
		out = append(out, w)
	}
	return out
}

// watch begins to look at files, or at others than before, if a server wants to.
func (c *Client) watch() {
	c.capsMu.Lock()
	defer c.capsMu.Unlock()
	var all []watcher
	for _, r := range c.registered {
		if r.Method == "workspace/didChangeWatchedFiles" {
			all = append(all, c.watchers(r)...)
		}
	}
	if c.watching == nil {
		if len(all) == 0 {
			return
		}
		c.watching = make(chan []watcher, 1)
		worker.Go(c.poll)
	}
	select {
	case <-c.watching: // it has not looked at those, and need not
	default:
	}
	c.watching <- all
}

// Look has the files that are watched looked at now, as when one was written.
func (c *Client) Look() {
	select {
	case c.look <- struct{}{}:
	default: // it is to be done already
	}
}

func (c *Client) poll() {
	var all, before []watcher
	var known map[string]stamp
	next := time.NewTimer(pollEvery)
	defer next.Stop()
	for {
		fresh := false
		select {
		case next := <-c.watching:
			all, before, fresh = next, all, true
		case <-c.look:
		case <-next.C:
		case <-c.done:
			return
		case <-c.stopping:
			return
		}
		began := time.Now()
		now, ok := c.scan(all)
		if !ok {
			return
		}
		// What was watched already has events also when servers want to hear of more, as they
		// can do that each time that something has changed.
		news := func(path string) bool { return !fresh || watched(before, path) }
		var events []fileEvent
		for path, s := range now {
			was, ok := known[path]
			if !ok && news(path) {
				events = append(events, fileEvent{path, fileCreated})
			} else if ok && was != s {
				events = append(events, fileEvent{path, fileChanged})
			}
		}
		for path := range known {
			if _, ok := now[path]; !ok {
				events = append(events, fileEvent{path, fileDeleted})
			}
		}
		known = now
		events = slices.DeleteFunc(events, func(e fileEvent) bool {
			return !slices.ContainsFunc(all, func(w watcher) bool { return w.kinds&(1<<(e.Type-1)) != 0 && w.matches(e.URI) })
		})
		if len(events) > 0 {
			slices.SortFunc(events, func(a, b fileEvent) int { return strings.Compare(a.URI, b.URI) })
			for i := range events {
				events[i].URI = URI(events[i].URI)
			}
			c.Notify("workspace/didChangeWatchedFiles", map[string]any{"changes": events})
		}
		next.Reset(max(pollEvery, 20*time.Since(began)))
	}
}

func watched(all []watcher, path string) bool {
	return slices.ContainsFunc(all, func(w watcher) bool { return w.matches(path) })
}

func (w watcher) matches(path string) bool {
	if w.whole {
		return w.glob.MatchString(path)
	}
	rel, err := filepath.Rel(w.base, path)
	return err == nil && filepath.IsLocal(rel) && w.glob.MatchString(filepath.ToSlash(rel))
}

// scan returns the files that are watched, as they are now, or false if the client ends
// before it has looked at all.
func (c *Client) scan(all []watcher) (map[string]stamp, bool) {
	ends := func() bool {
		select {
		case <-c.done:
		case <-c.stopping:
		default:
			return false
		}
		return true
	}
	out := map[string]stamp{}
	var bases []string
	for _, w := range all {
		bases = append(bases, w.base)
	}
	slices.Sort(bases)
	done := ""
	for _, base := range bases {
		if done != "" && (base == done || strings.HasPrefix(base, strings.TrimSuffix(done, "/")+"/")) {
			continue // it was in the one before
		}
		done = base
		_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if ends() {
				return filepath.SkipAll
			}
			if err != nil {
				return nil // it went away, or is not for us to see
			}
			if d.IsDir() {
				if n := d.Name(); path != base && (n == ".git" || n == ".hg" || n == ".svn") {
					return filepath.SkipDir
				}
			}
			if !watched(all, path) {
				return nil
			}
			if info, err := d.Info(); err == nil {
				s := stamp{info.Size(), info.ModTime()}
				if d.IsDir() {
					s = stamp{} // what is in it is watched by itself
				}
				out[path] = s
			}
			return nil
		})
	}
	return out, !ends()
}
