// Command import converts the grammars that gotreesitter does not have, or of
// which it has another version than the queries are for, and writes the list of
// languages. Run it in internal/syntax, with a directory to keep the sources of
// the grammars in:
//
//	go run ./import ~/src/grammars
//
// Which languages there are is in languages.toml, where the grammars are from in
// sources.toml, and the queries are in queries. All of these are heka's own, to
// be changed by hand. If the licence or scanner of a grammar is not as it was when
// a person last looked at it, more of its tests fail, or a query does not fit it
// any more, it says so and writes nothing.
//
// To have the newest version of some grammars, or of all if none is named, and
// to say that what it found in some is all right:
//
//	go run ./import ~/src/grammars update latex vim
//	go run ./import ~/src/grammars accept latex vim
package main

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
	"github.com/odvcencio/gotreesitter/grammars/lean"
	"github.com/pelletier/go-toml/v2"
)

const module = "github.com/odvcencio/gotreesitter/grammars/"

// byHand are the languages in language.go, with their grammars. languages.toml has
// only some names of files for them.
var byHand = []language{
	{Name: "go", Grammar: "go"}, {Name: "systemverilog", Grammar: "systemverilog"}, {Name: "toml", Grammar: "toml"},
	{Name: "yaml", Grammar: "yaml"}, {Name: "json", Grammar: "json"}, {Name: "markdown", Grammar: "markdown"},
	{Name: "markdown.inline", Grammar: "markdown_inline"}, {Name: "tcl", Grammar: "tcl"}, {Name: "bash", Grammar: "bash"},
}

// copyleft are the grammars of gotreesitter that heka's own licence does not go
// with.
var copyleft = []string{"caddy", "disassembly", "jq"}

// afresh are the grammars that give something else after an edit than when all is
// parsed again, as TestImportedIncremental finds.
var afresh = []string{"elm", "r"}

// wrapped are the grammars of gotreesitter that are not loaded as they are, with the function in
// language.go that does it.
var wrapped = map[string]string{"cmake": "noneOpen"}

// language is one in languages.toml.
type language struct {
	Name     string   `toml:"name"`
	Grammar  string   `toml:"grammar"` // in sources.toml, or else of gotreesitter
	ID       string   `toml:"id"`
	Pattern  string   `toml:"pattern"`
	Files    []string `toml:"files"`
	Shebangs []string `toml:"shebangs"`
	Comment  string   `toml:"comment"`
	Block    []string `toml:"block-comment"`
	Quotes   string   `toml:"quotes"`
	Indent   string   `toml:"indent"`
}

type languages struct {
	Files    map[string][]string `toml:"files"`
	Language []language          `toml:"language"`
}

func readLanguages() (*languages, error) {
	data, err := os.ReadFile("languages.toml")
	if err != nil {
		return nil, err
	}
	all := &languages{}
	if err := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(all); err != nil {
		return nil, fmt.Errorf("languages.toml: %w", err)
	}
	for _, l := range all.Language {
		if _, err := regexp.Compile(l.Pattern); err != nil {
			return nil, fmt.Errorf("%s: %w", l.Name, err)
		}
		if len(l.Block) != 0 && len(l.Block) != 2 {
			return nil, fmt.Errorf("%s: a block comment has a start and an end", l.Name)
		}
	}
	for name := range all.Files { // here, as nothing that there was is to be deleted because of it
		if !slices.ContainsFunc(byHand, func(l language) bool { return l.Name == name }) {
			return nil, fmt.Errorf("languages.toml: %s is not a language in language.go", name)
		}
	}
	return all, nil
}

func main() {
	log.SetFlags(0)
	args := os.Args[1:]
	if len(args) == 0 || len(args) > 1 && args[1] != "update" && args[1] != "accept" || len(args) == 2 && args[1] == "accept" {
		log.Fatal("usage: go run ./import DIR [update [GRAMMAR...] | accept GRAMMAR...]")
	}
	what := ""
	var names []string
	if len(args) > 1 {
		what, names = args[1], args[2:]
	}
	if err := run(args[0], what, names); err != nil {
		log.Fatal(err)
	}
}

