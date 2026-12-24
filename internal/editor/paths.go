package editor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// variable is an environment variable in a path, as a shell has it. With a \
// before it the $ is only that.
var variable = regexp.MustCompile(`\\\$|\$[A-Za-z_][A-Za-z0-9_]*|\$\{[A-Za-z_][A-Za-z0-9_]*\}`)

// expandPath returns the path that was meant by one that was typed, with ~ and
// environment variables. One that is not set is an error: without it the path
// would be quite another.
func expandPath(path string) (string, error) {
	home := ""
	if atHome(path) {
		dir, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		home, path = dir, path[1:]
	}
	var err error
	path = variable.ReplaceAllStringFunc(path, func(v string) string {
		if v == `\$` {
			return "$"
		}
		name := strings.Trim(v, "${}")
		value, ok := os.LookupEnv(name)
		if !ok {
			err = errors.Join(err, fmt.Errorf("$%s is not set", name))
		}
		return value
	})
	if err != nil {
		return "", err
	}
	return home + path, nil
}

// atHome tells whether a path that was typed begins at the home directory.
func atHome(path string) bool { return path == "~" || strings.HasPrefix(path, "~/") }

// unfinished is a variable at the end of what is typed, with what is before
// it.
var unfinished = regexp.MustCompile(`^(|.*[^\\])(\$\{?)([A-Za-z_][A-Za-z0-9_]*)?$`)

// pathCompleter returns a function that gives what a path that is being typed
// could go on as, to replace it from an offset on. Directories end in a /.
// What was typed before that stays as it is: $A/b does not become the path
// that it stands for.
func pathCompleter() func(path string) (from int, items []string) {
	// The same directory is asked for at every key.
	var listed string
	var names []string
	return func(path string) (int, []string) {
		if path == "~" {
			return 0, []string{"~/"}
		}
		if m := unfinished.FindStringSubmatch(path); m != nil {
			return len(m[1]), variables(m[2], m[3])
		}
		from := strings.LastIndexByte(path, '/') + 1
		dir, err := expandPath(path[:from])
		if err != nil {
			return 0, nil
		}
		if dir == "" {
			dir = "."
		}
		if dir != listed {
			listed, names = dir, nil
			found, _ := list(dir) // there is nothing to go on with if it fails
			for _, n := range found {
				names = append(names, strings.ReplaceAll(n, "$", `\$`)) // as one would type it
			}
		}
		part := path[from:]
		shown := names
		if !strings.HasPrefix(part, ".") {
			shown = slices.DeleteFunc(slices.Clone(names), func(n string) bool { return strings.HasPrefix(n, ".") })
		}
		return from, matching(shown, part)
	}
}

// list returns what is in a directory. Directories end in a /.
func list(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	var names []string
	for _, f := range entries {
		name := f.Name()
		if f.IsDir() || f.Type()&fs.ModeSymlink != 0 && isDir(filepath.Join(dir, f.Name())) {
			name += "/"
		}
		names = append(names, name)
	}
	return names, err
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// variables returns the environment variables that start with part, after the
// $ or ${ that was typed.
func variables(open, part string) []string {
	var out []string
	for _, v := range os.Environ() {
		name, value, _ := strings.Cut(v, "=")
		item := open + name
		if len(open) > 1 {
			item += "}"
		}
		if variable.FindString(item) != item || !strings.HasPrefix(strings.ToLower(name), strings.ToLower(part)) {
			continue
		}
		if filepath.IsAbs(value) && isDir(value) {
			item += "/"
		}
		out = append(out, item)
	}
	slices.Sort(out)
	return out
}
