// Package syntax knows the structure of source code. It is the only package
// that knows about gotreesitter.
package syntax

import (
	"embed"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/bash"
	golang "github.com/odvcencio/gotreesitter/grammars/go"
	"github.com/odvcencio/gotreesitter/grammars/json"
	"github.com/odvcencio/gotreesitter/grammars/markdown"
	"github.com/odvcencio/gotreesitter/grammars/markdown_inline"
	"github.com/odvcencio/gotreesitter/grammars/tcl"
	"github.com/odvcencio/gotreesitter/grammars/toml"
	"github.com/odvcencio/gotreesitter/grammars/yaml"
)

// Language is a language that can be parsed.
type Language struct {
	Name string

	names   []string // other names, as in Markdown code blocks
	files   []string // patterns for the names of files, without directory
	shebang string   // what starts the names of its interpreters
	load    func() (*ts.Language, error)
	// reuses is set if an edit is parsed quickly because what did not change
	// is taken from the old tree. gotreesitter only does so with grammars it
	// has been tested with.
	reuses bool

	once    sync.Once
	grammar *grammar // nil if it does not load
}

// grammar is the part of a language that takes time to load.
type grammar struct {
	lang       *ts.Language
	highlights *ts.Query
	injections *ts.Query // or nil
	objects    *ts.Query // or nil
}

//go:embed queries
var queries embed.FS

//go:embed systemverilog/systemverilog.bin
var systemVerilogTables []byte

func packaged(f func() *ts.Language) func() (*ts.Language, error) {
	return func() (*ts.Language, error) { return f(), nil }
}

var languages = []*Language{
	{Name: "go", names: []string{"golang"}, files: []string{"*.go"}, load: packaged(golang.Language), reuses: true},
	{Name: "systemverilog", names: []string{"sv", "verilog"}, files: []string{"*.sv", "*.svh", "*.v", "*.vh", "*.svi", "*.sva", "*.vp", "*.svp"},
		load: func() (*ts.Language, error) { return ts.LoadLanguage(systemVerilogTables) }},
	{Name: "toml", files: []string{"*.toml", "Cargo.lock"}, load: packaged(toml.Language), reuses: true},
	{Name: "yaml", names: []string{"yml"}, files: []string{"*.yaml", "*.yml", "*.core", ".clang-format"}, load: packaged(yaml.Language), reuses: true},
	{Name: "markdown", names: []string{"md"}, files: []string{"*.md", "*.markdown"}, load: packaged(markdown.Language), reuses: true},
	{Name: "markdown.inline", load: packaged(markdown_inline.Language), reuses: true},
	{Name: "json", names: []string{"jsonc"}, files: []string{"*.json", "*.jsonc", "*.hjson", "flake.lock"}, load: packaged(json.Language), reuses: true},
	{Name: "tcl", files: []string{"*.tcl", "*.sdc", "*.xdc", "*.upf", "*.do", "*.tm"}, shebang: "tclsh", load: packaged(tcl.Language), reuses: true},
	{Name: "bash", names: []string{"sh", "shell", "zsh"}, files: []string{"*.sh", "*.bash", "*.zsh", "*.ksh", ".bashrc", ".bash_*", ".profile", ".zshrc", ".zshenv", ".envrc", "PKGBUILD"},
		shebang: "sh bash dash ksh zsh", load: packaged(bash.Language), reuses: true},
}

// Lookup returns the language with a name, or nil.
func Lookup(name string) *Language {
	name = strings.ToLower(name)
	for _, l := range languages {
		if l.Name == name || slices.Contains(l.names, name) {
			return l
		}
	}
	return nil
}

// Detect returns the language of a file by its name, or else by its first
// line, or nil.
func Detect(file, firstLine string) *Language {
	base := path.Base(file)
	for _, l := range languages {
		for _, p := range l.files {
			if ok, _ := path.Match(p, base); ok {
				return l
			}
		}
	}
	line, ok := strings.CutPrefix(firstLine, "#!")
	if !ok {
		return nil
	}
	name := ""
	for _, word := range strings.Fields(line) {
		// env runs what comes after it and its options.
		if word = path.Base(word); word != "env" && word[0] != '-' {
			name = strings.TrimRight(word, "0123456789.")
			break
		}
	}
	for _, l := range languages {
		if name != "" && slices.Contains(strings.Fields(l.shebang), name) {
			return l
		}
	}
	return nil
}

// get loads the grammar the first time, which takes up to a tenth of a second.
func (l *Language) get() *grammar {
	l.once.Do(func() {
		g, err := l.open()
		if err == nil {
			l.grammar = g
		}
	})
	return l.grammar
}

func (l *Language) open() (*grammar, error) {
	lang, err := l.load()
	if err != nil {
		return nil, err
	}
	g := &grammar{lang: lang}
	for name, to := range map[string]**ts.Query{"highlights": &g.highlights, "injections": &g.injections, "textobjects": &g.objects} {
		file := "queries/" + l.Name + "/" + name + ".scm"
		src, err := queries.ReadFile(file)
		if err != nil {
			continue
		}
		if *to, err = ts.NewQuery(string(src), lang); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}
	return g, nil
}
