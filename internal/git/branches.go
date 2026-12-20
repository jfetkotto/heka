package git

import (
	"context"
	"regexp"
	"slices"
	"strings"
)

// Tree is how commits hang together, by their index in a History.
type Tree struct {
	Parents [][]int
	// Names are the branches and tags for which a commit is the last one, with the current
	// branch first.
	Names [][]string
	Here  int // the one that the last commit has the file from, or -1
}

// merged are the messages that git and GitHub give a merge of one branch.
var merged = regexp.MustCompile(`^Merge (?:(?:remote-tracking )?branch '([^']+)'|pull request #\d+ from [^/\s]+/(\S+))`)

// entry is a commit as git log gives it.
type entry struct {
	Commit
	parents []string
}

// entries returns the commits that changed files, each before its parents, which are the
// next ones that are there.
func (r *Repo) entries(ctx context.Context, names []string, flags ...string) ([]entry, error) {
	args := append([]string{"log", "--exclude=refs/stash", "--all", "--full-history", "--parents", "--topo-order", "--no-follow", "--no-show-signature", "-z",
		"--format=tformat:%H%x1f%P%x1f%an%x1f%at%x1f%B"}, flags...)
	out, err := run(ctx, r.Root, "", append(append(args, "--"), names...)...)
	if err != nil {
		return nil, err
	}
	var list []entry
	for _, s := range strings.Split(out, "\x00") {
		if p := strings.SplitN(s, "\x1f", 5); len(p) == 5 {
			list = append(list, entry{Commit{ID: p[0], Author: p[2], When: unix(p[3]), Message: strings.TrimSpace(p[4])}, strings.Fields(p[1])})
		}
	}
	return list, nil
}

// build fills in the commits and how they hang together. every has all merges, and
// changed those commits alone that the file has a change from.
func (h *History) build(every, changed []entry) {
	needed := map[string][]string{}
	for _, c := range changed {
		needed[c.ID] = c.parents
	}
	n := len(every)
	at := make(map[string]int, n) // indexes count from the oldest here
	for i, c := range every {
		at[c.ID] = n - 1 - i
	}
	parents := make([][]int, n) // of those that are kept
	as, plain := make([]int, n), make([]int, n)
	kept := make([]bool, n)
	for i := range n {
		c := every[n-1-i]
		var from []int
		newest := -1 // it is no ancestor of the others
		for _, id := range c.parents {
			p, ok := at[id]
			if !ok {
				continue
			}
			newest = max(newest, plain[p])
			if p = as[p]; p >= 0 && !slices.Contains(from, p) && (len(from) == 0 || !reaches(parents, from[0], p)) {
				from = append(from, p)
			}
		}
		_, has := needed[c.ID]
		as[i], plain[i] = i, i
		if !has {
			plain[i] = newest
			if len(from) < 2 { // it merges what has no change of the file
				as[i] = -1
				if len(from) > 0 {
					as[i] = from[0]
				}
				continue
			}
		}
		kept[i], parents[i] = true, from
	}

	index := make([]int, n) // in Commits
	for i := n - 1; i >= 0; i-- {
		index[i] = -1
		if kept[i] {
			index[i] = len(h.Commits)
			c := every[n-1-i].Commit
			_, has := needed[c.ID]
			c.OnlyMerges = !has
			h.Commits = append(h.Commits, c)
		}
	}
	to := func(i int) int {
		if i < 0 {
			return -1
		}
		return index[i]
	}
	count := len(h.Commits)
	h.Full = Tree{Parents: make([][]int, count), Names: make([][]string, count), Here: -1}
	h.Plain = Tree{Parents: make([][]int, count), Names: make([][]string, count), Here: -1}
	h.last = make(map[string][2]int, n)
	for i := range n {
		c := every[n-1-i]
		h.last[c.ID] = [2]int{to(as[i]), to(plain[i])}
		if !kept[i] {
			continue
		}
		k := index[i]
		for _, p := range parents[i] {
			h.Full.Parents[k] = append(h.Full.Parents[k], index[p])
		}
		for _, id := range needed[c.ID] {
			if p, ok := at[id]; ok {
				h.Plain.Parents[k] = append(h.Plain.Parents[k], to(plain[p]))
			}
		}
		h.Commits[k].Same = to(plain[i])
		for _, p := range h.Full.Parents[k] {
			h.Commits[k].Parents = append(h.Commits[k].Parents, h.Commits[p].ID)
		}
	}
}

