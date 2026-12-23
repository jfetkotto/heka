package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// guard is what keeps a git that only looks at something from running what the repository
// itself names. That can have come as an archive, and with it settings that nobody has seen.
type guard struct {
	args []string // to go before the command
	env  []string
	// blocked are the filters that the repository has a say in, and that do not run.
	blocked map[string]bool
	trusted bool
	err     error // why there can be no such git
}

var (
	guards sync.Map // the results of guardOf, by directory

	trustedMu sync.Mutex
	trusted   []string
)

// Trust has repositories do all that their own settings say. Each path stands for all that is
// in it, and can begin with ~. With an error it stays as it was.
func Trust(paths []string) error {
	var all []string
	var errs []error
	for _, p := range paths {
		if rest, ok := strings.CutPrefix(p, "~"); ok && (rest == "" || rest[0] == '/') {
			home, err := os.UserHomeDir()
			if err != nil {
				errs = append(errs, err)
				continue
			}
			p = filepath.Join(home, rest)
		}
		if !filepath.IsAbs(p) {
			errs = append(errs, fmt.Errorf("trusted-repositories: %q does not begin with / or ~", p))
			continue
		}
		if real, err := filepath.EvalSymlinks(p); err == nil {
			p = real
		}
		all = append(all, filepath.Clean(p))
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	trustedMu.Lock()
	trusted = all
	trustedMu.Unlock()
	guards.Clear()
	return nil
}

func isTrusted(dir string) bool {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	trustedMu.Lock()
	defer trustedMu.Unlock()
	return slices.ContainsFunc(trusted, func(p string) bool {
		return dir == p || strings.HasPrefix(dir, strings.TrimSuffix(p, "/")+"/")
	})
}

// Looking returns the command for a git that only looks at something in a directory.
func Looking(ctx context.Context, dir string, args ...string) *exec.Cmd {
	g := guardOf(ctx, dir)
	cmd := exec.CommandContext(ctx, "git", slices.Concat([]string{"-C", dir}, g.args, args)...)
	cmd.Env = append(os.Environ(), g.env...)
	cmd.Err = errors.Join(cmd.Err, g.err)
	return cmd
}

func guardOf(ctx context.Context, dir string) *guard {
	key, err := filepath.Abs(dir) // as the directory that heka runs in can change
	if err != nil {
		key = dir
	}
	if g, ok := guards.Load(key); ok {
		return g.(*guard)
	}
	if isTrusted(key) {
		g := &guard{trusted: true}
		guards.Store(key, g)
		return g
	}
	said, err := settings(ctx, dir)
	if err != nil {
		return &guard{err: fmt.Errorf("the settings of the repository cannot be read: %w", err)}
	}
	g := guardAgainst(said)
	// Without any of its own it is no repository, but it can become one.
	if slices.ContainsFunc(said, func(s setting) bool { return s.own }) {
		guards.Store(key, g)
	}
	return g
}

// setting is one that git has. own is set if the repository says it.
type setting struct {
	key, value string
	own        bool
}

// settings returns those that can have git run something, the ones that count last. Each
// repository has one of the first kind.
func settings(ctx context.Context, dir string) ([]setting, error) {
	const which = `^(core\.(repositoryformatversion|fsmonitor|sshcommand|gitproxy|askpass|alternaterefscommand)|filter\..*|hook\..*` +
		`|remote\..*\.(uploadpack|vcs)|credential\..*|protocol\..*|gc\.recentobjectshook` +
		`|lfs\.(extension\..*|customtransfer\..*|(.*\.)?standalonetransferagent))$`
	config := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", slices.Concat([]string{"-C", dir, "config"}, args, []string{"-z", "--get-regexp", which})...)
		out, err := cmd.Output()
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return "", nil // there are none
		}
		if errors.Is(err, exec.ErrNotFound) {
			err = errors.New("git is not installed")
		}
		return string(out), err
	}
	out, err := config("--show-scope")
	scopes := err == nil
	var exit *exec.ExitError
	if errors.As(err, &exit) && ctx.Err() == nil {
		// Git before 2.26 does not know of scopes. What the user has for all is not known then.
		out, err = config("--local", "--includes")
		if errors.As(err, &exit) {
			return nil, nil // there is no repository here
		}
	}
	if err != nil {
		return nil, err
	}
	var all []setting
	parts := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	for len(parts) > 0 && parts[0] != "" {
		s := setting{own: true}
		if scopes {
			if len(parts) < 2 {
				break
			}
			s.own = parts[0] == "local" || parts[0] == "worktree"
			parts = parts[1:]
		}
		value := false
		if s.key, s.value, value = strings.Cut(parts[0], "\n"); !value {
			s.value = "true"
		}
		all, parts = append(all, s), parts[1:]
	}
	return all, nil
}

