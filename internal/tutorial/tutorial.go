// Package tutorial has the files that heka is learnt with.
package tutorial

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/state"
)

//go:embed files
var files embed.FS

// names has the files by the names that they get. A Go file among ours would be built
// with heka.
var names = []struct{ name, from string }{
	{"tutorial.md", "tutorial.md"}, {"shopping.txt", "shopping.txt"}, {"shapes.go", "shapes.go.txt"}, {"omens.txt", "omens.txt"},
}

// Text returns the lessons.
func Text() string {
	b, err := files.ReadFile("files/tutorial.md")
	if err != nil {
		panic(err) // it comes with heka
	}
	return string(b)
}

// Dir returns the directory for the files. They stay there, for the user to go on later.
func Dir() (string, error) {
	dir, err := state.DefaultDir()
	return filepath.Join(dir, "tutorial"), err
}

// Write puts the files in dir that are not there, and returns the path of the lessons.
// With restart it has them all as they were at the beginning. Nothing is said if there is
// no git, as only one lesson needs that.
func Write(dir string, restart bool) (string, error) {
	path := filepath.Join(dir, names[0].name)
	if restart {
		// Only what this has made: the repository and the files, not what else is there.
		if _, err := os.Lstat(path); err == nil {
			if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
				return "", err
			}
		}
		for _, f := range names {
			if err := os.Remove(filepath.Join(dir, f.name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return "", err
			}
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for _, f := range names {
		data, err := files.ReadFile("files/" + f.from)
		if err != nil {
			return "", err
		}
		if err := writeNew(filepath.Join(dir, f.name), data); err != nil {
			return "", err
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, ".git")); errors.Is(err, fs.ErrNotExist) {
		if err := repository(dir); err != nil && !errors.Is(err, errNoGit) {
			return "", fmt.Errorf("the repository of the tutorial: %w", err)
		}
	}
	return path, nil
}

// writeNew writes a file unless there is one.
func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

var errNoGit = errors.New("there is no git")

// repository makes dir a git repository with everything in one commit. The settings of the
// user are for real work: they can ask for a signature, ignore all text files, or have hooks that
// take offence.
func repository(dir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// That of a Mac can be there only to say what to install.
	if err := exec.CommandContext(ctx, "git", "version").Run(); err != nil {
		return errNoGit
	}
	for _, args := range [][]string{
		{"init", "-q", "--template="},
		{"symbolic-ref", "HEAD", "refs/heads/main"},
		{"config", "user.name", "You"},
		{"config", "user.email", "you@example.com"},
		{"config", "commit.gpgsign", "false"},
		{"config", "core.hooksPath", ".git/hooks"},
		{"config", "core.autocrlf", "false"},
		{"config", "core.excludesFile", os.DevNull},
		{"config", "core.attributesFile", os.DevNull},
		{"add", "tutorial.md", "shopping.txt", "shapes.go", "omens.txt"},
		{"commit", "-q", "-m", "Begin the tutorial"},
	} {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		// A repository that heka was started for, as by a hook, is not this one.
		cmd.Env = slices.DeleteFunc(os.Environ(), func(s string) bool {
			return strings.HasPrefix(s, "GIT_") && !strings.HasPrefix(s, "GIT_CONFIG")
		})
		if out, err := cmd.CombinedOutput(); err != nil {
			_ = os.RemoveAll(filepath.Join(dir, ".git")) // half of one is worse than none
			return fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}
