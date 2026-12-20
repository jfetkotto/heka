package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/pelletier/go-toml/v2"
)

const sourcesFile = "sources.toml"

const sourcesHead = `# The grammars that heka converts, and where they are from.
# docs/updating-grammars.md says how to update and add them. All others are those of
# gotreesitter, at the version in go.mod.
#
# To be changed by hand: git, rev, subpath, licence (what a person has found it to
# be under) and scanner-of. ./import writes the rest: checked is the rev that the
# tables are made from, and the sums are of its licence files and its scanner.

`

type pin struct {
	Git string `toml:"git"`
	Rev string `toml:"rev"`
}

// grammarPin is what is known of a grammar that is converted.
type grammarPin struct {
	pin
	Subpath string `toml:"subpath,omitempty"`
	// Checked is the rev that all below is about.
	Checked    string `toml:"checked"`
	Licence    string `toml:"licence"`
	LicenceSum string `toml:"licence-sum"`
	// ScannerSum is empty if the grammar has no use for a scanner.
	ScannerSum string `toml:"scanner-sum,omitempty"`
	// ScannerOf is a grammar of gotreesitter that has the same scanner. Without
	// one it is ported by hand, in ../scanners.
	ScannerOf string `toml:"scanner-of,omitempty"`
	Passes    int    `toml:"passes"` // of its tests
	Tests     int    `toml:"tests"`
}

type sources struct {
	Grammar map[string]*grammarPin `toml:"grammar"`
}

func readSources() (*sources, error) {
	data, err := os.ReadFile(sourcesFile)
	if err != nil {
		return nil, err
	}
	s := &sources{}
	d := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields()
	if err := d.Decode(s); err != nil {
		return nil, fmt.Errorf("%s: %w", sourcesFile, err)
	}
	return s, nil
}

func (s *sources) write() error {
	data, err := toml.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(sourcesFile, append([]byte(sourcesHead), data...), 0o644)
}

func git(args ...string) (string, error) {
	var out, said bytes.Buffer // apart, as it warns of redirections
	cmd := exec.Command("git", args...)
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(said.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// fetch makes a directory have the files of a commit.
func (p pin) fetch(dir string) error {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		format := "sha1"
		if len(p.Rev) == 64 {
			format = "sha256"
		}
		if _, err := git("init", "-q", "--object-format="+format, dir); err != nil {
			return err
		}
	}
	if head, err := git("-C", dir, "rev-parse", "-q", "--verify", "HEAD"); err != nil || head != p.Rev {
		if err := p.get(dir); err != nil {
			return err
		}
	}
	// Also if it was there, as the files can have been changed since.
	if _, err := git("-C", dir, "checkout", "-q", "--force", "--detach", p.Rev); err != nil {
		return err
	}
	// Some have their tests in a repository of their own.
	if link, err := git("-C", dir, "ls-tree", "HEAD", "test"); err != nil || !strings.HasPrefix(link, "160000 ") {
		return err
	}
	_, err := git("-C", dir, "submodule", "update", "-q", "--init", "--force", "--depth", "1", "--", "test")
	return err
}

// get gets a commit without using its files.
func (p pin) get(dir string) error {
	_, err := git("-C", dir, "fetch", "-q", "--depth", "1", p.Git, p.Rev)
	return err
}

// checked is what is found in the source of a grammar.
type checked struct {
	licence, scanner string
	passes, tests    int
}

// problems compares what is found with what a person has looked at, and says what
// has to be looked at again.
func (g *grammarPin) problems(now checked) []string {
	if g.Checked == "" {
		return []string{"it is new, so read its licence, and port its scanner if it has one"}
	}
	var out []string
	if now.licence != g.LicenceSum {
		out = append(out, "its licence files have changed")
	}
	if now.scanner != g.ScannerSum {
		switch {
		case g.ScannerSum == "":
			out = append(out, "it has a scanner now, which has to be ported")
		case now.scanner == "":
			out = append(out, "it has no scanner any more")
		case g.ScannerOf != "":
			out = append(out, "its scanner has changed, and may differ from that of "+g.ScannerOf+" in gotreesitter")
		default:
			out = append(out, "its scanner has changed, so the port of it may have to as well")
		}
	}
	if was, is := g.Tests-g.Passes, now.tests-now.passes; is > was {
		out = append(out, fmt.Sprintf("%d of its tests fail, and %d did before", is, was))
	}
	return out
}

func sum(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b))[:16] }

var include = regexp.MustCompile(`(?m)^\s*#\s*include\s*"([^"]+)"`)

