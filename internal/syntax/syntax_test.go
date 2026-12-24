package syntax

import (
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	ts "github.com/odvcencio/gotreesitter"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// scopeOf returns what the first place in src that has word in it is drawn as.
func scopeOf(t *testing.T, tree *Tree, src, word string) string {
	t.Helper()
	at := strings.Index(src, word)
	if at < 0 {
		t.Fatalf("no %q in the sample", word)
	}
	scope := ""
	for _, s := range tree.Spans(0, len(src)) {
		if s.From <= at && s.To > at {
			scope = s.Scope
		}
	}
	return scope
}

var samples = map[string]string{
	"go": `package main

// A comment.
import "fmt"

type shape interface{ Area(x int) float64 }

const limit = 42

func (s *thing) Run(name string) error {
	if len(name) > limit {
		fmt.Println("x\n", true)
	}
	return nil
}

func first[Item any](all []Item) Item { return all[0] }
`,
	"systemverilog": "`include \"defs.svh\"\n" + `module adder #(parameter int Width = 8) (
  input  logic clk_i,
  output logic [Width-1:0] sum_o
);
  // a comment
  localparam int Depth = 4;
  typedef enum logic { Idle, Busy } state_e;
  fifo_sync #(.Deep(Depth)) u_fifo (.clk_i(clk_i));
  always_ff @(posedge clk_i) begin
    if (sum_o == 8'hff) $display("done %0d", 12);
    sum_o <= pkg::next(sum_o);
  end
  function automatic int twice(int value); return 2 * value; endfunction
endmodule
`,
	"toml":     "# note\n[table]\nkey = \"text\"\nnumber = 12\nflag = true\n",
	"yaml":     "# note\nkey: text\nlist:\n  - 12\n  - true\n  - \"quoted\"\n",
	"json":     `{"key": "text", "number": 12, "flag": true}` + "\n",
	"tcl":      "# note\nproc greet {name} {\n  set x 12\n  puts \"hi $name\"\n  if {$x > 3} { return 1 }\n}\n",
	"bash":     "#!/bin/bash\n# note\nname=\"value\"\nif [ -n \"$name\" ]; then\n  echo \"hi\" | grep -q h\nfi\ngreet() { return 0; }\n",
	"markdown": "# Title\n\nSome *slanted* and **heavy** text, and `code`.\n\n```go\nfunc main() {}\n```\n\n- item [link](http://x.y)\n",
}

func TestHighlights(t *testing.T) {
	for lang, words := range map[string]map[string]string{
		"go": {
			"package": "keyword.control.import", "// A": "comment", "\"fmt\"": "string", "Area": "function.method",
			"limit": "constant", "42": "constant.numeric.integer", "Run": "function.method", "Println": "function.method",
			"\\n": "constant.character.escape", "true": "constant.builtin.boolean", "error": "type.builtin", "len": "function.builtin",
			"Item": "type.parameter", "Item {": "type",
		},
		"systemverilog": {
			"`include": "keyword.directive", "module": "keyword", "adder": "function", "Width": "constant", "8)": "constant.numeric",
			"logic": "type", "// a": "comment", "Depth": "constant", "state_e": "type", "Idle": "constant", "fifo_sync": "type",
			"Deep": "variable.other.member", "u_fifo": "variable", "always_ff": "keyword", "posedge": "keyword",
			"$display": "function.builtin", "\"done": "string", "pkg": "namespace", "twice": "function", "12)": "constant.numeric",
		},
		"toml":     {"# note": "comment", "table": "type", "key": "variable.other.member", "\"text": "string", "12": "constant.numeric.integer", "true": "constant.builtin.boolean"},
		"yaml":     {"# note": "comment", "key": "variable.other.member", "text": "string", "12": "constant.numeric.integer", "true": "constant.builtin.boolean", "\"quoted": "string"},
		"json":     {"\"key": "variable.other.member", "\"text": "string", "12": "constant.numeric", "true": "constant.builtin.boolean"},
		"tcl":      {"# note": "comment", "proc": "keyword.function", "set": "keyword", "\"hi": "string", "if": "keyword.control.conditional"},
		"bash":     {"# note": "comment", "name=": "variable", "\"value": "string", "if": "keyword.control.conditional", "echo": "function.builtin", "grep": "function"},
		"markdown": {"Title": "markup.heading.1", "slanted": "markup.italic", "heavy": "markup.bold", "code": "markup.raw.inline", "func": "keyword.function", "http": "markup.link.url", "- item": "markup.list.unnumbered"},
	} {
		l := Lookup(lang)
		src := samples[lang]
		tree := l.Parse(text.New(src), nil, edit.ChangeSet{})
		if tree == nil {
			t.Errorf("%s does not parse", lang)
			continue
		}
		for word, want := range words {
			if got := scopeOf(t, tree, src, word); got != want {
				t.Errorf("%s: %q is %q, want %q", lang, word, got, want)
			}
		}
	}
}

// Every language must load, with all of its queries.
func TestLanguagesLoad(t *testing.T) {
	for _, l := range languages {
		g, err := l.open()
		if err != nil {
			t.Errorf("%s: %v", l.Name, err)
		} else if g.highlights == nil {
			t.Errorf("%s has no highlights", l.Name)
		}
	}
}

// Nothing tells when a query asks for a language that heka does not have: the text only stays as
// it is.
func TestInjectedLanguages(t *testing.T) {
	asked := regexp.MustCompile(`#set! injection\.language "([^"]*)"`)
	files, err := fs.Glob(queries, "queries/*/injections.scm")
	if err != nil || len(files) < 100 {
		t.Fatalf("there are %d files, %v", len(files), err)
	}
	for _, file := range files {
		src, err := queries.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range asked.FindAllSubmatch(src, -1) {
			if Lookup(string(m[1])) == nil {
				t.Errorf("%s asks for %q", file, m[1])
			}
		}
	}
}

// What is drawn of a part must be what is drawn there of the whole.
func TestSpansOfPart(t *testing.T) {
	for lang, src := range samples {
		tree := Lookup(lang).Parse(text.New(src), nil, edit.ChangeSet{})
		whole := paint(tree, 0, len(src))
		for from := 0; from < len(src); from += 7 {
			to := min(from+25, len(src))
			if got := paint(tree, from, to); !slices.Equal(got, whole[from:to]) {
				t.Errorf("%s: %d to %d differ\n got %q\nwant %q", lang, from, to, got, whole[from:to])
				break
			}
		}
	}
}

// paint returns the scope of each byte.
func paint(t *Tree, from, to int) []string {
	out := make([]string, to-from)
	for _, s := range t.Spans(from, to) {
		for i := s.From; i < s.To; i++ {
			out[i-from] = s.Scope
		}
	}
	return out
}

// Parsing after an edit has to give what parsing afresh gives.
func TestIncremental(t *testing.T) { testIncremental(t, samples) }

func testIncremental(t *testing.T, samples map[string]string) {
	inserts := []string{"x", "(", ")", "{", "}", "\"", "\n", " ", "// ", "# ", "漢", "if ", "*", "`"}
	for lang, src := range samples {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			l := Lookup(lang)
			r := rand.New(rand.NewPCG(1, 2))
			src = strings.Repeat(src, 3)
			now := text.New(src)
			tree := l.Parse(now, nil, edit.ChangeSet{})
			bad, edits := 0, 100
			if !l.reuses {
				edits = 5 // each is a fresh parse anyway
			}
			for range edits {
				var changes []edit.Change
				at := 0
				for range 1 + r.IntN(2) {
					if at = now.NextGrapheme(at + r.IntN(now.Len()-at+1)); at >= now.Len() {
						break
					}
					to := at
					if r.IntN(3) == 0 {
						to = now.NextGrapheme(at)
					}
					changes = append(changes, edit.Change{From: at, To: to, Text: inserts[r.IntN(len(inserts))]})
					at = to
				}
				c, err := edit.NewChangeSet(now.Len(), changes...)
				if err != nil {
					t.Fatal(err)
				}
				before := paint(tree, 0, now.Len())
				next := c.Apply(now)
				got := l.Parse(next, tree, c)
				want := l.Parse(next, nil, edit.ChangeSet{})
				if (got == nil) != (want == nil) {
					t.Fatalf("%s: one parses and the other does not", lang)
				}
				if got == nil {
					continue
				}
				if !slices.Equal(paint(got, 0, next.Len()), paint(want, 0, next.Len())) {
					bad++
				}
				if !slices.Equal(before, paint(tree, 0, now.Len())) {
					t.Fatalf("%s: parsing changed the old tree", lang)
				}
				if r.IntN(10) == 0 { // and start again, or it is all errors
					now, tree = text.New(src), l.Parse(text.New(src), nil, edit.ChangeSet{})
				} else {
					now, tree = next, got
				}
			}
			if bad > 0 {
				t.Errorf("%s: %d of %d edits give something else than a fresh parse", lang, bad, edits)
			}
		})
	}
}

