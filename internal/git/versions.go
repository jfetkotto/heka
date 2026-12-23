package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Version is a commit, or the files as they are now if it has no ID.
type Version struct{ ID, Name string }

// Now reports whether it is the files as they are on disk.
func (v Version) Now() bool { return v.ID == "" }

// Versions are two of them, with the files that are not the same in both.
type Versions struct {
	Repo     *Repo
	From, To Version
	Files    []Changed
	root     string
}

// Changed is a file that is not the same in two versions.
type Changed struct {
	Path     string // from the root, with slashes
	From, To Entry  // without the text, and To without an ID if that is the file on disk
	// Added and Removed are how many lines there are. They are -1 if it is not text.
	Added, Removed int
}

// Name returns the path of the file on disk.
func (v *Versions) Name(c Changed) string {
	return filepath.Join(v.root, filepath.FromSlash(c.Path))
}

// Data returns the bytes of a file in both versions, as they would be on disk. The second
// one is empty if that is the file on disk.
func (v *Versions) Data(ctx context.Context, c Changed) (from, to string, err error) {
	for _, x := range []struct {
		e   Entry
		out *string
	}{{c.From, &from}, {c.To, &to}} {
		if !x.e.Exists() {
			continue
		}
		if !strings.HasPrefix(x.e.Mode, "100") {
			return "", "", errors.New(c.Path + " is not a regular file")
		}
		if *x.out, err = v.Repo.data(ctx, c.Path, x.e.ID); err != nil {
			return "", "", err
		}
	}
	return from, to, nil
}

// RootFrom returns the root by the way that the user came to a directory, which is at
// prefix in the repository. git knows only the real path. Where there is a link in it,
// files are to open as the user has them, or they would be open twice.
func (r *Repo) RootFrom(dir, prefix string) string {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return r.Root
	}
	const sep = string(filepath.Separator)
	if root, ok := strings.CutSuffix(dir+sep, sep+filepath.FromSlash(prefix)); ok && root != "" {
		return root
	}
	return r.Root
}

// Compare finds out which files differ between versions, as they are named for git diff:
// none for the last commit and now, one for that and now, or two, also as a..b, or as
// a...b for what b has changed since the two parted. Paths can follow, after -- if they
// could be taken for a version.
func Compare(ctx context.Context, dir string, args []string) (*Versions, error) {
	names, paths, sure := args, []string(nil), false
	for i, a := range args {
		if a == "--" {
			names, paths, sure = args[:i], args[i+1:], true
			break
		}
	}
	// What is named can be in a repository below the one that this is in.
	for _, a := range slices.Concat(paths, names) {
		if info, err := os.Stat(a); err == nil && (!sure || len(paths) > 0) {
			if dir = a; !info.IsDir() {
				dir = filepath.Dir(a)
			}
			break
		}
	}
	repo, prefix, err := Find(ctx, dir)
	if err != nil {
		return nil, err
	}
	v := &Versions{Repo: repo, root: repo.RootFrom(dir, prefix)}
	var found []Version
	for i, a := range names {
		some, err := repo.versions(ctx, a)
		_, missing := os.Lstat(a)
		switch {
		case err == nil && missing == nil && !sure:
			return nil, fmt.Errorf("%s is both a version and a file: write it before -- or after that", a)
		case err != nil && missing != nil || err != nil && sure:
			return nil, err
		case err == nil:
			found = append(found, some...)
			continue
		}
		paths = names[i:] // and what follows is others
		for _, p := range paths {
			if _, err := os.Lstat(p); err != nil {
				return nil, fmt.Errorf("there is no file %s: for one that is gone, write it after --", p)
			}
		}
		break
	}
	switch len(found) {
	case 0:
		some, err := repo.versions(ctx, "HEAD")
		if err != nil {
			return nil, errors.New("there is no commit yet")
		}
		v.From = some[0]
	case 1:
		v.From = found[0]
	case 2:
		v.From, v.To = found[0], found[1]
	default:
		return nil, errors.New("only two versions can be compared")
	}
	v.Files, err = v.changed(ctx, paths)
	return v, err
}

// versions returns the one or two that a name stands for.
func (r *Repo) versions(ctx context.Context, name string) ([]Version, error) {
	one := func(name string) (Version, error) {
		if name == "" {
			name = "HEAD"
		}
		none := fmt.Errorf("there is no file, branch, tag or commit %s", name)
		if strings.HasPrefix(name, "-") {
			return Version{}, none // which git would take for something to do
		}
		out, err := run(ctx, r.Root, "", "rev-parse", "--verify", "--quiet", name+"^{commit}")
		if err != nil {
			return Version{}, none
		}
		return Version{strings.TrimSpace(out), name}, nil
	}
	a, b, two := strings.Cut(name, "..")
	if !two || strings.Contains(a, "/") && strings.HasSuffix(a, "/") || a == "" && strings.HasPrefix(b, "/") {
		v, err := one(name) // or it is a path, such as ../a
		return []Version{v}, err
	}
	b, parted := strings.CutPrefix(b, ".")
	from, err := one(a)
	if err != nil {
		return nil, err
	}
	to, err := one(b)
	if err != nil {
		return nil, err
	}
	if parted {
		out, err := run(ctx, r.Root, "", "merge-base", from.ID, to.ID)
		if err != nil {
			return nil, fmt.Errorf("%s and %s have no commit in common", from.Name, to.Name)
		}
		id := strings.TrimSpace(out)
		from = Version{id, id[:min(8, len(id))]}
	}
	return []Version{from, to}, nil
}

// changed asks git which files differ.
func (v *Versions) changed(ctx context.Context, paths []string) ([]Changed, error) {
	args := []string{"-c", "diff.relative=false", "-c", "core.quotePath=false", "diff", "--raw", "--numstat", "-z", "--no-abbrev", "--no-renames", "--no-ext-diff", "--no-textconv"}
	args = append(append(args, submodules(ctx, v.Repo.Root)...), v.From.ID)
	if !v.To.Now() {
		args = append(args, v.To.ID)
	}
	args = append(args, "--")
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		args = append(args, abs)
	}
	out, err := run(ctx, v.Repo.Root, "", args...)
	if err != nil {
		return nil, err
	}
	var files []Changed
	at := map[string]int{}
	entry := func(mode, id string) Entry {
		if strings.Trim(mode, "0") == "" {
			return Entry{}
		}
		if strings.Trim(id, "0") == "" {
			id = "" // it is on disk, and git has no name for that
		}
		return Entry{Mode: mode, ID: id}
	}
	parts := strings.Split(out, "\x00")
	for i := 0; i < len(parts); i++ {
		if about, ok := strings.CutPrefix(parts[i], ":"); ok && i+1 < len(parts) {
			p := strings.Fields(about)
			i++
			name := parts[i]
			if _, twice := at[name]; twice || len(p) < 5 {
				continue // one with conflicts is there once more for that
			}
			at[name] = len(files)
			files = append(files, Changed{Path: name, From: entry(p[0], p[2]), To: entry(p[1], p[3])})
			continue
		}
		p := strings.SplitN(parts[i], "\t", 3)
		if len(p) < 3 {
			continue
		}
		if n, ok := at[p[2]]; ok {
			number := func(s string) int {
				if n, err := strconv.Atoi(s); err == nil {
					return n
				}
				return -1
			}
			files[n].Added, files[n].Removed = number(p[0]), number(p[1])
		}
	}
	return files, nil
}
