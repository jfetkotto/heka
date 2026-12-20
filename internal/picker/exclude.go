package picker

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jfetkotto/heka/internal/glob"
)

// Exclude is what to leave out of a project, though git knows of it. It is written as in
// .gitignore: a pattern with a / before its end is for a path from the top of the project,
// and any other for a name anywhere. With a / at its end it is for directories only.
type Exclude struct{ rules []rule }

type rule struct {
	pattern         string
	re              *regexp.Regexp
	anchored, isDir bool
}

// NewExclude reads patterns.
func NewExclude(patterns []string) (Exclude, error) {
	var x Exclude
	for _, p := range patterns {
		r := rule{pattern: p}
		rest, isDir := strings.CutSuffix(p, "/")
		r.isDir, r.anchored = isDir, strings.Contains(rest, "/")
		rest = strings.TrimPrefix(rest, "/")
		if rest == "" || path.Clean(rest) != rest || rest == "." || strings.HasPrefix(rest, "..") {
			return Exclude{}, fmt.Errorf("%q is not the name of anything in a project", p)
		}
		if strings.HasPrefix(rest, "!") {
			return Exclude{}, fmt.Errorf("%q: there is no ! here to have something after all", p)
		}
		var err error
		if r.re, err = glob.Compile(rest, false); err != nil {
			return Exclude{}, fmt.Errorf("%q: %w", p, err)
		}
		x.rules = append(x.rules, r)
	}
	return x, nil
}

// matcher returns a function that says whether to leave out a path, which is from base,
// itself a path from the top of the project. That base is in something left out does not
// count, as whoever looks there wants to see it. Only one goroutine can use the function.
func (x Exclude) matcher(base string) func(p string, isDir bool) bool {
	if len(x.rules) == 0 {
		return func(string, bool) bool { return false }
	}
	known := map[string]bool{} // there are many files for each directory
	var out func(string, bool) bool
	out = func(p string, isDir bool) bool {
		if isDir {
			if is, ok := known[p]; ok {
				return is
			}
		}
		is := false
		if dir := path.Dir(p); dir != "." && out(dir, true) {
			is = true
		} else {
			full, name := path.Join(base, p), path.Base(p)
			for _, r := range x.rules {
				if r.isDir && !isDir {
					continue
				}
				if is = r.anchored && r.re.MatchString(full) || !r.anchored && r.re.MatchString(name); is {
					break
				}
			}
		}
		if isDir {
			known[p] = is
		}
		return is
	}
	return func(p string, isDir bool) bool { return out(filepath.ToSlash(p), isDir) }
}

// ripgrep returns arguments for rg to not even look at what is left out. Patterns that it
// may read in another way are not among them: what it finds is looked at again anyway.
func (x Exclude) ripgrep() []string {
	var args []string
	for _, r := range x.rules {
		if !strings.ContainsAny(r.pattern, `[]{}\ `) {
			args = append(args, "--glob=!"+r.pattern)
		}
	}
	return args
}