const awkwardYAML = "%YAML 1.2\n---\n? a\n: b\n? - x\n  - y\n: {k: v, \"q\": [1, 2]}\na: &x !!map\n  b: |\n    text\n     more\n\n    end\n" +
	"  c: >-\n    folded\n  \"quoted key\": 'over\n    lines'\n  - - 1\n    - k: 2\n      l: *x\nplain over\n  lines\nkey with spaces : v # note\n\n# note\n" +
	"\tt: 1\n[a, b]: c\n- d: e\n  f:\n  - g\n...\n---\nh: \"i\\\n  j\"\n"

// The grammar for long texts finds the same as the other, and also after the line where that one stops.
func TestLongYAML(t *testing.T) {
	l := Lookup("yaml")
	g := l.get()
	parse := func(lang *ts.Language, src string) string {
		tree, err := ts.NewParser(lang).Parse([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		return tree.RootNode().SExpr(lang)
	}
	const signs = "\n -:#?|'\"[{,}]a&*!"
	r := rand.New(rand.NewPCG(5, 9))
	before := strings.Repeat("a: 1\n", 2030) // for its own way to count rows to begin in what follows
	for i := range 40 {
		src := []byte(awkwardYAML + samples["yaml"])
		for range i % 7 {
			at := r.IntN(len(src))
			if r.IntN(2) == 0 {
				src = slices.Delete(src, at, min(at+1+r.IntN(4), len(src)))
			} else {
				src = slices.Insert(src, at, signs[r.IntN(len(signs))])
			}
		}
		if got, want := parse(g.long(), before+string(src)), parse(g.lang, before+string(src)); got != want {
			t.Fatalf("%q gives\n%s, want\n%s", src, got[len(got)*9/10:], want[len(want)*9/10:])
		}
	}

	const unit = "a:\n  - 1\n  - 2\n" // it depends on what is in line 32,768 whether the other one stops
	short := text.New(strings.Repeat(unit, 10))
	tree := l.Parse(short, nil, edit.ChangeSet{})
	spans := tree.Spans(0, len(unit))
	if len(spans) == 0 {
		t.Fatal("the sample has no colours")
	}
	// As if all of it was put in, and then taken out again.
	more := strings.Repeat(unit, 70000/3)
	put, _ := edit.NewChangeSet(short.Len(), edit.Change{From: short.Len(), To: short.Len(), Text: more})
	long := put.Apply(short)
	tree = l.Parse(long, tree, put)
	at := long.Len() - len(unit)
	last := tree.Spans(at, long.Len())
	for i := range last {
		last[i].From, last[i].To = last[i].From-at, last[i].To-at
	}
	if !slices.Equal(last, spans) {
		t.Errorf("at the end there are %v, want %v", last, spans)
	}
	out, _ := edit.NewChangeSet(long.Len(), edit.Change{From: short.Len(), To: long.Len()})
	tree = l.Parse(out.Apply(long), tree, out)
	if got := tree.Spans(0, len(unit)); !slices.Equal(got, spans) || tree.long {
		t.Errorf("short again it gives %v, want %v", got, spans)
	}
}

func TestDetect(t *testing.T) {
	for _, c := range [][3]string{
		{"/a/b.go", "", "go"}, {"x.svh", "", "systemverilog"}, {"x.v", "", "systemverilog"}, {"README.md", "", "markdown"},
		{"run", "#!/bin/sh -e", "bash"}, {"run", "#!/usr/bin/env bash", "bash"}, {"run", "#!/usr/bin/env -S bash -e", "bash"},
		{"run", "#!/usr/bin/tclsh8.6", "tcl"}, {"run", "#!/usr/bin/python3", "python"}, {"run", "#!/usr/bin/nothing", ""}, {"run", "#!", ""}, {"", "", ""}, {".bashrc", "", "bash"},
		{"/a/Makefile", "", "make"}, {"/a/CMakeLists.txt", "", "cmake"}, {"a.txt", "", ""}, {"/a/.git/config", "", "git-config"}, {"/a/config", "", ""},
		{"Dockerfile", "", "dockerfile"}, {"docker-compose.yml", "", "yaml"}, {"a.py", "", "python"}, {"a.rs", "", "rust"}, {"a.c", "", "c"}, {"a.tsx", "", "tsx"},
		{"a.pl", "use strict;", "perl"}, {"a.pl", "#!/usr/bin/perl -w", "perl"}, {"a.pl", "#!/usr/bin/env swipl", "prolog"}, {"a.pl", "#!/bin/sh", "perl"},
		{"a.fs", "module A", "fsharp"}, {"a.fth", "", "forth"}, {"a.cl", "", "opencl"}, {"a.cl", "#!/usr/bin/sbcl --script", "common-lisp"}, {"a.inc", "", "php"},
		{"a.blade.php", "", "blade"}, {"a.php", "", "php"}, {"a.pkr.hcl", "", "packer"}, {"a.hcl", "", "hcl"}, {"docker-bake.hcl", "", "docker-bake"}, {".json", "", "json"},
	} {
		got := ""
		if l := Detect(c[0], c[1]); l != nil {
			got = l.Name
		}
		if got != c[2] {
			t.Errorf("%s with %q is %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// Where two languages have the same ending a person has to say which one counts.
func TestTied(t *testing.T) {
	first := map[string]*Language{}
	for _, l := range languages {
		for _, p := range l.files {
			if other := first[p]; other == nil {
				first[p] = l
			} else if other != l && tied[p] == "" {
				t.Errorf("%s is for %s and %s: tied has to have it", p, other.Name, l.Name)
			}
		}
	}
	for p, name := range tied {
		if l := Lookup(name); l == nil || !slices.Contains(l.files, p) {
			t.Errorf("%s has no %s", name, p)
		}
	}
}

// Set HEKA_CORPUS to a directory of sources to parse all of it.
func TestCorpus(t *testing.T) {
	dir := os.Getenv("HEKA_CORPUS")
	if dir == "" {
		t.Skip("HEKA_CORPUS is not set")
	}
	n := map[string]int{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		l := Detect(p, "")
		if l == nil {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		tree := l.Parse(text.New(string(src)), nil, edit.ChangeSet{})
		if tree == nil {
			t.Errorf("%s does not parse", p)
			return nil
		}
		tree.Spans(0, len(src))
		n[l.Name]++
		return nil
	})
	t.Log(n)
}

func BenchmarkParse(b *testing.B) {
	for _, lang := range []string{"go", "systemverilog", "markdown"} {
		l := Lookup(lang)
		src := text.New(strings.Repeat(samples[lang], 200))
		c, _ := edit.NewChangeSet(src.Len(), edit.Change{From: src.Len() / 2, To: src.Len() / 2, Text: " "})
		next := c.Apply(src)
		tree := l.Parse(src, nil, edit.ChangeSet{})
		b.Run(fmt.Sprintf("%s/edit/%dlines", lang, src.Lines()), func(b *testing.B) {
			for b.Loop() {
				l.Parse(next, tree, c)
			}
		})
		b.Run(lang+"/spans", func(b *testing.B) {
			mid := src.Lines() / 2
			for b.Loop() {
				tree.Spans(src.LineStart(mid), src.LineStart(mid+60))
			}
		})
	}
}

// Whether it was looked up before makes no difference.
func TestLookupAgain(t *testing.T) {
	for _, name := range []string{"go", "Golang", "sh", "hbs", "no such language", "typescriptreact"} {
		want := lookup(strings.ToLower(name))
		for range 2 {
			if got := Lookup(name); got != want {
				t.Errorf("%s is %v, want %v", name, got, want)
			}
		}
	}
	for i := range 3 * maxFound {
		Lookup(strings.Repeat("x", i%50) + strconv.Itoa(i))
	}
	if n := len(found.byName); n > maxFound {
		t.Errorf("%d names are kept", n)
	}
}

func BenchmarkLookup(b *testing.B) {
	for b.Loop() {
		Lookup("hbs")
		Lookup("no-such-language")
	}
}

// The arguments of a macro of Rust are a language of their own, which has Rust in it again.
// What is seen of a text is the same wherever the view begins, also with a part in another language
// that has such a part in it.
func TestLayersFromAnyLine(t *testing.T) {
	for lang, s := range map[string]string{
		"rust":     "fn main() {\n    println!(\n        \"{} {}\",\n        // c\n        a[0],\n        /* d\n */ (b),\n        \"{b}\"\n    );\n    f(1);\n}\n",
		"html":     "<p>\n<script>\nlet a = [\n  // b\n  /re(g)/,\n  f(1),\n]\n</script>\n<style>\np {\n  /* c */\n  top: 1px\n}\n</style>\n",
		"markdown": "# a\n\n```rust\nfn f() {\n    g!(\n        // c\n        1,\n    );\n}\n```\n\n- [b](c)\n",
	} {
		tree := Lookup(lang).Parse(text.New(s), nil, edit.ChangeSet{})
		all, brackets := paint(tree, 0, len(s)), tree.Brackets(0, len(s))
		if len(tree.inner) == 0 || len(brackets) == 0 {
			t.Fatalf("%s: %d layers and %d brackets", lang, len(tree.inner), len(brackets))
		}
		for from := range s {
			if from > 0 && s[from-1] != '\n' {
				continue
			}
			if got := paint(tree, from, len(s)); !slices.Equal(got, all[from:]) {
				t.Errorf("%s: from %.20q on it is\n%q, want\n%q", lang, s[from:], got, all[from:])
			}
			want := slices.DeleteFunc(slices.Clone(brackets), func(b Bracket) bool { return b.At < from })
			if got := tree.Brackets(from, len(s)); !slices.Equal(got, want) {
				t.Errorf("%s: from %.20q on there are brackets %v, want %v", lang, s[from:], got, want)
			}
		}
	}
}

func TestLayersInLayers(t *testing.T) {
	var layers func(t *Tree) int
	layers = func(t *Tree) int {
		most := 0
		for _, l := range t.inner {
			most = max(most, layers(l.tree))
		}
		return most + 1
	}
	nested := func(n int) (*Tree, string) {
		s := "fn main() { let x = " + strings.Repeat(`format!("{}", `, n) + "'x'" + strings.Repeat(")", n) + "; }\n"
		return Lookup("rust").Parse(text.New(s), nil, edit.ChangeSet{}), s
	}
	tree, s := nested(3)
	at := strings.Index(s, "'x'")
	if !slices.ContainsFunc(tree.Spans(at, at+3), func(s Span) bool { return s.Scope == "constant.character" }) {
		t.Errorf("what is in three of them is %v", tree.Spans(at, at+3))
	}
	if tree, _ := nested(100); layers(tree) != maxLayers+1 {
		t.Errorf("100 of them are %d layers", layers(tree))
	}
}
