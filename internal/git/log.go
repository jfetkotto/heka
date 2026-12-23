package git

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/charset"
)

// Commit is one that changed a file.
type Commit struct {
	ID      string
	Parents []string // those before it that changed the file, and not all there are
	Author  string
	When    time.Time
	Message string
	// OnlyMerges is set if this has no change of its own, and Same is then the commit to show
	// where such merges are left out.
	OnlyMerges bool
	Same       int
	Branch     string // what this was merged from, if that is gone, or ""
}

// History is all that became of a file, on every branch.
type History struct {
	Commits []Commit // each before its parents
	Full    Tree     // with the merges that brought a change
	Plain   Tree     // without those that only do that
	// last has for every merge and commit which one in Full and in Plain has its text.
	last map[string][2]int
	// names are what the file was called, the latest first.
	names []string
	repo  *Repo
}

// Loose is Repo.Loose for the file as it is now.
func (h *History) Loose(ctx context.Context) bool { return h.repo.Loose(ctx, h.names[0]) }

// History returns the history of a file. It has no commits if none has the file.
func (f *File) History(ctx context.Context) (*History, error) {
	h := &History{names: []string{f.Path}, repo: f.Repo}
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
	// What came to nothing is part of it too.
	every, err := f.Repo.entries(ctx, h.names)
	if err != nil {
		return nil, err
	}
	changed, err := f.Repo.entries(ctx, h.names, "--simplify-merges")
	if err != nil {
		return nil, err
	}
	h.build(every, changed)
	return h, h.name(ctx)
}

func unix(s string) time.Time {
	sec, _ := strconv.ParseInt(s, 10, 64)
	return time.Unix(sec, 0)
}

// ErrNoText is returned for a file that has no lines to show.
var ErrNoText = errors.New("this is not text")

// Text returns the file as of a commit, and what it was called then, which is "" if the
// commit does not have it.
func (h *History) Text(ctx context.Context, commit string) (text, name string, err error) {
	data, name, err := h.Data(ctx, commit)
	if err != nil {
		return "", name, err
	}
	if text, _ = charset.Decode(data); strings.Contains(text, "\x00") {
		return text, name, ErrNoText
	}
	return text, name, nil
}

// Data is Text for the bytes of the file, whether they are text or not.
func (h *History) Data(ctx context.Context, commit string) (data, name string, err error) {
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
			data, err := h.repo.data(ctx, name, id)
			return data, name, err
		}
	}
	return "", "", nil
}
