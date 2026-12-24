// Package git asks git about files, and has it change what is staged. It runs the
// git program, so that settings, filters and kinds of repositories are whatever the
// user's git makes of them. All of it can take a while: none is for the goroutine
// that the editor runs on.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/jfetkotto/heka/internal/charset"
)

// ErrNone is returned for a file that is in no repository.
var ErrNone = errors.New("this is not in a git repository")

// Repo is a repository with files checked out.
type Repo struct {
	Root string
	// Dir is where git keeps what is only for this checkout, and Common what is for
	// all of them. They differ in a worktree.
	Dir, Common string
}

// Entry is a file as a commit or the index has it.
type Entry struct {
	Mode, ID string // "" if it is not there
	Text     string // as it would be on disk
}

// Exists reports whether there is such a file.
func (e Entry) Exists() bool { return e.ID != "" }

// File is what git has of a file.
type File struct {
	Repo *Repo
	Path string // from the root, with slashes
	// Head is how the last commit has it, and Index how the next one would.
	Head, Index Entry
	// Mode is that of the file on disk, as git sees it, if Status returned the file.
	Mode string
	// Conflict is set during a merge that cannot be done without the user.
	Conflict bool
	sides    Sides // without the texts
	// Staged is the letter that git status has for how Index differs from Head, and OnDisk
	// that for how the file differs from Index: '.' if it does not, '?' for a file that is
	// new to git and 'U' for a conflict. Only Status sets them.
	Staged, OnDisk byte
	// Loose is as Repo.Loose has it. Only Read sets it.
	Loose bool
	ends  lineEnds
	// Refused is why there are no texts, if a filter is needed that does not run: what git has
	// is not what the file has then. Only Read sets it.
	Refused error
}

// run has git do something in a directory.
func run(ctx context.Context, dir, in string, args ...string) (string, error) {
	cmd := Looking(ctx, dir, args...)
	alone(cmd)
	// Names of files are not patterns, and to look at something is no reason to take
	// a lock that another git could be waiting for.
	cmd.Env = append(english(cmd.Env), "GIT_LITERAL_PATHSPECS=1", "GIT_OPTIONAL_LOCKS=0")
	cmd.Stdin = strings.NewReader(in)
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := finished(cmd.Run()); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", errors.New("git is not installed")
		}
		if msg := strings.TrimSpace(said.String()); msg != "" {
			return out.String(), errors.New(strings.TrimPrefix(msg, "fatal: "))
		}
		return out.String(), fmt.Errorf("git %s: %w", args[0], err)
	}
	return out.String(), nil
}

// Find returns the repository that a directory is in, and the path of the directory in
// it, which is empty or ends with a slash.
func Find(ctx context.Context, dir string) (*Repo, string, error) {
	// It has no way to end paths with a NUL, and there can be a line end in them. What is between
	// them says true, as the first one is an error outside of a work tree.
	const between = "--is-inside-work-tree"
	out, err := run(ctx, dir, "", "rev-parse", "--show-toplevel", between, "--absolute-git-dir", between, "--git-common-dir", between, "--show-prefix")
	if err != nil {
		for _, s := range []string{"not a git repository", "must be run in a work tree", "cannot use bare repository"} {
			if strings.Contains(err.Error(), s) {
				err = ErrNone
				break
			}
		}
		return nil, "", err
	}
	paths := strings.Split(strings.TrimSuffix(out, "\n"), "\ntrue\n")
	if len(paths) != 4 {
		return nil, "", ErrNone
	}
	common := paths[2]
	if !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	return &Repo{Root: paths[0], Dir: paths[1], Common: common}, paths[3], nil
}

// Read returns what git has of a file. was is what it had before, or nil: texts that
// are the same are not read again.
func Read(ctx context.Context, path string, was *File) (*File, error) {
	f, err := At(ctx, path)
	if err != nil {
		return nil, err
	}
	return f, f.read(ctx, was)
}

