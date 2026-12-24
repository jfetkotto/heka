package config

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/jfetkotto/heka/internal/syntax"
)

// languagesFile is what heka setup writes, which only has examples.
//
//go:embed languages.toml
var languagesFile []byte

//go:embed servers.toml
var serversFile []byte

// Languages is what languages.toml can have in it.
type Languages struct {
	Server   map[string]Server   `toml:"server"`
	Language map[string]Language `toml:"language"`
}

// Language is what to do with the files of a language.
type Language struct {
	FormatOnSave    bool     `toml:"format-on-save"`
	OrganiseImports bool     `toml:"organise-imports"`
	FormatOnType    bool     `toml:"format-on-type"`
	Formatter       []string `toml:"formatter"`
}

// Server is a language server.
type Server struct {
	Enable    bool           `toml:"enable"`
	Command   []string       `toml:"command"`
	Languages []string       `toml:"languages"`
	Roots     []string       `toml:"roots"`
	Settings  map[string]any `toml:"settings"`
	// Known is set for one that is only there as heka knows it, so that the user may never
	// have heard of it.
	Known bool `toml:"-"`
}

// DefaultLanguages returns the settings there are without a file.
func DefaultLanguages() Languages {
	var l Languages
	if err := decode(serversFile, &l); err != nil {
		panic(err) // it comes with heka
	}
	for name, s := range l.Server {
		s.Known = true
		l.Server[name] = s
	}
	return l
}

// LoadLanguages reads languages.toml in a directory. What it says of a server
// that heka knows is on top of the defaults. As with Load, the settings can be
// used also with an error.
func LoadLanguages(dir string) (Languages, error) {
	data, err := os.ReadFile(filepath.Join(dir, "languages.toml"))
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultLanguages(), nil
	}
	if err != nil {
		return DefaultLanguages(), err
	}
	l, err := parseLanguages(data)
	if err != nil {
		return DefaultLanguages(), fmt.Errorf("languages.toml:%w", err)
	}
	return l, nil
}

func parseLanguages(data []byte) (Languages, error) {
	l := Languages{}
	if err := decode(data, &l); err != nil {
		return l, err
	}
	// Again, now to see what is not given: a new server is there to be used, and
	// one that heka knows has the rest of its settings already.
	all := DefaultLanguages()
	for name := range l.Server {
		if _, ok := all.Server[name]; !ok {
			all.Server[name] = Server{Enable: true}
		}
	}
	for name := range l.Language {
		if known := syntax.Lookup(name); known != nil {
			all.Language[name] = all.Language[known.Name]
		}
	}
	if err := decode(data, &all); err != nil {
		return all, err
	}
	for name := range l.Server {
		s := all.Server[name]
		s.Known = false
		all.Server[name] = s
	}
	if err := all.check(); err != nil {
		return all, err
	}
	return all, all.byName(l)
}

// byName has the languages that a file has settings for go by the name that heka has for them,
// as they can have others. Settings for the same one in two places are a mistake, as only those
// in one of them would count.
func (l Languages) byName(given Languages) error {
	as := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(given.Language)) {
		known := syntax.Lookup(name).Name
		if other, ok := as[known]; ok {
			return fmt.Errorf(" language.%s and language.%s are the same language", other, name)
		}
		as[known] = name
		if name != known {
			l.Language[known] = l.Language[name]
			delete(l.Language, name)
		}
	}
	return nil
}

// check finds what is wrong with values that have the right type.
func (l Languages) check() error {
	for _, name := range slices.Sorted(maps.Keys(l.Language)) {
		if syntax.Lookup(name) == nil {
			return fmt.Errorf(" language.%s: there is no such language", name)
		}
		if f := l.Language[name].Formatter; len(f) > 0 && f[0] == "" {
			return fmt.Errorf(" language.%s.formatter has no program", name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(l.Server)) {
		s := l.Server[name]
		if len(s.Command) == 0 || s.Command[0] == "" {
			return fmt.Errorf(" server.%s has no command", name)
		}
		if len(s.Languages) == 0 {
			return fmt.Errorf(" server.%s has no languages", name)
		}
		for _, lang := range s.Languages {
			if syntax.Lookup(lang) == nil {
				return fmt.Errorf(" server.%s: there is no language %q", name, lang)
			}
		}
	}
	return nil
}
