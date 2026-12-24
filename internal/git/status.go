package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Status returns the files that are not the same in the last commit, in the index and
// on disk, without their texts. Those that git is to ignore are left out.
func (r *Repo) Status(ctx context.Context) ([]*File, error) {
	out, err := run(ctx, r.Root, "", append([]string{"status", "--porcelain=v2", "-z", "--untracked-files=all", "--no-renames"}, submodules(ctx, r.Root)...)...)
	if err != nil {
		return nil, err
	}
	var files []*File
	entry := func(mode, id string) Entry {
		if strings.Trim(id, "0") == "" {
			return Entry{} // it is not there
		}
		return Entry{Mode: mode, ID: id}
	}
	for _, line := range strings.Split(out, "\x00") {
		kind, rest, _ := strings.Cut(line, " ")
		f := &File{Repo: r, Staged: '.', OnDisk: '.'}
		switch kind {
		case "?":
			f.Path, f.OnDisk = rest, '?'
		case "1": // XY sub mH mI mW hH hI path
			p := strings.SplitN(rest, " ", 8)
			if len(p) < 8 || len(p[0]) != 2 {
				return nil, errors.New("git status says something unexpected")
			}
			f.Head, f.Index, f.Mode, f.Path = entry(p[2], p[5]), entry(p[3], p[6]), p[4], p[7]
			f.Staged, f.OnDisk = p[0][0], p[0][1]
		case "u": // XY sub m1 m2 m3 mW h1 h2 h3 path
			p := strings.SplitN(rest, " ", 10)
			if len(p) < 10 {
				return nil, errors.New("git status says something unexpected")
			}
			f.Conflict, f.OnDisk, f.Path = true, 'U', p[9]
			f.sides = Sides{entry(p[2], p[6]), entry(p[3], p[7]), entry(p[4], p[8])}
		default:
			continue
		}
		files = append(files, f)
	}
	return files, nil
}

// Lines reports whether what git has of the file are lines of text, and not another
// repository or a link.
func (f *File) Lines() bool {
	for _, e := range []Entry{f.Head, f.Index} {
		if e.Exists() && !strings.HasPrefix(e.Mode, "100") {
			return false
		}
	}
	return true
}

// ModeChanged reports whether the file that Status returned can be run on disk and not in the
// index, or the other way round.
func (f *File) ModeChanged() bool {
	const file = "100"
	return f.Mode != f.Index.Mode && strings.HasPrefix(f.Mode, file) && strings.HasPrefix(f.Index.Mode, file)
}