// At returns a file of which only the place in its repository is known.
func At(ctx context.Context, path string) (*File, error) {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	repo, prefix, err := Find(ctx, filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	return &File{Repo: repo, Path: prefix + filepath.Base(path)}, nil
}

// readIndex finds out what the index has of the file, without the texts. With conflicts that is
// its sides, and Index is the last of them. The file gets the name that it has there, or what is
// staged would be another one.
func (f *File) readIndex(ctx context.Context) error {
	list := func() (string, error) {
		return run(ctx, f.Repo.Root, "", "ls-files", "-s", "--eol", "-z", "--", f.Path)
	}
	out, err := list()
	if err == nil && out == "" && f.otherCase(ctx) {
		out, err = list()
	}
	if err != nil {
		return err
	}
	f.Index, f.Conflict, f.sides, f.ends = Entry{}, false, Sides{}, lineEnds{}
	depth := strings.Count(f.Path, "/")
	for _, line := range strings.Split(out, "\x00") {
		about, line, _ := strings.Cut(line, "\t")
		ends, name, _ := strings.Cut(line, "\t")
		// Others are in a directory of that name. On macOS git says é in its own way.
		if p := strings.Fields(about); strings.Count(name, "/") == depth && len(p) == 3 {
			f.Path, f.Index, f.ends = name, Entry{Mode: p[0], ID: p[1]}, lineEndsOf(ends)
			switch p[2] {
			case "1":
				f.sides.Base = f.Index
			case "2":
				f.sides.Ours = f.Index
			case "3":
				f.sides.Theirs = f.Index
			}
			f.Conflict = f.Conflict || p[2] != "0"
		}
	}
	return nil
}

// otherCase gives the file the name that the index has for it in another case, and reports whether
// there is one: most disks of macOS take readme for README.
func (f *File) otherCase(ctx context.Context) bool {
	same := func(path string) bool {
		x, err := os.Lstat(f.Name())
		y, err2 := os.Lstat(filepath.Join(f.Repo.Root, filepath.FromSlash(path)))
		return err == nil && err2 == nil && os.SameFile(x, y)
	}
	other := strings.ToUpper(f.Path)
	if other == f.Path {
		other = strings.ToLower(f.Path)
	}
	if other == f.Path || !same(other) {
		return false // this disk tells them apart, and git need not be asked
	}
	out, err := run(ctx, f.Repo.Root, "", "--no-literal-pathspecs", "ls-files", "-z", "--", ":(icase,literal)"+f.Path)
	for _, name := range strings.Split(out, "\x00") {
		if err == nil && name != "" && same(name) {
			f.Path = name
			return true
		}
	}
	return false
}

func (f *File) read(ctx context.Context, was *File) error {
	err := f.readIndex(ctx)
	if err != nil {
		return err
	}
	f.Refused = f.Repo.filtered(ctx, f.Path)
	f.Head, f.Loose = Entry{}, f.loose(ctx)
	// This fails if there is no commit yet, and then there is no such file either.
	out, _ := run(ctx, f.Repo.Root, "", "ls-tree", "-z", "--full-tree", "HEAD", "--", f.Path)
	about, _, _ := strings.Cut(out, "\t")
	if p := strings.Fields(about); len(p) == 3 && p[1] == "blob" {
		f.Head = Entry{Mode: p[0], ID: p[2]}
	}
	known := map[string]string{}
	if was != nil && was.Path == f.Path && was.Repo.Root == f.Repo.Root && was.Refused == nil {
		known[was.Head.ID], known[was.Index.ID] = was.Head.Text, was.Index.Text
	}
	for _, e := range []*Entry{&f.Head, &f.Index} {
		if !strings.HasPrefix(e.Mode, "100") {
			*e = Entry{} // a link or another repository, which has no lines
			continue
		}
		if f.Refused != nil {
			continue
		}
		text, ok := known[e.ID]
		if !ok {
			if text, err = f.Repo.text(ctx, f.Path, e.ID); err != nil {
				return err
			}
			known[e.ID] = text
		}
		e.Text = text
	}
	return nil
}

// text returns the text in a blob, as that of a file with a path.
func (r *Repo) text(ctx context.Context, path, id string) (string, error) {
	data, err := r.data(ctx, path, id)
	text, _ := charset.Decode(data)
	return text, err
}

// HeadData returns the bytes that the last commit has of the file.
func (f *File) HeadData(ctx context.Context) (string, error) {
	return f.Repo.data(ctx, f.Path, f.Head.ID)
}

// data returns what is in a blob, as a file with a path would have it on disk. It is an error
// if that takes a filter which does not run: nobody must take what there is for the file.
func (r *Repo) data(ctx context.Context, path, id string) (string, error) {
	if err := r.filtered(ctx, path); err != nil {
		return "", err
	}
	return run(ctx, r.Root, "", "cat-file", "--filters", "--path="+path, id)
}

// Branch returns the branch that is checked out, or the short name of the commit if it
// is none.
func (r *Repo) Branch(ctx context.Context) string {
	if out, err := run(ctx, r.Root, "", "symbolic-ref", "--short", "-q", "HEAD"); err == nil {
		return strings.TrimSpace(out)
	}
	out, _ := run(ctx, r.Root, "", "rev-parse", "--short", "HEAD")
	return strings.TrimSpace(out)
}

// Stamp returns something that is another whenever a commit, what is staged or the
// branch has changed. It only looks at a few files, so it can be asked for often.
func (r *Repo) Stamp() string {
	var sb strings.Builder
	head := filepath.Join(r.Dir, "HEAD")
	files := []string{head, filepath.Join(r.Dir, "index"), filepath.Join(r.Dir, "logs", "HEAD"), filepath.Join(r.Common, "packed-refs")}
	for _, dir := range []string{r.Dir, r.Common} { // where all of that is if git keeps it in tables
		files = append(files, filepath.Join(dir, "reftable", "tables.list"))
	}
	if data, err := os.ReadFile(head); err == nil {
		if ref, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "ref: "); ok {
			files = append(files, filepath.Join(r.Common, filepath.FromSlash(ref)))
		}
	}
	for _, name := range files {
		if info, err := os.Stat(name); err == nil {
			fmt.Fprintf(&sb, "%d %d;", info.ModTime().UnixNano(), info.Size())
		} else {
			sb.WriteString("-;")
		}
	}
	return sb.String()
}

// Since reports whether there have been commits after one, or any at all if that is "".
func (r *Repo) Since(ctx context.Context, id string) bool {
	now, err := r.Head(ctx)
	if err != nil || now == id || id == "" {
		return err == nil && now != id
	}
	_, err = run(ctx, r.Root, "", "merge-base", "--is-ancestor", id, now) // another branch can be there now
	return err == nil
}

// Head returns the last commit.
func (r *Repo) Head(ctx context.Context) (string, error) {
	out, err := run(ctx, r.Root, "", "rev-parse", "HEAD")
	if err != nil {
		return "", errors.New("there is no commit yet")
	}
	return strings.TrimSpace(out), nil
}