// scannerSum is of the scanner, all it includes, and the order of the tokens, as a
// port goes by their numbers.
func scannerSum(dir, subpath string, lang *ts.Language) (string, error) {
	if len(lang.ExternalSymbols) == 0 {
		return "", nil
	}
	var all bytes.Buffer
	for _, s := range lang.ExternalSymbols {
		fmt.Fprintln(&all, lang.SymbolNames[s])
	}
	src := filepath.Join(dir, subpath, "src")
	seen := map[string]bool{}
	var add func(file string) error
	add = func(file string) error {
		if seen[file] {
			return nil
		}
		seen[file] = true
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		all.Write(data)
		for _, m := range include.FindAllStringSubmatch(string(data), -1) {
			if strings.HasPrefix(m[1], "tree_sitter/") {
				continue // the same for all
			}
			at := filepath.Join(filepath.Dir(file), m[1])
			if _, err := os.Stat(at); err != nil {
				at = filepath.Join(src, m[1])
			}
			if err := add(at); err != nil {
				return err
			}
		}
		return nil
	}
	files, _ := filepath.Glob(filepath.Join(src, "scanner.c*")) // or .cc
	if len(files) == 0 {
		return "", fmt.Errorf("no scanner in %s", src)
	}
	for _, f := range files {
		if err := add(f); err != nil {
			return "", err
		}
	}
	return sum(all.Bytes()), nil
}

var declared = regexp.MustCompile(`(?m)^\s*"?licen[sc]e(?:\.text)?"?\s*[:=].*$`)

// licenceFiles returns the files of a grammar that have its licence.
func licenceFiles(dir, subpath string) []string {
	var out []string
	for _, at := range slices.Compact([]string{filepath.Join(dir, subpath), dir}) {
		for _, pattern := range []string{"LICEN[SC]E*", "COPYING*", "NOTICE*", "UNLICENSE*", "LICENSES/*"} {
			files, _ := filepath.Glob(filepath.Join(at, pattern))
			for _, f := range files {
				if i, err := os.Stat(f); err == nil && i.Mode().IsRegular() && !slices.Contains(out, f) {
					out = append(out, f)
				}
			}
		}
	}
	return out
}

// licenceSum is of those, and of what the package says that its licence is.
func licenceSum(dir, subpath string) (string, error) {
	var all bytes.Buffer
	for _, f := range licenceFiles(dir, subpath) {
		data, err := os.ReadFile(f)
		if err != nil {
			return "", err
		}
		name, _ := filepath.Rel(dir, f)
		fmt.Fprintf(&all, "%s\n%s\n", filepath.ToSlash(name), data)
	}
	for _, at := range slices.Compact([]string{filepath.Join(dir, subpath), dir}) {
		for _, f := range []string{"package.json", "Cargo.toml", "tree-sitter.json", "pyproject.toml"} {
			data, _ := os.ReadFile(filepath.Join(at, f)) // most have only some
			for _, line := range declared.FindAll(data, -1) {
				fmt.Fprintf(&all, "%s %s\n", f, bytes.TrimSpace(line))
			}
		}
	}
	return sum(all.Bytes()), nil
}

// changes returns a command that shows what is new in a grammar, after getting
// the commit that was used before.
func (g *grammarPin) changes(dir string) string {
	if g.Checked == "" || g.Checked == g.Rev { // it is new, or what is written down was changed
		return "see " + dir
	}
	if err := (pin{g.Git, g.Checked}).get(dir); err != nil {
		return fmt.Sprintf("see %s (%s is not to be had any more)", dir, g.Checked)
	}
	return fmt.Sprintf("git -C %s diff %.12s %.12s -- . ':!*parser.c' ':!*.json'", dir, g.Checked, g.Rev)
}

// update sets the revs of some grammars, or of all, to the newest there is, and
// writes them down.
func (s *sources) update(names []string) error {
	if len(names) == 0 {
		names = slices.Sorted(maps.Keys(s.Grammar))
	}
	for _, name := range names {
		g := s.Grammar[name]
		out, err := git("ls-remote", g.Git, "HEAD")
		if err != nil {
			// Its repository may be gone. What heka has goes on working.
			log.Printf("%s stays as it is: %v", name, err)
			continue
		}
		rev, _, _ := strings.Cut(out, "\t")
		if rev != "" && rev != g.Rev {
			log.Printf("%-20s %.12s to %.12s", name, g.Rev, rev)
			g.Rev = rev
		}
	}
	return s.write()
}