// always is what no repository has a say in that is not trusted.
var always = []string{
	// Hooks do not only run when something is done: git also writes down when it looked at which
	// file, and gets what is missing.
	"-c", "core.hooksPath=/dev/null",
	// Files in a clone can be laid out as another repository, with settings and hooks.
	"-c", "safe.bareRepository=explicit",
	// Or git runs another one in a submodule, which has settings of its own.
	"-c", "diff.submodule=short",
}

// guardAgainst returns what is to be put in place of what a repository says: what the user has
// for all of them, or else nothing.
func guardAgainst(all []setting) *guard {
	g := &guard{args: slices.Clone(always), blocked: map[string]bool{}}
	now, users := map[string]string{}, map[string]string{}
	var own []string
	for _, s := range all {
		now[s.key] = s.value
		if !s.own {
			users[s.key] = s.value
		} else if !slices.Contains(own, s.key) {
			own = append(own, s.key)
		}
	}
	set := func(key, value string) { g.args = append(g.args, "-c", key+"="+value) }
	for _, key := range own {
		section, _, _ := strings.Cut(key, ".")
		switch {
		case key == "core.repositoryformatversion":
		case now[key] == users[key] && (section == "filter" || key == "core.fsmonitor"): // the last one counts
		case key == "core.fsmonitor":
			switch strings.ToLower(now[key]) {
			case "true", "yes", "on", "1": // git's own, which is no command
				set(key, "true")
			default:
				set(key, "false")
			}
		case section == "filter":
			dot := strings.LastIndexByte(key, '.')
			name := key[min(len("filter."), dot):dot]
			if name == "" || strings.Contains(name, "=") {
				g.err = fmt.Errorf("the repository names a filter %q, which cannot be kept from running: %w", name, errNotTrusted)
				continue
			}
			switch key[dot+1:] {
			case "clean", "smudge", "process":
				g.blocked[name] = true
				set(key, users[key])
			case "required":
				// Or git would refuse the file, as nothing is run.
				if value, ok := users[key]; ok {
					set(key, value)
				} else {
					set(key, "false")
				}
			}
		case section == "hook":
			// These run wherever core.hooksPath is.
			name := key[len("hook."):max(strings.LastIndexByte(key, '.'), len("hook."))]
			if strings.Contains(name, "=") {
				g.err = fmt.Errorf("the repository names a hook %q, which cannot be kept from running: %w", name, errNotTrusted)
			} else if off := "hook." + name + ".enabled"; name != "" && !slices.Contains(g.args, off+"=false") {
				set(off, "false")
			}
		default:
			// In a clone without all objects git gets those that are missing by such a command. Of
			// most there can be more than one, and then each has its turn.
			if slices.ContainsFunc(all, func(s setting) bool {
				return s.own && s.key == key && !slices.Contains(all, setting{key: key, value: s.value})
			}) {
				g.env = noFetch
			}
		}
	}
	if g.env != nil {
		// git-lfs gets what is missing by itself, and asks the same settings how to, and some of
		// its own.
		g.blocked["lfs"] = true
		for _, name := range []string{"clean", "smudge", "process"} {
			set("filter.lfs."+name, "")
		}
		set("filter.lfs.required", "false")
	}
	return g
}

// noFetch keeps git from getting anything from elsewhere. Git before 2.45 does not know of the
// first, and tries to, but finds that no way to do so is allowed.
var noFetch = []string{"GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL="}

var errNotTrusted = errors.New("add it to trusted-repositories in config.toml if you trust it")

// submodules returns what git is to be told to leave them alone, for commands that would look
// at what is in them: they have settings of their own.
func submodules(ctx context.Context, dir string) []string {
	if guardOf(ctx, dir).trusted {
		return nil
	}
	return []string{"--ignore-submodules=dirty"}
}

// filtered returns an error if one of some files is to go through a filter that is blocked.
// The index would then have it as no one else expects it.
func (r *Repo) filtered(ctx context.Context, paths ...string) error {
	g := guardOf(ctx, r.Root)
	if len(g.blocked) == 0 || len(paths) == 0 {
		return nil
	}
	out, err := run(ctx, r.Root, strings.Join(paths, "\x00")+"\x00", "check-attr", "-z", "--stdin", "filter")
	if err != nil {
		return err
	}
	for p := strings.Split(out, "\x00"); len(p) >= 3; p = p[3:] {
		if g.blocked[p[2]] {
			return fmt.Errorf("%s needs the filter %q, which the repository has a say in: %w", p[0], p[2], errNotTrusted)
		}
	}
	return nil
}
