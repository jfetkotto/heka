// Command import takes over what Mitos knows about languages: how to tell which a
// file is in, how its comments look, and the queries for its syntax tree. Run it
// in internal/syntax, with a copy of the source of Mitos:
//
//	go run ./import ~/src/mitos ~/src/grammars
//
// The other directory is for the sources of grammars, which it fetches if they
// are not there. Those in licences.go it converts, and the others are taken from
// gotreesitter.
//
// It leaves alone the languages that are written by hand in language.go, but for
// more names of files. The grammars of gotreesitter can be of other versions than
// those the queries are for, so what does not fit is left out.
package main

import (
	"bytes"
	"cmp"
	"fmt"
	"go/format"
	"log"
	"maps"
	"os"
	"os/exec"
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

// byHand are the languages in language.go, by the names that Mitos has for them
// or for what is written in them.
var byHand = map[string]string{
	"go": "go", "systemverilog": "systemverilog", "verilog": "systemverilog", "toml": "toml", "yaml": "yaml", "json": "json",
	"markdown": "markdown", "markdown.inline": "markdown.inline", "tcl": "tcl", "bash": "bash",
}

// folded are the grammars of which all languages are one to heka, such as the
// files of Docker Compose, which are YAML.
var folded = []string{"yaml", "json", "toml", "markdown", "bash"}

// copyleft are the grammars that heka's own licence does not go with.
var copyleft = []string{"caddy", "disassembly", "jq"}

// afresh are the grammars that give something else after an edit than when all is
// parsed again, as TestImportedIncremental finds.
var afresh = []string{"elm", "r"}

// otherName has the names that gotreesitter has for a grammar.
var otherName = map[string]string{"nu": "nushell", "ld": "linkerscript", "ssh_client_config": "ssh_config", "spicedb": "authzed", "janet-simple": "janet"}

// ids are the names that language servers have, where Mitos does not say so.
var ids = map[string]string{"c-sharp": "csharp", "make": "makefile", "common-lisp": "commonlisp"}

// noApostrophe are the languages where an apostrophe is a part of words, or
// starts them. Elsewhere it is a quote, if the language does not say otherwise.
var noApostrophe = strings.Fields("rust vhdl ada haskell ocaml fsharp scheme common-lisp clojure racket elisp fennel janet-simple dune lean agda purescript " +
	"elm git-commit git-rebase diff rst org typst djot bibtex beancount ledger todotxt cooklang forth cobol verilog uxntal prolog vhs gleam erlang")

type mitosLanguage struct {
	Name     string   `toml:"name"`
	ID       string   `toml:"language-id"`
	Grammar  string   `toml:"grammar"`
	Pattern  string   `toml:"injection-regex"`
	Files    []any    `toml:"file-types"`
	Shebangs []string `toml:"shebangs"`
	Comment  any      `toml:"comment-token"`
	Comments any      `toml:"comment-tokens"`
	Block    any      `toml:"block-comment-tokens"`
	Pairs    any      `toml:"auto-pairs"`
	Indent   struct {
		Unit string `toml:"unit"`
	} `toml:"indent"`
}

func main() {
	log.SetFlags(0)
	if len(os.Args) != 3 {
		log.Fatal("usage: go run ./import MITOS GRAMMARS")
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		log.Fatal(err)
	}
}

func run(mitos, cache string) error {
	data, err := os.ReadFile(filepath.Join(mitos, "languages.toml"))
	if err != nil {
		return err
	}
	var all struct {
		Language []mitosLanguage `toml:"language"`
		Grammar  []source        `toml:"grammar"`
	}
	if err := toml.Unmarshal(data, &all); err != nil {
		return err
	}
	var list, more, samples bytes.Buffer
	imports := map[string]string{}
	files := map[string][]string{}
	var missing []string
	if err := os.MkdirAll("converted", 0o755); err != nil {
		return err
	}
	type result struct {
		lang         *ts.Language
		load, sample string
	}
	done := map[string]result{}
	var notices strings.Builder
	for _, s := range all.Grammar {
		if converted[s.Name] == "" {
			continue
		}
		dir, err := s.fetch(cache)
		if err != nil {
			return err
		}
		lang, silent, err := s.convert(dir)
		if err != nil {
			return err
		}
		if lang == nil {
			log.Printf("%-20s has no scanner yet", s.Name)
			continue
		}
		passed, sample := s.test(dir, lang)
		log.Printf("%-20s %s", s.Name, passed)
		scan := "nil"
		if from := borrowed[s.Name]; from != "" {
			imports[from] = packageName(from)
			scan = imports[from] + ".Language"
		}
		load := fmt.Sprintf("converted(%q, %s", s.Name, scan)
		for _, i := range silent {
			load += fmt.Sprintf(", %d", i)
		}
		done[s.Name] = result{lang, load + ")", cmp.Or(sample, ownSamples[s.Name])}
		notice, err := s.licence(dir)
		if err != nil {
			return err
		}
		notices.WriteString(notice)
	}
	for _, l := range all.Language {
		g := l.Grammar
		if g == "" {
			g = l.Name
		}
		made, isMade := done[g]
		if o := otherName[g]; o != "" && !isMade {
			g = o
		}
		if !isMade {
			g = strings.ReplaceAll(g, "-", "_")
		}
		if to := byHand[l.Name]; to != "" || slices.Contains(folded, g) && !isMade {
			if to == "" {
				to = g
			}
			files[to] = append(files[to], filePatterns(l.Files)...)
			continue
		}
		var lang *ts.Language
		own := "" // the query that comes with the grammar
		if entry := grammars.DetectLanguageByName(g); isMade {
			lang = made.lang
		} else if g == "lean" {
			lang, own = lean.Language(), lean.HighlightQuery // not in the list of all
		} else if entry == nil || entry.Name != g || slices.Contains(copyleft, g) {
			if why := refused[l.Grammar]; why != "" {
				l.Name += " (" + why + ")"
			} else if why := refused[l.Name]; why != "" {
				l.Name += " (" + why + ")"
			}
			missing = append(missing, l.Name)
			continue
		} else if lang, own = entry.Language(), entry.HighlightQuery; lang == nil {
			return fmt.Errorf("%s does not load", g)
		}
		kept, err := importQueries(mitos, l.Name, g, own, lang)
		if err != nil {
			return err
		}
		log.Printf("%-20s %s", l.Name, kept)

		load, reuses, sample := made.load, false, made.sample
		if !isMade {
			imports[g] = packageName(g)
			load, reuses, sample = fmt.Sprintf("packaged(%s.Language)", imports[g]), !slices.Contains(afresh, g), grammars.ParseSmokeSample(g)
		}
		fmt.Fprintf(&list, "\t{Name: %q, ", l.Name)
		if id := cmp.Or(l.ID, ids[l.Name], l.Name); id != l.Name {
			fmt.Fprintf(&list, "id: %q, ", id)
		}
		if l.Pattern != "" {
			if _, err := regexp.Compile(l.Pattern); err != nil {
				return fmt.Errorf("%s: %w", l.Name, err)
			}
			fmt.Fprintf(&list, "pattern: %q, ", l.Pattern)
		}
		fmt.Fprintf(&list, "files: %#v, ", filePatterns(l.Files))
		if len(l.Shebangs) > 0 {
			fmt.Fprintf(&list, "shebang: %q, ", strings.Join(l.Shebangs, " "))
		}
		if l.Indent.Unit != "" {
			fmt.Fprintf(&list, "level: %q, ", l.Indent.Unit)
		}
		y := fmt.Sprintf("quotes: %q, brackets: %q", quotes(l), "(){}[]")
		if c := first(l.Comment, l.Comments); c != "" {
			y = fmt.Sprintf("comment: %q, ", c) + y
		}
		if a, b := block(l.Block); a != "" {
			y = fmt.Sprintf("blockComment: [2]string{%q, %q}, ", a, b) + y
		}
		fmt.Fprintf(&list, "layout: &layout{%s}, load: %s, reuses: %v},\n", y, load, reuses)
		fmt.Fprintf(&samples, "=== %s ===\n%s\n", l.Name, strings.TrimRight(sample, "\n"))
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		slices.Sort(files[name])
		fmt.Fprintf(&more, "\t%q: %#v,\n", name, slices.Compact(files[name]))
	}

	var out bytes.Buffer
	fmt.Fprintf(&out, "// Code generated by ./import from languages.toml of Mitos; DO NOT EDIT.\n\npackage syntax\n\nimport (\n")
	for _, g := range slices.Sorted(maps.Keys(imports)) {
		if imports[g] != g {
			fmt.Fprintf(&out, "\t%s ", imports[g])
		}
		fmt.Fprintf(&out, "\t%q\n", module+g)
	}
	fmt.Fprintf(&out, ")\n\nvar imported = []*Language{\n%s}\n\n// moreFiles are files of the languages that are not in the list above.\nvar moreFiles = map[string][]string{\n%s}\n", &list, &more)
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
	if err := writeNotices(slices.Sorted(maps.Keys(imports)), notices.String()); err != nil {
		return err
	}
	log.Printf("%d languages, no grammar for: %s", bytes.Count(list.Bytes(), []byte("{Name:")), strings.Join(missing, " "))
	return exec.Command("gofmt", "-w", "imported.go").Run()
}

// packageName returns a name for a grammar's package that nothing else has.
func packageName(g string) string { return "g" + strings.ReplaceAll(g, "_", "") }

func first(all ...any) string {
	for _, v := range all {
		switch v := v.(type) {
		case string:
			return v
		case []any:
			if len(v) > 0 {
				return first(v[0])
			}
		}
	}
	return ""
}

func block(v any) (from, to string) {
	if list, ok := v.([]any); ok && len(list) > 0 {
		v = list[0]
	}
	m, _ := v.(map[string]any)
	from, _ = m["start"].(string)
	to, _ = m["end"].(string)
	return from, to
}

func quotes(l mitosLanguage) string {
	pairs, ok := l.Pairs.(map[string]any)
	out := ""
	for _, q := range "\"'`" {
		if _, has := pairs[string(q)]; has || !ok && q != '`' {
			if q != '\'' || !slices.Contains(noApostrophe, l.Name) {
				out += string(q)
			}
		}
	}
	return out
}

// filePatterns returns what path.Match takes for what Mitos has: an ending, or a
// pattern that can have directories in it and several words in braces.
func filePatterns(all []any) []string {
	var out []string
	for _, v := range all {
		if s, ok := v.(string); ok {
			out = append(out, "*."+s)
			continue
		}
		m, _ := v.(map[string]any)
		s, _ := m["glob"].(string)
		s = strings.TrimPrefix(s, "**/")
		if s == "" || strings.Contains(s, "**") {
			continue
		}
		out = append(out, braces(s)...)
	}
	return out
}

func braces(s string) []string {
	i := strings.IndexByte(s, '{')
	j := strings.IndexByte(s, '}')
	if i < 0 || j < i {
		return []string{s}
	}
	var out []string
	for word := range strings.SplitSeq(s[i+1:j], ",") {
		out = append(out, braces(s[:i]+word+s[j+1:])...)
	}
	return out
}

// importQueries writes the queries of a language that fit its grammar, and
// returns what to say about that.
func importQueries(mitos, name, g, own string, lang *ts.Language) (string, error) {
	dir := filepath.Join("queries", name)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	var said []string
	for _, file := range []string{"highlights.scm", "injections.scm", "textobjects.scm"} {
		from := name
		if file == "injections.scm" && name == "svelte" {
			from = "html" // most of its own do not fit, and scripts are in the same nodes
		}
		src, err := inherited(filepath.Join(mitos, "runtime", "queries"), from, file, nil)
		if err != nil {
			return "", err
		}
		fix := adapted[name]
		if fix.names != nil {
			src = fix.names.Replace(src)
		}
		if file == "highlights.scm" {
			src += fix.added
		}
		all := patterns(src)
		if fix.without != "" {
			all = slices.DeleteFunc(all, func(p string) bool { return strings.Contains(p, fix.without) })
		}
		var kept []string
		changed := 0
		if fits(strings.Join(all, "\n"), lang) {
			kept = all
		} else {
			for _, p := range all {
				q := mend(p, lang)
				if q != p {
					changed++
				}
				if q != "" {
					kept = append(kept, q)
				}
			}
		}
		if len(all) == 0 {
			continue
		}
		said = append(said, fmt.Sprintf("%s %d of %d", strings.TrimSuffix(file, ".scm"), len(all)-changed, len(all)))
		head := "; From Mitos, under the Mozilla Public License 2.0, without comments.\n"
		if file == "highlights.scm" && len(all)-changed < len(all)*2/3 {
			if theirs := translated(own, lang); len(theirs) > 0 {
				kept, changed = theirs, 0
				head = fmt.Sprintf("; From the grammar %s, under its licence, with the names of scopes changed.\n", g)
				said = append(said, "but the grammar's own is used")
			}
		}
		if len(kept) == 0 {
			continue
		}
		text := strings.Join(kept, "\n") + "\n"
		if !fits(text, lang) {
			return "", fmt.Errorf("%s/%s does not fit, though each pattern does", name, file)
		}
		if changed > 0 {
			head += fmt.Sprintf("; Changed: %d patterns, for nodes that the grammar heka uses does not have.\n", changed)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(head+text), 0o644); err != nil {
			return "", err
		}
	}
	return strings.Join(said, ", "), nil
}

var inherits = regexp.MustCompile(`(?m)^\s*;+\s*inherits\s*:?\s*([a-zA-Z0-9_,. ()-]+?)\s*$`)

// inherited returns a query along with those that it is an addition to.
func inherited(dir, name, file string, seen []string) (string, error) {
	if slices.Contains(seen, name) {
		return "", nil
	}
	data, err := os.ReadFile(filepath.Join(dir, name, file))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	out := ""
	for _, m := range inherits.FindAllStringSubmatch(string(data), -1) {
		for parent := range strings.SplitSeq(m[1], ",") {
			s, err := inherited(dir, strings.TrimSpace(parent), file, append(seen, name))
			if err != nil {
				return "", err
			}
			out += s + "\n"
		}
	}
	return out + string(data), nil
}

func fits(src string, lang *ts.Language) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_, err := ts.NewQuery(src, lang)
	return err == nil
}
