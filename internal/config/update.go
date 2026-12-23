package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Updated is what Update did, and what it found.
type Updated struct {
	Path    string
	Created bool     // there was no file, and now there is one with everything
	Added   []string // the settings that were missing, such as editor.auto-pairs
	// NotAdded are those that are missing from a table that is not written as
	// [table], where there is no place to add them.
	NotAdded []string
	// Unknown are the settings that heka does not have, or no longer has.
	Unknown []Unknown
	// Invalid is what is wrong with the value of a setting, or nil.
	Invalid error
}

// Unknown is a setting that there is none of.
type Unknown struct {
	Line int
	Name string
}

var (
	// header is the line that a table starts with.
	header = regexp.MustCompile(`^[ \t]*\[[ \t]*([A-Za-z0-9_.-]+)[ \t]*\][ \t]*(#.*)?$`)
	setter = regexp.MustCompile(`^([A-Za-z-]+) = `)
)

// entry is a setting in the default file, with the comment above it.
type entry struct {
	name  string
	lines []string
}

// table is a table in the default file. The one at the top has no name.
type table struct {
	name    string
	lines   []string // the header, with the comment above it
	entries []entry
}

// Update adds the settings that one of Files in dir does not have, with their
// defaults and comments. All that is in the file stays as it is, also what
// heka does not know. If there is an error the file was not changed.
func Update(dir, file string) (Updated, error) { return inspect(dir, file, true) }

// Check returns what Update would do, and changes nothing. Created is set if there is no
// such file.
func Check(dir, file string) (Updated, error) { return inspect(dir, file, false) }

func inspect(dir, file string, write bool) (Updated, error) {
	u := Updated{Path: filepath.Join(dir, file)}
	data, err := os.ReadFile(u.Path)
	if errors.Is(err, fs.ErrNotExist) && !write {
		u.Created = true
		return u, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		u.Created = true
		_, err := Setup(dir, file)
		return u, err
	}
	if err != nil {
		return u, err
	}
	was, err := values(data)
	if err != nil {
		return u, fmt.Errorf("%s:%w", file, err)
	}

	text := string(data)
	for _, t := range tablesOf(defaults(file)) {
		has, isThere := was, true
		if t.name != "" {
			has, isThere = find(was, t.name)
		}
		var missing []entry
		for _, e := range t.entries {
			if _, ok := has[e.name]; !ok {
				missing = append(missing, e)
			}
		}
		if len(missing) == 0 {
			continue
		}
		added, ok := t.addTo(text, missing, isThere)
		if ok {
			// The lines are not all there is to TOML, so see what came of it.
			now, err := values([]byte(added))
			ok = err == nil && keeps(now, was)
			for _, e := range missing {
				in := now
				if t.name != "" {
					in, _ = find(now, t.name)
				}
				_, there := in[e.name]
				ok = ok && there
			}
		}
		for _, e := range missing {
			name := strings.TrimPrefix(t.name+"."+e.name, ".")
			if ok {
				u.Added = append(u.Added, name)
			} else {
				u.NotAdded = append(u.NotAdded, name)
			}
		}
		if ok {
			text = added
		}
	}
	if len(u.Added) > 0 && write {
		// Not by renaming a new file, which would replace a link to one elsewhere.
		if err := replace(u.Path, text); err != nil {
			return u, err
		}
	}
	if !write {
		text = string(data) // as what is wrong is told by its line
	}
	u.look(file, []byte(text))
	return u, nil
}

// look finds what is out of date or wrong in the file.
func (u *Updated) look(file string, data []byte) {
	c, l := Default(), Languages{}
	var into any = &c
	if file == "languages.toml" {
		into = &l
	}
	d := toml.NewDecoder(strings.NewReader(string(data)))
	d.DisallowUnknownFields()
	err := d.Decode(into)
	var unknown *toml.StrictMissingError
	if errors.As(err, &unknown) {
		for _, e := range unknown.Errors {
			line, _ := e.Position()
			u.Unknown = append(u.Unknown, Unknown{line, strings.Join(e.Key(), ".")})
		}
		err = nil // the rest can still be used to see whether its values are right
	}
	if err != nil {
		u.Invalid = decode(data, into)
		return
	}
	if file == "languages.toml" {
		if len(u.Unknown) == 0 {
			_, u.Invalid = parseLanguages(data)
		}
		return
	}
	if err = checkNames(data, into); err == nil {
		err = c.Editor.check()
	}
	if err != nil {
		u.Invalid = fmt.Errorf(" %w", err)
	}
}

