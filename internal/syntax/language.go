// Package syntax knows the structure of source code. It is the only package
// that knows about gotreesitter.
package syntax

import (
	"cmp"
	"embed"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/bash"
	golang "github.com/odvcencio/gotreesitter/grammars/go"
	blobs "github.com/odvcencio/gotreesitter/grammars/grammar_blobs"
	"github.com/odvcencio/gotreesitter/grammars/json"
	"github.com/odvcencio/gotreesitter/grammars/markdown"
	"github.com/odvcencio/gotreesitter/grammars/markdown_inline"
	"github.com/odvcencio/gotreesitter/grammars/tcl"
	"github.com/odvcencio/gotreesitter/grammars/toml"
	"github.com/odvcencio/gotreesitter/grammars/yaml"

	"github.com/jfetkotto/heka/internal/syntax/scanners"
)

// Language is a language that can be parsed.
type Language struct {
	Name string

	id      string   // what language servers call it, if not by its name
	names   []string // other names, as in Markdown code blocks
	pattern string   // matches such names, or ""
	files   []string // patterns for the names of files, some with the directory
	level   string   // of indentation, or "" for two spaces
	layout  *layout  // or nil if there is nothing to know
	shebang string   // what starts the names of its interpreters
	load    func() (*ts.Language, error)
	// long is for texts of more than manyLines lines, if load is of no use for those.
	long func() (*ts.Language, error)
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
	long       func() *ts.Language // the same for texts of many lines, or nil
	highlights *ts.Query
	injections *ts.Query // or nil
	objects    *ts.Query // or nil
	folds      *ts.Query // or nil
	// near and whole are the highlights in two parts, for languages in wholeRoots.
	near, whole part
}

//go:embed queries
var queries embed.FS

func packaged(f func() *ts.Language) func() (*ts.Language, error) {
	return func() (*ts.Language, error) { return f(), nil }
}

// noneOpen loads the grammar of CMake, with a scanner that a mistake does not lead astray. An edit is
// not parsed quickly with it, as gotreesitter only does that with its own scanners.
func noneOpen(f func() *ts.Language) func() (*ts.Language, error) {
	return func() (*ts.Language, error) {
		lang := f()
		lang.ExternalScanner = scanners.NoneOpen(lang.ExternalScanner)
		return lang, nil
	}
}

//go:embed converted
var convertedTables embed.FS

// converted loads a grammar that ./import has converted. Nothing is read in its
// silent states, which its tables have no other way to say. The scanner is that
// of the same name in scanners, or that of another grammar.
func converted(name string, like func() *ts.Language, silent ...int) func() (*ts.Language, error) {
	return func() (*ts.Language, error) {
		data, err := convertedTables.ReadFile("converted/" + name + ".bin")
		if err != nil {
			return nil, err
		}
		lang, err := ts.LoadLanguage(data)
		if err != nil {
			return nil, err
		}
		for _, i := range silent {
			lang.LexModes[i].LexState = 0xffff
		}
		if like == nil {
			scanners.Attach(name, lang)
			return lang, nil
		}
		var ok bool
		if lang.ExternalScanner, ok = ts.AdaptExternalScannerByExternalOrder(like(), lang); !ok {
			return nil, fmt.Errorf("%s: its scanner does not fit", name)
		}
		return lang, nil
	}
}

// manyLines is what the grammar of YAML in gotreesitter can read, and a few less.
const manyLines = 32000

// longYAML is that grammar with a scanner that can read more. An edit is not parsed quickly with it,
// as gotreesitter only does that with its own scanners.
func longYAML() (*ts.Language, error) {
	lang, err := ts.LoadLanguage(blobs.Yaml())
	if err == nil {
		lang.ExternalScanner = scanners.AnyRows(yaml.Language().ExternalScanner)
	}
	return lang, err
}

// byHand are the languages that are more than imported.
var byHand = []*Language{
	{Name: "go", level: "\t", names: []string{"golang"}, files: []string{"*.go"}, load: packaged(golang.Language), reuses: true},
	{Name: "systemverilog", names: []string{"sv", "verilog"}, files: []string{"*.sv", "*.svh", "*.v", "*.vh", "*.svi", "*.sva", "*.vp", "*.svp"},
		load: convertedByHand["systemverilog"]},
	{Name: "toml", files: []string{"*.toml", "Cargo.lock"}, load: packaged(toml.Language), reuses: true},
	{Name: "yaml", names: []string{"yml"}, files: []string{"*.yaml", "*.yml", "*.core", ".clang-format"}, load: packaged(yaml.Language), long: longYAML, reuses: true},
	{Name: "markdown", names: []string{"md"}, files: []string{"*.md", "*.markdown"}, load: packaged(markdown.Language), reuses: true},
	{Name: "markdown.inline", load: packaged(markdown_inline.Language), reuses: true},
	{Name: "json", names: []string{"jsonc"}, files: []string{"*.json", "*.jsonc", "*.hjson", "flake.lock"}, load: packaged(json.Language), reuses: true},
	{Name: "tcl", level: "    ", files: []string{"*.tcl", "*.sdc", "*.xdc", "*.upf", "*.do", "*.tm"}, shebang: "tclsh", load: packaged(tcl.Language), reuses: true},
	{Name: "bash", names: []string{"sh", "shell", "zsh"}, files: []string{"*.sh", "*.bash", "*.zsh", "*.ksh", ".bashrc", ".bash_*", ".profile", ".zshrc", ".zshenv", ".envrc", "PKGBUILD"},
		id:      "shellscript",
		shebang: "sh bash dash ksh zsh", load: packaged(bash.Language), reuses: true},
}

