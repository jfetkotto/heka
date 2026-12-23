package git

import (
	"context"
	"slices"
	"strconv"
	"strings"
)

// Summary is how the files of a repository differ from the last commit, in short.
type Summary struct {
	// Added and Removed are how many lines, of the files that git has.
	Added, Removed int
	// Dirty is set if there is anything to commit or to add.
	Dirty bool
}

// Summary returns that of the files on disk.
func (r *Repo) Summary(ctx context.Context) (Summary, error) {
	var s Summary
	out, err := run(ctx, r.Root, "", append([]string{"status", "--porcelain", "--untracked-files=normal"}, submodules(ctx, r.Root)...)...)
	if err != nil || out == "" {
		return s, err
	}
	s.Dirty = true
	base := "HEAD"
	if _, err := r.Head(ctx); err != nil {
		// There is no commit yet, so it is what comes before all of them.
		if base, err = run(ctx, r.Root, "", "hash-object", "-t", "tree", "--stdin"); err != nil {
			return s, err
		}
		base = strings.TrimSpace(base)
	}
	out, err = run(ctx, r.Root, "", slices.Concat([]string{"diff", "--no-ext-diff", "--no-textconv", "--numstat"}, submodules(ctx, r.Root), []string{base})...)
	if err != nil {
		return s, err
	}
	for line := range strings.Lines(out) {
		p := strings.SplitN(line, "\t", 3)
		if len(p) < 3 {
			continue
		}
		added, _ := strconv.Atoi(p[0]) // a binary file has none
		removed, _ := strconv.Atoi(p[1])
		s.Added, s.Removed = s.Added+added, s.Removed+removed
	}
	return s, nil
}