// values returns what is in the file, whether there are such settings or not.
func values(data []byte) (map[string]any, error) {
	out := map[string]any{}
	err := toml.Unmarshal(data, &out)
	var bad *toml.DecodeError
	if errors.As(err, &bad) {
		line, _ := bad.Position()
		return nil, fmt.Errorf("%d: %s", line, strings.TrimPrefix(bad.Error(), "toml: "))
	}
	return out, err
}

// find returns the table with a name such as editor.rulers.
func find(in map[string]any, name string) (map[string]any, bool) {
	for part := range strings.SplitSeq(name, ".") {
		next, ok := in[part].(map[string]any)
		if !ok {
			return nil, false
		}
		in = next
	}
	return in, true
}

// keeps reports whether now has everything that was has, with the same values.
func keeps(now, was map[string]any) bool {
	for k, v := range was {
		if in, ok := v.(map[string]any); ok {
			if n, ok := now[k].(map[string]any); !ok || !keeps(n, in) {
				return false
			}
		} else if !reflect.DeepEqual(now[k], v) {
			return false
		}
	}
	return true
}

// tablesOf returns what is in a default file.
func tablesOf(data []byte) []table {
	out := []table{{}}
	var above []string // the comment so far
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		t := &out[len(out)-1]
		if m := header.FindStringSubmatch(line); m != nil {
			out = append(out, table{name: m[1], lines: append(above, line)})
			above = nil
		} else if m := setter.FindStringSubmatch(line); m != nil {
			t.entries = append(t.entries, entry{m[1], append(above, line)})
			above = nil
		} else if line == "" {
			above = nil // what it was about is the whole file
		} else {
			above = append(above, line)
		}
	}
	return out
}

// addTo returns the text of a file with settings added to a table. isThere says
// whether the file has that. ok is false if there is no place for them.
func (t table) addTo(text string, missing []entry, isThere bool) (out string, ok bool) {
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	var lines []string
	if text != "" {
		lines = strings.Split(strings.ReplaceAll(strings.TrimSuffix(strings.TrimSuffix(text, "\n"), "\r"), "\r\n", "\n"), "\n")
	}
	join := func() string { return strings.Join(lines, eol) + eol }

	var add []string
	for i, e := range missing {
		// A setting with a comment stands apart from the one above it.
		if len(e.lines) > 1 && i > 0 {
			add = append(add, "")
		}
		add = append(add, e.lines...)
	}

	// The table goes from its header up to the next one.
	name := func(line string) (string, bool) {
		m := header.FindStringSubmatch(line)
		if m == nil {
			return "", false
		}
		return m[1], true
	}
	from := 0
	if t.name != "" {
		from = 1 + slices.IndexFunc(lines, func(l string) bool { n, ok := name(l); return ok && n == t.name })
		if from == 0 {
			if isThere && !hasSubtable(lines, t.name) {
				return "", false // it is written in some other way
			}
			if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
				lines = append(lines, "")
			}
			lines = append(append(lines, t.lines...), add...)
			return join(), true
		}
	}
	to := len(lines)
	if i := slices.IndexFunc(lines[from:], func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "[") && isHeader(l) }); i >= 0 {
		to = from + i
	}
	// A comment at the end is about the next table, or what was turned off.
	for to > from && (strings.TrimSpace(lines[to-1]) == "" || strings.HasPrefix(strings.TrimSpace(lines[to-1]), "#")) {
		to--
	}
	if to > from && strings.Contains(add[0], "#") {
		add = append([]string{""}, add...)
	}
	if to < len(lines) && strings.TrimSpace(lines[to]) != "" {
		add = append(add, "")
	}
	lines = slices.Insert(lines, to, add...)
	return join(), true
}

// isHeader reports whether a line that starts with a bracket can be the start
// of a table, and not part of a value that goes over several lines.
func isHeader(line string) bool {
	s := strings.TrimSpace(line)
	if i := strings.IndexByte(s, '#'); i > 0 {
		s = strings.TrimSpace(s[:i])
	}
	return strings.HasSuffix(s, "]")
}

// hasSubtable reports whether a table is there only as a part of the names of
// others, as editor is in [editor.rulers].
func hasSubtable(lines []string, name string) bool {
	return slices.ContainsFunc(lines, func(l string) bool {
		m := header.FindStringSubmatch(l)
		return m != nil && strings.HasPrefix(m[1], name+".")
	})
}
