package syntax

import (
	_ "embed"
	"os"
	"runtime/debug"
	"slices"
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
			// Lines that end with \r\n are no mistakes, but in ledger any blank at the end of one is,
			// and in vim they are in a script within a script.
			if tree.tree.RootNode().HasError() || name == "ledger" || name == "vim" {
				return
			}
			in := strings.ReplaceAll(src, "\n", "\r\n")
			if tree = l.Parse(text.New(in), nil, edit.ChangeSet{}); tree == nil || tree.tree.RootNode().HasError() {
				t.Errorf("%s has mistakes with \\r\\n: %.300q", name, in)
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

// What is below a line that is being typed keeps its colours. While the line makes no sense the
// parser takes any token, of which some scanners offered one that goes on to the end of the text.
func TestUnfinishedLine(t *testing.T) {
	const class = "\n    const a = await b(url);\n    for (const c of await a.json()) {\n      this.d.push(c.e);\n    }\n  }\n\n  <template>\n    <p>{{this.f}}</p>\n  </template>\n}\n"
	for _, c := range []struct{ lang, before, line, after string }{
		{"glimmer", "<h1>{{@a}}</h1>\n", `<p class="a {{if @b 'c'}}">{{@d}}</p>`, "\n<ul>\n  {{#each @e as |f|}}\n    <li class=\"g\">{{f.h}}</li>\n  {{/each}}\n</ul>\n"},
		{"gjs", "export default class A extends B {\n  d = [];\n\n  ", `async load(url, name = "x") {`, class},
		{"gts", "export default class A extends B {\n  d: string[] = [];\n\n  ", `async load(url: string, name = "x") {`, class},
		{"ripple", "import { track } from 'ripple';\n\n", `component A({ b, c }) {`, "\n  let d = track(b);\n  <p>{d}</p>\n}\n\nfunction e(f) {\n  const g = `h ${f}`;\n  return g;\n}\n"},
		{"spicedb", "definition user {}\n\n", "definition team {}", "\n\ndefinition a {\n  relation b: user | team#c\n  relation d: user\n  permission e = b\n}\n\ndefinition f {\n  relation g: user\n  permission h = g\n}\n"},
	} {
		coloured := func(line string) (n int) {
			s := c.before + line + c.after
			for _, x := range Lookup(c.lang).Parse(text.New(s), nil, edit.ChangeSet{}).Spans(len(c.before+line), len(s)) {
				n += len(strings.TrimSpace(s[x.From:x.To]))
			}
			return n
		}
		all, lost := coloured(c.line), []string{}
		for i := 1; i < len(c.line); i += 2 {
			if coloured(c.line[:i]) < all*7/10 {
				lost = append(lost, c.line[:i])
			}
		}
		if len(lost) > len(c.line)/10 {
			t.Errorf("%s: much of what comes next has no colours after %q", c.lang, lost)
		}
	}
}

// A tag is a name or nothing between two $, so that $1,$ is none.
func TestSQLTags(t *testing.T) {
	const statement = ";\nSELECT a FROM b;\n"
	for _, c := range []struct {
		before, after string
		quoted        bool
	}{
		{"INSERT INTO c VALUES ($1,$2)", "INSERT INTO c VALUES ($1,$2);\n", false},
		{"INSERT INTO c VALUES ($1||$2)", "INSERT INTO c VALUES ($1||$2);\n", false},
		{"INSERT INTO c VALUES ($1::int+$2)", "INSERT INTO c VALUES ($1::int+$2);\n", false},
		{"INSERT INTO c VALUES ($$", "$$);\n", true},
		{"INSERT INTO c VALUES ($a_1$", "$a_1$);\n", true},
		{"INSERT INTO c VALUES ($é$", "$é$);\n", true},
	} {
		src := c.before + statement + c.after
		tree := Lookup("sql").Parse(text.New(src), nil, edit.ChangeSet{})
		if scope := scopeOf(t, tree, src, "SELECT"); strings.HasPrefix(scope, "string") != c.quoted {
			t.Errorf("in %q SELECT is a %q", src, scope)
		}
	}
}

// What begins with ! in the settings of git is a command for the shell.
func TestGitCommands(t *testing.T) {
	const src = "[core]\n\ta = !not here\n[alias]\n\tst = status --short\n\tup = !fetch | less\n[credential]\n\thelper = !gh auth\n"
	tree := Lookup("git-config").Parse(text.New(src), nil, edit.ChangeSet{})
	for word, want := range map[string]string{"not": "string", "status": "string", "fetch": "function", "less": "function", "gh": "function"} {
		if got := scopeOf(t, tree, src, word); got != want {
			t.Errorf("%s is a %q, want %q", word, got, want)
		}
	}
}

// One mistake in CMake, such as a line that is being typed, leaves the colours below it as they are.
func TestMistakeInCMake(t *testing.T) {
	const good = "set(A 1)\nif(A)\n  message(STATUS \"hi ${A}\") # c\nendif()\n#[[ a\n) ]]\nset(B [=[ b\n]] ]=])\n"
	want := paint(Lookup("cmake").Parse(text.New(good), nil, edit.ChangeSet{}), 0, len(good))
	if !slices.Contains(want, "comment") {
		t.Fatalf("the colours are %q", want)
	}
	for _, mistake := range []string{")\n", "se\n", "set A 1)\n", "message(\"${A)\")\n", "]]\n", "[[ ]]\n"} {
		before := "project(x)\n" + mistake // without brackets, after which the scanner is right anyway
		s := before + good
		tree := Lookup("cmake").Parse(text.New(s), nil, edit.ChangeSet{})
		differ := 0
		for i, scope := range paint(tree, len(before), len(s)) {
			if scope != want[i] {
				differ++
			}
		}
		// The first command after it can be taken for a part of it.
		if first := strings.Index(good, "\n"); differ > first {
			t.Errorf("after %q %d of %d differ:\n%s", mistake, differ, len(good), tree.tree.RootNode().SExpr(tree.gram.lang))
		}
	}
}

// What the scanners do otherwise than those in C, which find no end or the wrong token there.
func TestScannerTokens(t *testing.T) {
	for _, c := range []struct{ lang, in string }{
		{"wikitext", "[[File:x.png|thumb|right side view]]\n"},
		{"wikitext", "[[File:x.png|right|thumb |100px|left]]\n"},
		{"wikitext", "[[File:x.png|frame of a door]]\n"},
		{"wikitext", "[[File:x.png|100px wide]]\n"},
		{"moonbit", "fn id() -> Int {\n  let f = 1;\n  f;\n  g\n}\n"},
		{"moonbit", "fn id() -> Int {\n  fo;\n  for x in y { f };\n  1\n}\n"},
		{"koka", "val x = r#\"a \"b\"\"#\nval y = 1\n"},
		{"koka", "val x = r##\"a\"#\"\"##\nval y = r\"\"\n"},
		{"c3", "<* hello **>\nfn void f() {}\n"},
		{"c3", "<* a * b\n@param c *>\nfn void f() {}\n"},
		{"svelte", "<script>let a = b<</script><p>hi</p>\n"},
		{"svelte", "<textarea>a<</textarea><p>hi</p>\n"},
		{"vue", "<template><p>a</p></template>\n<script>let a = b<</script>\n<style>a{}<</style>\n"},
		{"gjs", "const a = <template>a <</template>;\nlet b = 1;\n"},
		{"ink", strings.Repeat("- ", 254) + "a\n=== b ===\nc\n"},
	} {
		tree := Lookup(c.lang).Parse(text.New(c.in), nil, edit.ChangeSet{})
		if tree == nil {
			t.Errorf("%s: %.80q does not parse", c.lang, c.in)
			continue
		}
		if root := tree.tree.RootNode(); root.HasError() {
			t.Errorf("%s: %.80q is\n%.600s", c.lang, c.in, root.SExpr(tree.gram.lang))
		}
	}
}