func run(cache, what string, names []string) error {
	from, err := readSources()
	if err != nil {
		return err
	}
	all, err := readLanguages()
	if err != nil {
		return err
	}
	for _, name := range names {
		if from.Grammar[name] == nil {
			return fmt.Errorf("there is no grammar %s in %s", name, sourcesFile)
		}
	}
	var accept []string
	if what == "accept" {
		accept = names
	}
	if what == "update" {
		if err := from.update(names); err != nil {
			return err
		}
	}
	done, broken, problems, err := collect(from, cache, accept)
	if err != nil {
		return err
	}
	for _, l := range slices.Concat(byHand, all.Language) {
		if broken[l.Grammar] {
			continue
		}
		lang, err := grammarOf(l, done)
		if err != nil {
			return err
		}
		more, err := misfits(l.Name, lang)
		if err != nil {
			return err
		}
		problems = append(problems, more...)
	}
	if len(problems) > 0 {
		return errors.New("\nNothing is converted. Look at these, change what has to be, and then accept the grammars:\n\n" + strings.Join(problems, "\n"))
	}
	return write(all, from, done)
}

// collect fetches and converts the grammars, and brings what is known of them up
// to date. It returns what a person has to look at, but for the grammars in accept,
// and which could not be converted.
func collect(from *sources, cache string, accept []string) (map[string]*grammar, map[string]bool, []string, error) {
	done := map[string]*grammar{}
	broken := map[string]bool{}
	var problems []string
	for _, name := range slices.Sorted(maps.Keys(from.Grammar)) {
		g := from.Grammar[name]
		s := source{name, g}
		dir := filepath.Join(cache, name)
		if err := g.fetch(dir); err != nil {
			return nil, nil, nil, fmt.Errorf("%s: %w", name, err)
		}
		made, err := s.convert(dir)
		if err != nil {
			why := err.Error()
			if errors.Is(err, fs.ErrNotExist) {
				why = "it has no src/parser.c, which some leave out of their newer versions"
			}
			problems = append(problems, fmt.Sprintf("%s: cannot be converted, so go back to rev %s: %s", name, g.Checked, why))
			broken[name] = true
			continue
		}
		var now checked
		if now.licence, err = licenceSum(dir, g.Subpath); err != nil {
			return nil, nil, nil, fmt.Errorf("%s: %w", name, err)
		}
		if now.scanner, err = scannerSum(dir, g.Subpath, made.lang); err != nil {
			return nil, nil, nil, fmt.Errorf("%s: %w", name, err)
		}
		now.passes, now.tests, made.sample = s.test(dir, made.lang)
		made.sample = cmp.Or(made.sample, ownSamples[name])
		log.Printf("%-20s %d of %d tests", name, now.passes, now.tests)

		if now.scanner != "" && made.lang.ExternalScanner == nil {
			problems = append(problems, fmt.Sprintf("%s: there is no port of its scanner in scanners\n    see %s", name, dir))
		} else if why := g.problems(now); len(why) > 0 && !slices.Contains(accept, name) {
			problems = append(problems, fmt.Sprintf("%s: %s\n    %s", name, strings.Join(why, "; "), g.changes(dir)))
		}
		if made.notice, err = s.notice(dir); err != nil {
			return nil, nil, nil, err
		}
		g.Checked = g.Rev
		g.LicenceSum, g.ScannerSum, g.Passes, g.Tests = now.licence, now.scanner, now.passes, now.tests
		done[name] = made
	}
	return done, broken, problems, nil
}

// grammarOf returns the grammar of a language: one that was converted, or else one
// of gotreesitter.
func grammarOf(l language, done map[string]*grammar) (*ts.Language, error) {
	if made := done[l.Grammar]; made != nil {
		return made.lang, nil
	}
	if l.Grammar == "lean" {
		return lean.Language(), nil // not in the list of all
	}
	entry := grammars.DetectLanguageByName(l.Grammar)
	if entry == nil || entry.Name != l.Grammar || slices.Contains(copyleft, l.Grammar) {
		return nil, fmt.Errorf("%s: there is no grammar %s to be had", l.Name, l.Grammar)
	}
	lang := entry.Language()
	if lang == nil {
		return nil, fmt.Errorf("%s: the grammar %s does not load", l.Name, l.Grammar)
	}
	return lang, nil
}

// misfits returns the patterns in the queries of a language that do not fit its
// grammar.
func misfits(name string, lang *ts.Language) ([]string, error) {
	files, _ := filepath.Glob(filepath.Join("queries", name, "*.scm"))
	var out []string
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if fits(string(data), lang) {
			continue
		}
		bad := ""
		for _, p := range patterns(string(data)) {
			if !fits(p, lang) {
				bad += "\n    " + strings.ReplaceAll(p, "\n", "\n    ")
			}
		}
		out = append(out, file+" does not fit the grammar:"+cmp.Or(bad, " each pattern does, but not all together"))
	}
	return out, nil
}

