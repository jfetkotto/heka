package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

// maxSaid is how much of what a command says is kept.
const maxSaid = 4 << 20

// WantsEditor is what a command says if it would have opened an editor.
const WantsEditor = "git wants an editor for this"

// alone has a command run with no terminal: what it would ask or draw there would be in
// the middle of the editor. It also has all that the command starts end with it, and has
// them asked to end before they are made to: git then removes its locks, which would keep
// every later git from doing anything.
func alone(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = 3 * time.Second
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Env = slices.DeleteFunc(cmd.Env, func(s string) bool { return strings.HasPrefix(s, "GPG_TTY=") })
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0")
}

// finished returns the error of a command that alone was used for. If something that git
// left behind held on to its output, such as an ssh that stays for the next time, git
// itself did what it was to do.
func finished(err error) error {
	if errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	return err
}

// english returns an environment in which git does not translate what it says, as some
// of that is looked at here. What text is written in stays as it was: hooks and filters
// run in this too.
func english(env []string) []string {
	var all string
	out := make([]string, 0, len(env)+2)
	for _, s := range env {
		switch name, value, _ := strings.Cut(s, "="); name {
		case "LC_ALL": // it would have the last word
			all = value
		case "LC_MESSAGES", "LANGUAGE":
		default:
			out = append(out, s)
		}
	}
	if all != "" {
		out = append(out, "LC_CTYPE="+all)
	}
	return append(out, "LC_MESSAGES=C")
}

// Command runs git as the user typed it, and returns all that it says. With an error
// that is why it failed. It says it in English, for WantsTerminal.
func Command(ctx context.Context, dir string, columns int, args ...string) (said string, err error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "color.ui=false"}, args...)...)
	alone(cmd)
	refuse := "echo '" + WantsEditor + "' >&2; false"
	cmd.Env = append(english(cmd.Env), "GIT_PAGER=cat", "PAGER=cat", "TERM=dumb", "GIT_EDITOR="+refuse, "GIT_SEQUENCE_EDITOR="+refuse, fmt.Sprintf("COLUMNS=%d", columns))
	out := &limited{max: maxSaid}
	cmd.Stdout, cmd.Stderr = out, out
	err = finished(cmd.Run())
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("git is not installed")
	}
	if ctx.Err() != nil {
		err = errors.New("stopped")
	}
	return plain(out), err
}

// InTerminal returns the command to run git as the user typed it, for something that gives
// it the terminal.
func InTerminal(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	return cmd
}

// limited keeps the first part of what is written to it.
type limited struct {
	bytes.Buffer
	max  int
	more bool
}

func (l *limited) Write(p []byte) (int, error) {
	room := l.max - l.Len()
	if room < len(p) {
		l.more = true
	}
	l.Buffer.Write(p[:max(min(room, len(p)), 0)])
	return len(p), nil
}

var escapes = regexp.MustCompile(`\x1b(\[[0-9;?]*[a-zA-Z]|\][^\x07\x1b]*(\x07|\x1b\\))`)

// plain returns what was said as text: without colours, and of lines that were written
// over again and again the last state.
func plain(l *limited) string {
	var sb strings.Builder
	for line := range strings.Lines(escapes.ReplaceAllString(strings.ToValidUTF8(l.String(), "\uFFFD"), "")) {
		line, end := strings.TrimRight(line, "\r\n"), strings.HasSuffix(line, "\n")
		sb.WriteString(line[strings.LastIndexByte(line, '\r')+1:])
		if end {
			sb.WriteByte('\n')
		}
	}
	if l.more {
		sb.WriteString("\n[there is more]\n")
	}
	return sb.String()
}

// WantsTerminal reports whether a command failed as it had no terminal to ask in.
func WantsTerminal(said string) bool {
	return slices.ContainsFunc([]string{
		WantsEditor, "terminal prompts disabled", "could not read Username", "could not read Password",
		"Host key verification failed", "Permission denied (publickey", "gpg failed to sign", "needs a terminal", "not a tty",
	}, func(s string) bool { return strings.Contains(said, s) })
}

// Where returns the directory to run a command in for something in dir: here, the working
// directory, if that is in the same repository, as paths are typed from there.
func Where(ctx context.Context, here, dir string) string {
	repo, _, err := Find(ctx, dir)
	if err != nil {
		return here // to make one, for example
	}
	if r, _, err := Find(ctx, here); err == nil && r.Root == repo.Root {
		return here
	}
	return repo.Root
}

// Words are what a command can be completed with.
type Words struct {
	Dir                             string // that paths are from
	Commands                        []string
	Branches, Remote, Tags, Remotes []string // Remote has the branches of the Remotes
}

// FindWords returns them for something in dir, as Where has it. What there is none of is left
// out.
func FindWords(ctx context.Context, here, dir string) (w Words) {
	w.Dir = Where(ctx, here, dir)
	fields := func(args ...string) []string {
		out, _ := run(ctx, w.Dir, "", args...)
		return strings.Fields(out)
	}
	w.Commands = fields("--list-cmds=list-mainporcelain,alias,list-complete")
	slices.Sort(w.Commands)
	w.Commands = slices.Compact(w.Commands)
	for _, ref := range fields("for-each-ref", "--format=%(refname)", "refs/heads", "refs/remotes", "refs/tags") {
		if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			w.Branches = append(w.Branches, name)
		} else if name, ok := strings.CutPrefix(ref, "refs/tags/"); ok {
			w.Tags = append(w.Tags, name)
		} else if name, ok := strings.CutPrefix(ref, "refs/remotes/"); ok && filepath.Base(name) != "HEAD" {
			w.Remote = append(w.Remote, name)
		}
	}
	w.Remotes = fields("remote")
	return w
}
