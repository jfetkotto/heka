package picker

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/git"
)

// Entry is something in a directory.
type Entry struct {
	Name string
	// Dir is set for directories, and for links to them.
	Dir, Link bool
	// Repo is set for the top of a git repository.
	Repo bool
	// Out is set for what Files would leave out.
	Out bool
}

// Listing is what is in a directory.
type Listing struct {
	Entries []Entry
	// Real is the path of the directory without links in it, and Repo that of the top of
	// the git repository that it is in, or "".
	Real, Repo string
}

// List returns what is in a directory, with a mark on what Files would leave out. base is
// the path of dir from the top of the project. What git has for itself is not there at all.
func List(ctx context.Context, dir string, exclude Exclude, base string) (Listing, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return Listing{}, err
	}
	l := Listing{Real: real}
	l.Repo, _ = repository(real)
	found, err := os.ReadDir(dir)
	if err != nil {
		return Listing{}, err
	}
	out := exclude.matcher(base)
	var names []string
	for _, f := range found {
		name := f.Name()
		if name == gitDir {
			continue
		}
		x := Entry{Name: name, Dir: f.IsDir(), Link: f.Type()&fs.ModeSymlink != 0}
		path := filepath.Join(dir, name)
		if x.Link {
			info, err := os.Stat(path)
			x.Dir = err == nil && info.IsDir()
		} else if x.Dir {
			_, err := os.Lstat(filepath.Join(path, gitDir))
			x.Repo = err == nil
		}
		x.Out = out(name, x.Dir)
		names = append(names, name)
		l.Entries = append(l.Entries, x)
	}
	ignored, err := gitIgnores(ctx, l, names)
	for i := range l.Entries {
		x := &l.Entries[i]
		if err != nil { // as Files does without git
			x.Out = x.Out || strings.HasPrefix(x.Name, ".")
		} else {
			x.Out = x.Out || ignored[x.Name]
		}
	}
	return l, ctx.Err()
}

var errNoRepository = errors.New("not in a git repository")

// gitIgnores returns which of the names in a directory git ignores. It does not say so of
// what it has all the same.
func gitIgnores(ctx context.Context, l Listing, names []string) (map[string]bool, error) {
	if l.Repo == "" {
		return nil, errNoRepository
	}
	if len(names) == 0 {
		return nil, nil
	}
	cmd := exec.CommandContext(ctx, "git", slices.Concat([]string{"-C", l.Real}, git.Monitor(ctx, l.Real), []string{"check-ignore", "-z", "--stdin"})...)
	// A name can look like a pattern of git's, such as :x, but not with this before it.
	cmd.Stdin = strings.NewReader("./" + strings.Join(names, "\x00./") + "\x00")
	var out bytes.Buffer
	cmd.Stdout = &out
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) { // which is for none
		return nil, err
	}
	ignored := map[string]bool{}
	for name := range strings.SplitSeq(out.String(), "\x00") {
		ignored[strings.TrimPrefix(name, "./")] = true
	}
	return ignored, nil
}
