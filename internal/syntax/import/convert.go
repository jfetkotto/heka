package main

import (
	_ "embed"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/corpuscheck"
	"github.com/odvcencio/gotreesitter/grammars"

	"github.com/jfetkotto/heka/internal/syntax/scanners"
)

//go:embed samples.txt
var samplesFile string

// ownSamples are for the grammars that have no tests to take one from.
var ownSamples = func() map[string]string {
	out := map[string]string{}
	for part := range strings.SplitSeq("\n"+samplesFile, "\n=== ") {
		if name, src, ok := strings.Cut(part, " ===\n"); ok {
			out[name] = src
		}
	}
	return out
}()

type source struct {
	Name   string
	Source struct {
		Git     string
		Rev     string
		Subpath string
	}
}

func byLicence(all map[string]string) map[string]string {
	out := map[string]string{}
	for licence, names := range all {
		for name := range strings.FieldsSeq(names) {
			out[name] = licence
		}
	}
	return out
}

// fetch gets the source of a grammar, if it is not there yet.
func (s source) fetch(cache string) (string, error) {
	dir := filepath.Join(cache, s.Name)
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return dir, nil
	}
	format := "sha1"
	if len(s.Source.Rev) == 64 {
		format = "sha256"
	}
	for _, args := range [][]string{
		{"init", "-q", "--object-format=" + format, dir},
		{"-C", dir, "fetch", "-q", "--depth", "1", s.Source.Git, s.Source.Rev},
		{"-C", dir, "checkout", "-q", "FETCH_HEAD"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			_ = os.RemoveAll(dir)
			return "", fmt.Errorf("%s: %w: %s", s.Name, err, out)
		}
	}
	return dir, nil
}

// silentState matches the states in parser.c in which nothing is read, as what
// was read before ends there. ts2go takes them for state 0.
var silentState = regexp.MustCompile(`(?m)^\s*\[(\d+)\] = \{\(TSStateId\)\(-1\)`)

// convert turns the tables in parser.c into converted/NAME.bin, and returns the
// grammar and its silent states.
func (s source) convert(dir string) (*ts.Language, []int, error) {
	src := filepath.Join(dir, s.Source.Subpath, "src", "parser.c")
	text, err := os.ReadFile(src)
	if err != nil {
		return nil, nil, err
	}
	var silent []int
	for _, m := range silentState.FindAllSubmatch(text, -1) {
		n, _ := strconv.Atoi(string(m[1])) // it is digits
		silent = append(silent, n)
	}
	tmp, err := os.MkdirTemp("", "heka")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	name := "heka_" + strings.ReplaceAll(s.Name, "-", "_") // not that of another version
	out, err := exec.Command("go", "run", "github.com/odvcencio/gotreesitter/cmd/ts2go",
		"-input", src, "-output", filepath.Join(tmp, "x.go"), "-package", "x", "-name", name).CombinedOutput()
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w: %s", s.Name, err, out)
	}
	blob, err := os.ReadFile(filepath.Join(tmp, "grammar_blobs", name+".bin"))
	if err != nil {
		return nil, nil, err
	}
	lang, err := ts.LoadLanguage(blob)
	if err != nil {
		return nil, nil, err
	}
	for _, i := range silent {
		lang.LexModes[i].LexState = 0xffff
	}
	if from := borrowed[s.Name]; from != "" {
		sc, ok := ts.AdaptExternalScannerByExternalOrder(grammars.DetectLanguageByName(from).Language(), lang)
		if !ok {
			return nil, nil, fmt.Errorf("the scanner of %s does not fit %s", from, s.Name)
		}
		lang.ExternalScanner = sc
	} else if !scanners.Attach(s.Name, lang) && len(lang.ExternalSymbols) > 0 {
		return nil, nil, nil
	}
	return lang, silent, os.WriteFile(filepath.Join("converted", s.Name+".bin"), blob, 0o644)
}

// test runs the tests that come with a grammar. It says how many pass, and
// returns one of the texts as a sample of the language.
func (s source) test(dir string, lang *ts.Language) (string, string) {
	pass, fail, best := 0, 0, ""
	dirs, _ := corpuscheck.DiscoverCorpusDirs(dir)
	for _, d := range dirs {
		if !strings.HasPrefix(d, filepath.Join(dir, s.Source.Subpath)) && s.Source.Subpath != "" {
			continue
		}
		_ = filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			data, _ := os.ReadFile(p)
			cases, _ := corpuscheck.ParseFile(data)
			for _, c := range cases {
				want, err := corpuscheck.ParseExpected(c.Expected)
				if err != nil || c.ParseError != nil || strings.TrimSpace(c.Expected) == "" {
					continue
				}
				in := string(c.Input)
				if !same(lang, want, in) && !same(lang, want, in+"\n") {
					fail++
					continue
				}
				pass++
				plain := !strings.Contains(c.Expected, "ERROR") && !strings.Contains(c.Expected, "MISSING") && !strings.Contains(in, "\n===") && !strings.Contains(in, "\r")
				if plain && len(in) > len(best) && len(in) < 600 {
					best = in
				}
			}
			return nil
		})
	}
	return fmt.Sprintf("%d of %d tests", pass, pass+fail), best
}

func same(lang *ts.Language, want *corpuscheck.SNode, in string) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	tree, err := ts.NewParser(lang).Parse([]byte(in))
	return err == nil && tree != nil &&
		corpuscheck.CompareWithOptions(want, corpuscheck.RenderTree(tree.RootNode(), lang), corpuscheck.CompareOptions{IgnoreMissingExpectedFields: true}) == nil
}

// licence returns what has to be said about a converted grammar.
func (s source) licence(dir string) (string, error) {
	out := fmt.Sprintf("\n%s: %s\n  %s at %s\n", s.Name, converted[s.Name], s.Source.Git, s.Source.Rev)
	found := false
	var seen []string
	for _, at := range slices.Compact([]string{filepath.Join(dir, s.Source.Subpath), dir}) {
		for _, pattern := range []string{"LICEN[SC]E*", "COPYING*", "LICENSES/MIT.txt"} {
			files, _ := filepath.Glob(filepath.Join(at, pattern))
			for _, f := range files {
				if data, err := os.ReadFile(f); err == nil && !slices.Contains(seen, f) {
					found, seen = true, append(seen, f)
					text := strings.TrimSpace(strings.ToValidUTF8(string(data), "?"))
					if head := text[:min(len(text), 200)]; strings.Contains(head, "Apache License") || strings.Contains(head, "Mozilla Public") || strings.Contains(head, "CC0") {
						continue // in a file of its own, as it is long and always the same
					}
					for line := range strings.SplitSeq(text, "\n") {
						out += strings.TrimRight("  | "+line, " \r") + "\n"
					}
				}
			}
		}
	}
	if !found {
		out += "  It has no file with the licence, but says which it is in package.json.\n"
	}
	return strings.ReplaceAll(out, "  |\n\n", "\n"), nil
}