// languages are all that there are, those by hand first: what two claim is theirs.
var languages = func() []*Language {
	for _, l := range byHand {
		l.layout = layouts[l.Name]
		l.files = append(l.files, moreFiles[l.Name]...)
	}
	for _, l := range imported {
		if w := wordLayouts[l.Name]; w != nil {
			l.layout.opens, l.layout.closes, l.layout.colons, l.layout.keys = w.opens, w.closes, w.colons, w.keys
		}
	}
	return slices.Concat(byHand, imported)
}()

// found are the languages of names that were looked up, or nil for those of none. The names
// are of blocks in texts mostly, and all of those are looked up each time that one is parsed.
var found struct {
	sync.Mutex
	byName map[string]*Language
}

// maxFound is how many of them are kept, as a text can have any number.
const maxFound = 1000

// Lookup returns the language with a name, or nil.
func Lookup(name string) *Language {
	name = strings.ToLower(name)
	if name == "" {
		return nil
	}
	found.Lock()
	l, ok := found.byName[name]
	found.Unlock()
	if ok {
		return l
	}
	l = lookup(name)
	found.Lock()
	defer found.Unlock()
	if found.byName == nil || len(found.byName) >= maxFound {
		found.byName = map[string]*Language{}
	}
	found.byName[strings.Clone(name)] = l // which can be a part of a text
	return l
}

// patterns are those of the languages that have one.
var patterns = sync.OnceValue(func() map[*Language]*regexp.Regexp {
	out := map[*Language]*regexp.Regexp{}
	for _, l := range languages {
		if l.pattern == "" {
			continue
		}
		if re, err := regexp.Compile("^(?:" + l.pattern + ")$"); err == nil {
			out[l] = re
		}
	}
	return out
})

func lookup(name string) *Language {
	for _, l := range languages {
		if l.Name == name || l.id == name || slices.Contains(l.names, name) {
			return l
		}
	}
	for _, l := range languages {
		if re := patterns()[l]; re != nil && re.MatchString(name) {
			return l
		}
	}
	return nil
}

// ID returns the name that language servers have for the language.
func (l *Language) ID() string { return cmp.Or(l.id, l.Name) }

// tied has the endings that several languages use, each with the one that most of such files are
// in. Which one the list has first says nothing: it is from an editor where the last one counts.
var tied = map[string]string{
	"*.bas": "freebasic", "*.cl": "opencl", "*.fs": "fsharp", "*.inc": "php", "*.pl": "perl",
	"*.properties": "properties", "*.v": "systemverilog",
}

// Detect returns the language of a file by its name, or else by its first
// line, or nil.
func Detect(file, firstLine string) *Language {
	// What names the file itself says more than what only says how it ends, and a long ending such
	// as .blade.php more than a short one.
	ending := ""
	var by []*Language // those with this ending
	name := lastOf(file, 0)
	for _, l := range languages {
		for _, p := range l.files {
			if strings.HasPrefix(p, "*.") && !strings.ContainsAny(p[1:], `*?[\/`) {
				if len(p) < len(ending) || !strings.HasSuffix(name, p[1:]) {
					continue
				}
				if len(p) > len(ending) {
					ending, by = p, nil
				}
				by = append(by, l)
			} else if ok, _ := path.Match(p, lastOf(file, strings.Count(p, "/"))); ok {
				return l
			}
		}
	}
	if len(by) == 0 {
		return runBy(firstLine, languages)
	}
	if l := runBy(firstLine, by); l != nil {
		return l
	}
	for _, l := range by {
		if l.Name == tied[ending] {
			return l
		}
	}
	return by[0]
}

// runBy returns the one of some languages that the first line of a script names, or nil.
func runBy(firstLine string, some []*Language) *Language {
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
	for _, l := range some {
		if name != "" && slices.Contains(strings.Fields(l.shebang), name) {
			return l
		}
	}
	return nil
}

// lastOf returns the end of a path: the name, with so many directories before it.
func lastOf(file string, dirs int) string {
	for i := len(file) - 1; i >= 0; i-- {
		if file[i] == '/' {
			if dirs == 0 {
				return file[i+1:]
			}
			dirs--
		}
	}
	return file
}

// Support is what heka knows of a language.
type Support struct{ Highlights, Objects, Folds, Indents bool }

// Support returns what there is for the language, or an error if its grammar does not load.
func (l *Language) Support() (Support, error) {
	g, err := l.open()
	if err != nil {
		return Support{}, err
	}
	return Support{g.highlights != nil, g.objects != nil, g.folds != nil, l.layout != nil}, nil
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
	if l.long != nil {
		g.long = sync.OnceValue(func() *ts.Language {
			lang, _ := l.long()
			return lang
		})
	}
	for name, to := range map[string]**ts.Query{"highlights": &g.highlights, "injections": &g.injections, "textobjects": &g.objects, "folds": &g.folds} {
		file := "queries/" + l.Name + "/" + name + ".scm"
		src, err := queries.ReadFile(file)
		if err != nil {
			continue
		}
		if *to, err = ts.NewQuery(string(src), lang); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if root := wholeRoots[l.Name]; root != "" && name == "highlights" {
			if g.near, g.whole, err = divide(string(src), root, *to, lang); err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
		}
	}
	return g, nil
}
