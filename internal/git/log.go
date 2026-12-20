package git

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Commit is one that changed a file.
type Commit struct {
	ID      string
	Parents []string // those before it that changed the file, and not all there are
	Author  string
	When    time.Time
	Message string
}

// History is all that became of a file, on every branch.
type History struct {
	Commits []Commit // each before its parents
	Here    int      // the one that the last commit has the file from, or -1
	// names are what the file was called, the latest first.
	names []string
	repo  *Repo
}

// History returns the history of a file. It has no commits if none has the file.
func (f *File) History(ctx context.Context) (*History, error) {
	h := &History{Here: -1, names: []string{f.Path}, repo: f.Repo}
	// This fails if there is no commit yet, and then there are no other names.
	out, _ := run(ctx, f.Repo.Root, "", "log", "--follow", "-M", "--no-show-signature", "--format=", "--name-status", "-z", "--diff-filter=R", "--", f.Path)
	fields := strings.Split(strings.ReplaceAll(out, "\n", "\x00"), "\x00")
	for i := 0; i+2 < len(fields); i++ {
		if s, ok := strings.CutPrefix(fields[i], "R"); ok {
			if _, err := strconv.Atoi(s); err == nil {
				if !slices.Contains(h.names, fields[i+1]) {
					h.names = append(h.names, fields[i+1])
				}
				i += 2
			}
		}
	}
	// What came to nothing is part of it too, but not merges that change nothing of it.
	out, err := run(ctx, f.Repo.Root, "", append([]string{"log", "--exclude=refs/stash", "--all", "--full-history", "--simplify-merges", "--parents",
		"--topo-order", "--no-follow", "--no-show-signature", "-z", "--format=tformat:%H%x1f%P%x1f%an%x1f%at%x1f%B", "--"}, h.names...)...)
	if err != nil {
		return nil, err
	}
	for _, s := range strings.Split(out, "\x00") {
		p := strings.SplitN(s, "\x1f", 5)
		if len(p) < 5 {
			continue
		}
		sec, _ := strconv.ParseInt(p[3], 10, 64)
		h.Commits = append(h.Commits, Commit{p[0], strings.Fields(p[1]), p[2], time.Unix(sec, 0), strings.TrimSpace(p[4])})
	}
	if out, err := run(ctx, f.Repo.Root, "", append([]string{"rev-list", "-1", "HEAD", "--"}, h.names...)...); err == nil {
		id := strings.TrimSpace(out)
		h.Here = slices.IndexFunc(h.Commits, func(c Commit) bool { return c.ID == id })
	}
	return h, nil
}

// ErrNoText is returned for a file that has no lines to show.
var ErrNoText = errors.New("this is not text")

// Text returns the file as of a commit, and what it was called then, which is "" if the
// commit does not have it.
func (h *History) Text(ctx context.Context, commit string) (text, name string, err error) {
	out, err := run(ctx, h.repo.Root, "", append([]string{"ls-tree", "-z", "--full-tree", commit, "--"}, h.names...)...)
	if err != nil {
		return "", "", err
	}
	ids := map[string]string{}
	for _, line := range strings.Split(out, "\x00") {
		about, name, _ := strings.Cut(line, "\t")
		if p := strings.Fields(about); len(p) == 3 && strings.HasPrefix(p[0], "100") {
			ids[name] = p[2]
		}
	}
	for _, name := range h.names {
		if id, ok := ids[name]; ok {
			text, err := h.repo.text(ctx, name, id)
			if err == nil && strings.Contains(text, "\x00") {
				err = ErrNoText
			}
			return text, name, err
		}
	}
	return "", "", nil
}