// reaches reports whether one commit comes after another. Later ones have higher indexes.
func reaches(parents [][]int, from, to int) bool {
	if from == to {
		return true
	}
	seen, next := map[int]bool{}, []int{from}
	for len(next) > 0 {
		i := next[len(next)-1]
		next = next[:len(next)-1]
		for _, p := range parents[i] {
			if p == to {
				return true
			}
			if p > to && !seen[p] {
				seen[p] = true
				next = append(next, p)
			}
		}
	}
	return false
}

// name finds which commits the branches and tags have the file from. Most end in one that
// is not about it, so this goes back from there. A merge is always one of those known.
func (h *History) name(ctx context.Context) error {
	out, err := run(ctx, h.repo.Root, "", "log", "--exclude=refs/stash", "--all", "--first-parent", "--no-show-signature", "--format=%H %P")
	if err != nil {
		return err
	}
	before := map[string]string{}
	for line := range strings.Lines(out) {
		if f := strings.Fields(line); len(f) > 1 {
			before[f[0]] = f[1]
		}
	}
	find := func(id string) [2]int {
		for id != "" {
			if at, ok := h.last[id]; ok {
				return at
			}
			id = before[id]
		}
		return [2]int{-1, -1}
	}
	if out, err := run(ctx, h.repo.Root, "", "rev-parse", "HEAD"); err == nil {
		at := find(strings.TrimSpace(out))
		h.Full.Here, h.Plain.Here = at[0], at[1]
	}

	out, err = run(ctx, h.repo.Root, "", "for-each-ref", "--sort=-creatordate", "--format=%(HEAD)%(refname) %(objectname) %(*objectname)", "refs/heads", "refs/tags", "refs/remotes")
	if err != nil {
		return err
	}
	type ref struct {
		name, id string
		kind     int // the order to name them in
	}
	var refs []ref
	for line := range strings.Lines(out) {
		f := strings.Fields(strings.TrimPrefix(strings.TrimPrefix(line, "*"), " "))
		if len(f) < 2 {
			continue
		}
		r := ref{id: f[len(f)-1]} // a tag with a message has an ID of its own
		if name, ok := strings.CutPrefix(f[0], "refs/heads/"); ok {
			r.name, r.kind = name, 1
			if line[0] == '*' {
				r.kind = 0
			}
		} else if name, ok := strings.CutPrefix(f[0], "refs/tags/"); ok {
			r.name, r.kind = name, 2
		} else if name, ok := strings.CutPrefix(f[0], "refs/remotes/"); ok && !strings.HasSuffix(name, "/HEAD") {
			r.name, r.kind = name, 3
		} else {
			continue
		}
		refs = append(refs, r)
	}
	slices.SortStableFunc(refs, func(a, b ref) int { return a.kind - b.kind })
	there := map[string]bool{}
	for _, r := range refs {
		at := find(r.id)
		for i, t := range []*Tree{&h.Full, &h.Plain} {
			if at[i] < 0 {
				continue
			}
			names := &t.Names[at[i]]
			if _, local, _ := strings.Cut(r.name, "/"); r.kind == 3 && slices.Contains(*names, local) {
				continue // it says the same as the branch here
			}
			*names = append(*names, r.name)
		}
		if r.kind < 2 {
			there[r.name] = true
		}
	}

	// Of branches that are gone only the message of the merge has the name.
	for i, c := range h.Commits {
		from := h.Full.Parents[i]
		if m := merged.FindStringSubmatch(c.Message); m != nil && len(from) == 2 && !there[m[1]+m[2]] {
			h.Commits[from[1]].Branch = m[1] + m[2]
		}
	}
	return nil
}