// write writes all that is made from the files that are changed by hand.
func write(all *languages, from *sources, done map[string]*grammar) error {
	if err := os.RemoveAll("converted"); err != nil {
		return err
	}
	if err := os.MkdirAll("converted", 0o755); err != nil {
		return err
	}
	imports := map[string]string{}
	loads := map[string]string{}
	notices := ""
	for _, name := range slices.Sorted(maps.Keys(done)) {
		if err := os.WriteFile(filepath.Join("converted", name+".bin"), done[name].tables, 0o644); err != nil {
			return err
		}
		scan := "nil"
		if of := from.Grammar[name].ScannerOf; of != "" {
			imports[of] = packageName(of)
			scan = imports[of] + ".Language"
		}
		loads[name] = fmt.Sprintf("converted(%q, %s", name, scan)
		for _, i := range done[name].silent {
			loads[name] += fmt.Sprintf(", %d", i)
		}
		loads[name] += ")"
		notices += done[name].notice
	}

	var list, more, samples bytes.Buffer
	for _, l := range all.Language {
		load, reuses, sample := loads[l.Grammar], false, ""
		if made := done[l.Grammar]; made != nil {
			sample = made.sample
		} else {
			imports[l.Grammar] = packageName(l.Grammar)
			load, reuses, sample = fmt.Sprintf("packaged(%s.Language)", imports[l.Grammar]), !slices.Contains(afresh, l.Grammar), grammars.ParseSmokeSample(l.Grammar)
			if f := wrapped[l.Grammar]; f != "" {
				load, reuses = fmt.Sprintf("%s(%s.Language)", f, imports[l.Grammar]), false
			}
		}
		fmt.Fprintf(&list, "\t{Name: %q, ", l.Name)
		if l.ID != "" {
			fmt.Fprintf(&list, "id: %q, ", l.ID)
		}
		if l.Pattern != "" {
			fmt.Fprintf(&list, "pattern: %q, ", l.Pattern)
		}
		fmt.Fprintf(&list, "files: %#v, ", l.Files)
		if len(l.Shebangs) > 0 {
			fmt.Fprintf(&list, "shebang: %q, ", strings.Join(l.Shebangs, " "))
		}
		if l.Indent != "" {
			fmt.Fprintf(&list, "level: %q, ", l.Indent)
		}
		fmt.Fprint(&list, "layout: &layout{")
		if len(l.Block) > 0 {
			fmt.Fprintf(&list, "blockComment: [2]string{%q, %q}, ", l.Block[0], l.Block[1])
		}
		if l.Comment != "" {
			fmt.Fprintf(&list, "comment: %q, ", l.Comment)
		}
		fmt.Fprintf(&list, "quotes: %q, brackets: %q}, load: %s, reuses: %v},\n", l.Quotes, "(){}[]", load, reuses)
		fmt.Fprintf(&samples, "=== %s ===\n%s\n", l.Name, strings.TrimRight(sample, "\n"))
	}
	for _, name := range slices.Sorted(maps.Keys(all.Files)) {
		fmt.Fprintf(&more, "\t%q: %#v,\n", name, all.Files[name])
	}

	var own bytes.Buffer
	for _, l := range byHand {
		if load := loads[l.Grammar]; load != "" {
			fmt.Fprintf(&own, "\t%q: %s,\n", l.Name, load)
		}
	}

	var out bytes.Buffer
	fmt.Fprintf(&out, "// Code generated by ./import from languages.toml; DO NOT EDIT.\n\npackage syntax\n\nimport (\n\tts \"github.com/odvcencio/gotreesitter\"\n")
	for _, g := range slices.Sorted(maps.Keys(imports)) {
		fmt.Fprintf(&out, "\t%s %q\n", imports[g], module+g)
	}
	fmt.Fprintf(&out, ")\n\nvar imported = []*Language{\n%s}\n\n// moreFiles are files of the languages that are not in the list above.\nvar moreFiles = map[string][]string{\n%s}\n\n// convertedByHand has the grammars that are converted for languages in language.go.\nvar convertedByHand = map[string]func() (*ts.Language, error){\n%s}\n", &list, &more, &own)
	src, err := format.Source(out.Bytes())
	if err != nil {
		return err
	}
	if err := os.WriteFile("imported.go", src, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile("testdata/samples.txt", samples.Bytes(), 0o644); err != nil {
		return err
	}
	if err := writeNotices(slices.Sorted(maps.Keys(imports)), slices.Sorted(maps.Keys(done)), notices); err != nil {
		return err
	}
	log.Printf("\n%d languages, %d grammars converted", len(all.Language), len(done))
	return from.write()
}

// packageName returns a name for a grammar's package that nothing else has.
func packageName(g string) string { return "g" + strings.ReplaceAll(g, "_", "") }
