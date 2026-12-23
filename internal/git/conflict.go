package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

// Sides are what git has of a file that it could not merge. One that is not there did
// not have the file, or has deleted it.
type Sides struct{ Base, Ours, Theirs Entry }

// Sides returns what git has of the file with the texts, if it has conflicts.
func (f *File) Sides(ctx context.Context) (Sides, error) {
	s := f.sides
	for _, e := range []*Entry{&s.Base, &s.Ours, &s.Theirs} {
		if !e.Exists() || !(&File{Head: *e}).Lines() {
			continue
		}
		var err error
		if e.Text, err = f.Repo.text(ctx, f.Path, e.ID); err != nil {
			return s, err
		}
	}
	return s, nil
}

// OneSided reports whether the file has a conflict that is not in its lines, as a side
// does not have it, or has something that is no file.
func (f *File) OneSided() bool {
	s := f.sides
	return f.Conflict && !(s.Ours.Exists() && s.Theirs.Exists() && (&File{Head: s.Ours, Index: s.Theirs}).Lines())
}

// Deleted returns which sides do not have the file.
func (f *File) Deleted() (ours, theirs bool) { return !f.sides.Ours.Exists(), !f.sides.Theirs.Exists() }

// Solve has the index take a text for a file with conflicts, in place of the versions
// that it has of it.
func (f *File) Solve(ctx context.Context, text string) error {
	if mode := f.sides.mode(); mode != "" {
		f.Index.Mode = mode
	}
	return f.take(ctx, text)
}

// mode returns whether the file can be run, as the side says that has changed that.
func (s Sides) mode() string {
	if s.Ours.Mode == s.Base.Mode && s.Theirs.Exists() || !s.Ours.Exists() {
		return s.Theirs.Mode
	}
	return s.Ours.Mode
}

// SolveWith takes a side as a whole, both on disk and for the next commit. If that side
// does not have the file, it is deleted.
func (f *File) SolveWith(ctx context.Context, theirs bool) error {
	if !f.Conflict {
		return errors.New("there are no conflicts in " + f.Path)
	}
	side, name := f.sides.Ours, "--ours"
	if theirs {
		side, name = f.sides.Theirs, "--theirs"
	}
	if !side.Exists() {
		_, err := run(ctx, f.Repo.Root, "", "rm", "-q", "-f", "--", f.Path)
		return err
	}
	if err := f.Repo.filtered(ctx, f.Path); err != nil {
		return err
	}
	if _, err := run(ctx, f.Repo.Root, "", "checkout", "-q", "--no-recurse-submodules", name, "--", f.Path); err != nil {
		return err
	}
	return f.Add(ctx)
}

// Doing returns the command that git has begun and not finished, such as rebase, or "".
func (r *Repo) Doing() string {
	for _, x := range [][2]string{
		// The first ones pick commits as well.
		{"rebase-merge", "rebase"}, {"rebase-apply/applying", "am"}, {"rebase-apply", "rebase"},
		{"MERGE_HEAD", "merge"}, {"CHERRY_PICK_HEAD", "cherry-pick"}, {"REVERT_HEAD", "revert"},
	} {
		if _, err := os.Stat(filepath.Join(r.Dir, filepath.FromSlash(x[0]))); err == nil {
			return x[1]
		}
	}
	return ""
}

// Conflicted reports whether there are files with conflicts left.
func (r *Repo) Conflicted(ctx context.Context) (bool, error) {
	out, err := run(ctx, r.Root, "", "ls-files", "-u", "-z")
	return out != "", err
}
