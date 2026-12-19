package snippet

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Entry is a snippet of the user's.
type Entry struct {
	Prefix string // what it is typed as
	Body   string
	Doc    string
	// Language is the name of the language it is for, or "" for any.
	Language string
}

// Load reads the snippets in a directory, in the format of VS Code. A file such
// as verilog.json has those for one language, and one that ends in
// .code-snippets says it for each of them. Those that can be read are returned
// with an error too.
func Load(dir string) ([]Entry, error) {
	files, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entry
	var errs []error
	for _, f := range files {
		ext := filepath.Ext(f.Name())
		if f.IsDir() || ext != ".json" && ext != ".code-snippets" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err == nil {
			language := ""
			if ext == ".json" {
				language = strings.TrimSuffix(f.Name(), ext)
			}
			var entries []Entry
			entries, err = parseFile(data, language)
			out = append(out, entries...)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("snippets/%s: %w", f.Name(), err))
		}
	}
	return out, errors.Join(errs...)
}

// lines is text that can be given as a list too.
type lines []string

func (l *lines) UnmarshalJSON(data []byte) error {
	var one string
	if json.Unmarshal(data, &one) == nil {
		*l = lines{one}
		return nil
	}
	return json.Unmarshal(data, (*[]string)(l))
}

func parseFile(data []byte, language string) ([]Entry, error) {
	var file map[string]struct {
		Prefix      lines  `json:"prefix"`
		Body        lines  `json:"body"`
		Description lines  `json:"description"`
		Scope       string `json:"scope"`
	}
	if err := json.Unmarshal(withoutComments(data), &file); err != nil {
		return nil, err
	}
	var out []Entry
	for name, s := range file {
		scopes := []string{language}
		if s.Scope != "" && language == "" {
			scopes = strings.FieldsFunc(s.Scope, func(c rune) bool { return c == ',' || c == ' ' })
		}
		doc := strings.Join(s.Description, "\n")
		if doc == "" {
			doc = name
		}
		for _, prefix := range s.Prefix {
			for _, scope := range scopes {
				out = append(out, Entry{prefix, strings.Join(s.Body, "\n"), doc, scope})
			}
		}
	}
	slices.SortFunc(out, func(a, b Entry) int {
		return strings.Compare(a.Prefix+"\x00"+a.Doc+"\x00"+a.Language, b.Prefix+"\x00"+b.Doc+"\x00"+b.Language)
	})
	return out, nil
}

// withoutComments blanks out comments and commas before a closing bracket, which
// VS Code allows in its files and JSON does not.
func withoutComments(data []byte) []byte {
	out := slices.Clone(data)
	comma := -1 // the last, if nothing has come after it
	for i := 0; i < len(out); i++ {
		blank := func(end int) {
			for ; i < end; i++ {
				if out[i] != '\n' {
					out[i] = ' '
				}
			}
			i--
		}
		rest := string(out[i:min(i+2, len(out))])
		switch c := out[i]; {
		case c == '"':
			for i++; i < len(out) && out[i] != '"'; i++ {
				if out[i] == '\\' {
					i++
				}
			}
			comma = -1
		case rest == "//":
			end := i + 2
			for end < len(out) && out[end] != '\n' {
				end++
			}
			blank(end)
		case rest == "/*":
			end := len(out)
			if n := strings.Index(string(out[i+2:]), "*/"); n >= 0 {
				end = i + 2 + n + 2
			}
			blank(end)
		case c == ',':
			comma = i
		case (c == '}' || c == ']') && comma >= 0:
			out[comma], comma = ' ', -1
		case c != ' ' && c != '\t' && c != '\n' && c != '\r':
			comma = -1
		}
	}
	return out
}
