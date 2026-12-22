package git

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// monitors are the results of Monitor, by directory.
var monitors sync.Map

// Monitor returns arguments to go before the command for a git that only looks at something in
// a directory. git runs what core.fsmonitor names each time it does, and a repository that came
// as an archive can name anything there. So of what the repository itself says only git's own
// monitor is taken. What the user has for all repositories stays.
func Monitor(ctx context.Context, dir string) []string {
	key, err := filepath.Abs(dir) // as the directory that heka runs in can change
	if err != nil {
		key = dir
	}
	if args, ok := monitors.Load(key); ok {
		return args.([]string)
	}
	args, err := monitor(ctx, dir)
	if err != nil {
		return []string{"-c", "core.fsmonitor=false"} // git is too old to say, or there was no time
	}
	monitors.Store(key, args)
	return args
}

func monitor(ctx context.Context, dir string) ([]string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "config", "--show-scope", "-z", "--get-all", "core.fsmonitor").Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return nil, nil // nothing is said of it
	}
	if err != nil {
		return nil, err
	}
	said := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if len(said) < 2 {
		return nil, nil
	}
	scope, value := said[len(said)-2], said[len(said)-1] // the last one counts
	if scope != "local" && scope != "worktree" {
		return nil, nil
	}
	switch strings.ToLower(value) {
	case "true", "yes", "on", "1":
		return []string{"-c", "core.fsmonitor=true"}, nil
	}
	return []string{"-c", "core.fsmonitor=false"}, nil
}
