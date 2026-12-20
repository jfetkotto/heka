package main

import (
	_ "embed"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

// source is a grammar to convert.
type source struct {
	Name string
	*grammarPin
}

// grammar is one that has been converted, but is not written yet.
type grammar struct {
	lang   *ts.Language
	tables []byte
	silent []int // the states in which nothing is read
	sample string
	notice string
}

// silentState matches the states in parser.c in which nothing is read, as what
// was read before ends there. ts2go takes them for state 0.
var silentState = regexp.MustCompile(`(?m)^\s*\[(\d+)\] = \{\(TSStateId\)\(-1\)`)

// convert turns the tables in parser.c into those of gotreesitter. The scanner is
// that of another grammar, or the port in ../scanners.
func (s source) convert(dir string) (*grammar, error) {
	src := filepath.Join(dir, s.Subpath, "src", "parser.c")
	text, err := os.ReadFile(src)
	if err != nil {
		return nil, err
	}
	var silent []int
	for _, m := range silentState.FindAllSubmatch(text, -1) {
		n, _ := strconv.Atoi(string(m[1])) // it is digits
		silent = append(silent, n)
	}
	tmp, err := os.MkdirTemp("", "heka")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	name := "heka_" + strings.ReplaceAll(s.Name, "-", "_") // not that of another version
	out, err := exec.Command("go", "run", "github.com/odvcencio/gotreesitter/cmd/ts2go",
		"-input", src, "-output", filepath.Join(tmp, "x.go"), "-package", "x", "-name", name).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %s", s.Name, err, out)
	}
	blob, err := os.ReadFile(filepath.Join(tmp, "grammar_blobs", name+".bin"))
	if err != nil {
		return nil, err
	}
	lang, err := ts.LoadLanguage(blob)
	if err != nil {
		return nil, err
	}
	for _, i := range silent {
		lang.LexModes[i].LexState = 0xffff
	}
	if s.ScannerOf != "" {
		sc, ok := ts.AdaptExternalScannerByExternalOrder(grammars.DetectLanguageByName(s.ScannerOf).Language(), lang)
		if !ok {
			return nil, fmt.Errorf("the scanner of %s does not fit %s", s.ScannerOf, s.Name)
		}
		lang.ExternalScanner = sc
	} else {
		scanners.Attach(s.Name, lang)
	}
	return &grammar{lang: lang, tables: blob, silent: silent}, nil
}

// test runs the tests that come with a grammar. It returns how many pass and how
// many there are, and one of the texts as a sample of the language.
func (s source) test(dir string, lang *ts.Language) (pass, all int, best string) {
	dirs, _ := corpuscheck.DiscoverCorpusDirs(dir)
	for _, d := range dirs {
		if !strings.HasPrefix(d, filepath.Join(dir, s.Subpath)) && s.Subpath != "" {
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
				all++
				in := string(c.Input)
				if !same(lang, want, in) && !same(lang, want, in+"\n") {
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
	return pass, all, best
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

// notice returns what has to be said about a converted grammar.
func (s source) notice(dir string) (string, error) {
	out := fmt.Sprintf("\n%s: %s\n  %s at %s\n", s.Name, s.Licence, s.Git, s.Rev)
	files := licenceFiles(dir, s.Subpath)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return "", err
		}
		text := strings.TrimSpace(strings.ToValidUTF8(string(data), "?"))
		if head := text[:min(len(text), 200)]; strings.Contains(head, "Apache License") || strings.Contains(head, "Mozilla Public") || strings.Contains(head, "CC0") {
			continue // in a file of its own, as it is long and always the same
		}
		for line := range strings.SplitSeq(text, "\n") {
			out += strings.TrimRight("  | "+line, " \r") + "\n"
		}
	}
	if len(files) == 0 {
		out += "  It has no file with the licence, but says which it is in package.json.\n"
	}
	return out, nil
}
