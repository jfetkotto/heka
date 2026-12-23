package syntax

import (
	_ "embed"
	"os"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

//go:embed testdata/samples.txt
var importedSamples string

// TestSources finds a change of sources.toml without a run of ./import.
func TestSources(t *testing.T) {
	data, err := os.ReadFile("sources.toml")
	if err != nil {
		t.Fatal(err)
	}
	var from struct {
		Grammar map[string]struct{ Rev, Checked, Licence string }
	}
	if err := toml.Unmarshal(data, &from); err != nil {
		t.Fatal(err)
	}
	for name, g := range from.Grammar {
		if g.Rev == "" || g.Rev != g.Checked {
			t.Errorf("%s is to be at %q, but what is converted is %q", name, g.Rev, g.Checked)
		}
		if g.Licence == "" || strings.Contains(g.Licence, "GPL") {
			t.Errorf("%s cannot be in heka under the licence %q", name, g.Licence)
		}
		if _, err := convertedTables.ReadFile("converted/" + name + ".bin"); err != nil {
			t.Error(err)
		}
	}
}

// samplesOfImported returns a few lines in each of the imported languages.
func samplesOfImported(t *testing.T) map[string]string {
	out := map[string]string{}
	for part := range strings.SplitSeq("\n"+importedSamples, "\n=== ") {
		if name, src, ok := strings.Cut(part, " ===\n"); ok {
			out[name] = src + "\n"
		}
	}
	for _, l := range imported {
		if out[l.Name] == "" {
			t.Errorf("there is no sample of %s", l.Name)
		}
	}
	return out
}

func TestImported(t *testing.T) {
	for name, src := range samplesOfImported(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := Lookup(name)
			if l == nil || l.Name != name {
				t.Errorf("%s is not what its name finds", name)
				return
			}
			start := time.Now()
			tree := l.Parse(text.New(src), nil, edit.ChangeSet{})
			// A limit means nothing with the race detector, which runs them all at once on CI.
			if d := time.Since(start); d > 20*time.Second && !raceDetector {
				t.Errorf("%s takes %v to load, a query may be too hard", name, d)
			}
			if tree == nil {
				t.Errorf("%s does not parse", name)
				return
			}
			if len(tree.Spans(0, len(src))) == 0 && len(src) > 2 && name != "git-notes" && name != "djot" { // those are all text
				t.Errorf("%s: nothing has a colour in %q", name, src)
			}
			for _, kind := range []string{"function", "class", "parameter", "comment", "entry", "test"} {
				tree.Objects(kind, 0, len(src))
			}
		})
	}
}

func TestImportedIncremental(t *testing.T) { testIncremental(t, samplesOfImported(t)) }

// Servers have names of their own for some languages.
func TestID(t *testing.T) {
	for name, want := range map[string]string{"bash": "shellscript", "tsx": "typescriptreact", "c-sharp": "csharp", "go": "go", "python": "python"} {
		if got := Lookup(name).ID(); got != want || Lookup(want) != Lookup(name) {
			t.Errorf("%s is %q to a server, want %q", name, got, want)
		}
	}
}

// Brackets, strings and comments in each other must not take a call each, as Go ends the
// process when its stack is full. What takes too long to parse has no structure, however
// much of it there is.
func TestDeepNesting(t *testing.T) {
	was := parseLimit
	stack := debug.SetMaxStack(2 << 20) // for less text to be enough
	t.Cleanup(func() { parseLimit = was; debug.SetMaxStack(stack) })
	for _, c := range []struct{ lang, start, part string }{
		{"vento", "{{ ", "(["},
		{"svelte", "{a+", "`${"},
		{"gren", "module A exposing (..)\n", "{-"},
	} {
		l := Lookup(c.lang)
		parseLimit = was
		l.Parse(text.New(c.start), nil, edit.ChangeSet{}) // so that it is loaded
		parseLimit = 100 * time.Millisecond
		began := time.Now()
		l.Parse(text.New(c.start+strings.Repeat(c.part, 40_000)), nil, edit.ChangeSet{})
		if took := time.Since(began); took > 15*time.Second {
			t.Errorf("%s takes %v", c.lang, took)
		}
	}
}