// Load reads the texts of a file that Status returned.
func (f *File) Load(ctx context.Context) error {
	for _, e := range []*Entry{&f.Head, &f.Index} {
		switch {
		case !e.Exists():
		case e == &f.Index && e.ID == f.Head.ID:
			e.Text = f.Head.Text
		default:
			var err error
			if e.Text, err = f.Repo.text(ctx, f.Path, e.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// Name returns the path of the file on disk.
func (f *File) Name() string { return filepath.Join(f.Repo.Root, filepath.FromSlash(f.Path)) }

// Add has the index take the file as it is on disk, also if it is not there any more.
func (f *File) Add(ctx context.Context) error {
	if err := f.Repo.filtered(ctx, f.Path); err != nil {
		return err
	}
	if info, err := os.Lstat(f.Name()); err == nil && info.IsDir() {
		// It is another repository, and add would look for changes in that.
		return f.Repo.StageAll(ctx, []*File{f})
	}
	_, err := run(ctx, f.Repo.Root, "", "add", "-A", "--", f.Path)
	return err
}

// StageAll has the index take files that Status returned as they are on disk, also those that
// are not there any more. It is one command however many there are, that old versions of git
// have as well.
func (r *Repo) StageAll(ctx context.Context, files []*File) error {
	if len(files) == 0 {
		return nil
	}
	var paths []string
	for _, f := range files {
		// Status has a slash after another repository that is new. With that git would leave it out,
		// and give no error.
		paths = append(paths, strings.TrimSuffix(f.Path, "/"))
	}
	if err := r.filtered(ctx, paths...); err != nil {
		return err
	}
	_, err := run(ctx, r.Root, strings.Join(paths, "\x00")+"\x00", "update-index", "--add", "--remove", "--replace", "-z", "--stdin")
	return err
}

// UnstageAll has the index take files that Status returned as the last commit has them.
func (r *Repo) UnstageAll(ctx context.Context, files []*File) error {
	var gone, back strings.Builder
	for _, f := range files {
		if f.Head.Exists() {
			back.WriteString(f.Head.Mode + " " + f.Head.ID + "\t" + f.Path + "\x00")
		} else if f.Index.Exists() {
			gone.WriteString("0 " + strings.Repeat("0", len(f.Index.ID)) + "\t" + f.Path + "\x00")
		}
	}
	if gone.Len()+back.Len() == 0 {
		return nil
	}
	// What goes is first, as it can be a file where the commit has a directory.
	_, err := run(ctx, r.Root, gone.String()+back.String(), "update-index", "-z", "--index-info")
	return err
}

// Reset has the index take the file as the last commit has it.
func (f *File) Reset(ctx context.Context) error {
	_, err := run(ctx, f.Repo.Root, "", "reset", "-q", "--", f.Path)
	return err
}

// ErrNotStaged is returned if a commit would have nothing in it.
var ErrNotStaged = errors.New("nothing is staged: space g s stages the change at the cursor")

// Draft is what there is to write a commit message with.
type Draft struct {
	Path string // of the file that git has for it
	// Message is what to begin with: that of a merge, or the user's template.
	Message string
	// Template is set if it is the latter, which is no message by itself.
	Template bool
	Diff     string // what is staged
}

// Draft returns what there is for the next commit.
func (r *Repo) Draft(ctx context.Context) (Draft, error) {
	d := Draft{Path: filepath.Join(r.Dir, "COMMIT_EDITMSG")}
	var err error
	if d.Diff, err = run(ctx, r.Root, "", "diff", "--cached", "--no-color", "--no-ext-diff", "--no-textconv"); err != nil {
		return d, err
	}
	_, merging := os.Stat(filepath.Join(r.Dir, "MERGE_HEAD"))
	if d.Diff == "" && merging != nil {
		return d, ErrNotStaged
	}
	// After a squash with conflicts there are both, and git begins with one after the other.
	var begun strings.Builder
	there := false
	for _, name := range []string{"SQUASH_MSG", "MERGE_MSG"} {
		data, err := os.ReadFile(filepath.Join(r.Dir, name))
		begun.Write(data)
		there = there || err == nil
	}
	if there {
		d.Message = r.withoutComments(ctx, begun.String())
		return d, nil
	}
	if name, err := run(ctx, r.Root, "", "config", "--type=path", "commit.template"); err == nil {
		name = strings.TrimSuffix(name, "\n")
		if !filepath.IsAbs(name) {
			name = filepath.Join(r.Root, name)
		}
		if data, err := os.ReadFile(name); err == nil {
			d.Message, d.Template = r.withoutComments(ctx, string(data)), true
		}
	}
	return d, nil
}

// withoutComments leaves out the lines that git has in a message for the user to read. What they
// begin with is a setting, which has had two names, and the last one in the settings counts.
func (r *Repo) withoutComments(ctx context.Context, s string) string {
	mark := "#"
	set, _ := run(ctx, r.Root, "", "config", "-z", "--get-regexp", `^core\.comment(char|string)$`) // fails if there is none
	for _, x := range strings.Split(set, "\x00") {
		if _, value, ok := strings.Cut(x, "\n"); value == "auto" {
			mark = "#" // it is only for what git adds to a message later
		} else if ok && value != "" {
			mark = value
		}
	}
	var sb strings.Builder
	for line := range strings.Lines(s) {
		if !strings.HasPrefix(line, mark) {
			sb.WriteString(line)
		}
	}
	return strings.TrimSpace(sb.String())
}

// Commit commits what is staged, and returns the commit in a few words. If it fails the
// error has all that git and the hooks had to say.
func (r *Repo) Commit(ctx context.Context, message string) (string, error) {
	// Hooks run in this, so it is to be as if the user had typed it.
	cmd := exec.CommandContext(ctx, "git", "-C", r.Root, "commit", "-q", "--cleanup=whitespace", "-F", "-")
	alone(cmd)
	cmd.Stdin = strings.NewReader(message)
	out, err := cmd.CombinedOutput()
	if err = finished(err); err != nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return "", errors.New(s)
		}
		return "", err
	}
	return r.last(ctx)
}

// last returns the last commit in a few words.
func (r *Repo) last(ctx context.Context) (string, error) {
	short, err := run(ctx, r.Root, "", "log", "-1", "--no-show-signature", "--format=%h %s")
	return strings.TrimSpace(short), err
}
