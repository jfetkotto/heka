package syntax

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// The comments on neighbouring lines are one, also where those are found that are on one of them
// or between two.
func TestCommentRuns(t *testing.T) {
	for _, lang := range []string{"go", "systemverilog", "tcl", "bash", "c", "cpp", "rust", "python", "javascript", "lua", "fish", "twig", "kdl", "eiffel", "nim", "elixir", "ruby", "yaml", "erlang", "clojure"} {
		l := Lookup(lang)
		before, after := l.Comment()
		if before == "" {
			before, after = l.BlockComment()
		}
		line := func(s string) string { return strings.TrimRight(before+" "+s+" "+after, " ") }
		s := line("one") + "\n    " + line("two") + "\n\n" + line("three") + "\n"
		run := s[:strings.Index(s, "\n\n")]
		tree := l.Parse(text.New(s), nil, edit.ChangeSet{})
		if tree == nil {
			t.Fatalf("%s: there is no tree", lang)
		}
		var around, inside []string
		for _, o := range tree.Objects("comment", 0, len(s)) {
			around, inside = append(around, s[o.From:o.To]), append(inside, s[o.InsideFrom:o.InsideTo])
		}
		if want := []string{run, run, line("three")}; !slices.Equal(around, want) {
			t.Errorf("%s has the comments %q, want %q", lang, around, want)
		}
		if want := []string{line("one"), line("two"), line("three")}; !slices.Equal(inside, want) {
			t.Errorf("%s has %q in the comments, want %q", lang, inside, want)
		}
		for at := range len(s) {
			objects := tree.Objects("comment", at, at)
			here := slices.ContainsFunc(objects, func(o Object) bool { return s[o.From:o.To] == run })
			if want := at < len(run); here != want {
				t.Errorf("%s: at %d of %q there are %v", lang, at, s, objects)
				break
			}
		}
	}
}

// What a comment documents is what comes right after it, or after the others that it is with.
func TestDocumentation(t *testing.T) {
	for _, c := range []struct{ lang, src, want string }{
		{"go", "// a\n\n// b\npackage p\n\n// c\nimport \"x\"\n\n// d\n// e\n\n/* f */\nfunc g() {\n\t// h\n\tvar i int // j\n}\n\n// k\ntype l int\n\n// m\n", "// a,// b,// d,// e,/* f */,// k"},
		{"templ", "package p\n\n// a\nimport \"x\"\n\n// b\n// c\nfunc d() {\n\t// e\n\tvar f int\n}\n\n// g\ntempl h() {\n\t<p>i</p>\n}\n", "// b,// c"},
		{"crystal", "# a\n\n# b\nclass C\n  # d\n  # e\n  def f(x)\n    # g\n    x + 1\n  end\n  # h\nend\n# i\nputs 1\n", "# a,# b,# d,# e"},
		{"nu", "# a\n# b\ndef f [] {\n  # c\n  ls\n}\n# d\nls\n", "# a,# b"},
	} {
		tree := Lookup(c.lang).Parse(text.New(c.src), nil, edit.ChangeSet{})
		find := func(from, to int) (out []string) {
			for _, s := range tree.Spans(from, to) {
				if strings.HasSuffix(s.Scope, ".documentation") {
					out = append(out, c.src[s.From:s.To])
				}
			}
			return out
		}
		if got := strings.Join(find(0, len(c.src)), ","); got != c.want {
			t.Errorf("%s has documentation in %q, want %q", c.lang, got, c.want)
		}
		// Also if what they document is out of sight.
		for doc := range strings.SplitSeq(c.want, ",") {
			at := strings.Index(c.src, doc)
			if got := find(at, at+len(doc)); !slices.Equal(got, []string{doc}) {
				t.Errorf("%s: only %q has %q", c.lang, doc, got)
			}
		}
	}
}

// Each line of a long comment is one more node, and all that is made of them goes through them
// once and not once for each.
func TestLongComments(t *testing.T) {
	for _, c := range []struct{ lang, before, line, after string }{
		{"go", "package p\n\n", "// a\n", "func f() {}\n"},
		{"go", "package p\n\nfunc f() {\n", "// a\n", "}\n"},
		{"templ", "package p\n\n", "// a\n", "func f() {}\n"},
		{"systemverilog", "module m;\n", "// a\n", "endmodule\n"},
		{"tcl", "proc f {} {\n", "# a\n", "}\n"},
		{"crystal", "", "# a\n", "def f\nend\n"},
		{"nu", "", "# a\n", "def f [] { ls }\n"},
		{"ink", "== a ==\nb\n", "// a\n", "c\n"},
		{"c", "", "// a\n", "int f(void);\n"},
		{"python", "", "# a\n", "x = 1\n"},
		{"rust", "", "/// a\n", "fn f() {}\n"},
	} {
		n := 4000
		if c.lang == "ink" {
			n = 1500 // its scanner reads the rest of them at each
		}
		s := c.before + strings.Repeat(c.line, n) + c.after
		run := Fold{len(c.before), len(c.before) + n*len(c.line) - 1}
		mid := len(c.before) + n/2*len(c.line)
		short := Lookup(c.lang).Parse(text.New(c.before+c.line+c.after), nil, edit.ChangeSet{})
		short.Spans(0, 1) // the first time takes longer
		short.Objects("comment", 0, 1)
		began := time.Now()
		tree := Lookup(c.lang).Parse(text.New(s), nil, edit.ChangeSet{})
		if tree == nil {
			t.Fatalf("%s: there is no tree", c.lang)
		}
		for range 5 {
			if spans := tree.Spans(mid, mid+40*len(c.line)); len(spans) < 40 {
				t.Errorf("%s: 40 lines have the colours %v", c.lang, spans)
			}
		}
		if got := tree.Objects("comment", mid, mid); len(got) == 0 || len(got) > 2 || got[0].From != run.From || got[0].To != run.To {
			t.Errorf("%s: in the middle there is %v, want what goes from %d to %d", c.lang, got, run.From, run.To)
		}
		if got := tree.Objects("comment", 0, len(s)); len(got) != n {
			t.Errorf("%s has %d comments", c.lang, len(got))
		}
		if !slices.Contains(tree.Folds(nil), run) {
			t.Errorf("%s: they are not folded together", c.lang)
		}
		if open := strings.LastIndexByte(c.before, '{'); open >= 0 {
			if to, ok := tree.Match(open); !ok || to != strings.LastIndexByte(s, '}') {
				t.Errorf("%s: the bracket around them goes with %d, %v", c.lang, to, ok)
			}
		}
		if took := time.Since(began); took > 12*time.Second {
			t.Errorf("%s takes %v", c.lang, took)
		}
	}
}

// No query looks for all the comments in a row, as with (comment)+: for each of them it compares
// those before. comments.go finds the others beside one.
func TestQueriesLookForOneComment(t *testing.T) {
	repeated := regexp.MustCompile(`comment\w*\)\s*[+*]\s*@|\][+*]\s*@comment`)
	err := fs.WalkDir(queries, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".scm") {
			return err
		}
		b, err := fs.ReadFile(queries, path)
		if at := repeated.Find(b); at != nil {
			t.Errorf("%s has %q", path, at)
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}

// What is found at one place has all that is there of what is found in the whole text, and nothing
// that is elsewhere, however long the list is that it is in.
func TestObjectsAtOnePlace(t *testing.T) {
	imported := samplesOfImported(t)
	for name, s := range map[string]string{
		"json":   "[\n" + strings.Repeat("  {\"a\": 1, \"b\": [2, 3]},\n", 300) + "  {}\n]\n",
		"python": "x = [" + strings.Repeat("(1, {2, 3}), ", 300) + "]\n",
		"go":     "package p\n\nvar x = []int{" + strings.Repeat("1, 2, ", 300) + "}\n",
		"ink":    strings.Repeat(imported["ink"], 5),
		"ruby":   strings.Repeat(imported["ruby"], 5),
	} {
		tree := Lookup(name).Parse(text.New(s), nil, edit.ChangeSet{})
		for _, kind := range []string{"function", "class", "parameter", "entry", "comment"} {
			all := tree.Objects(kind, 0, len(s))
			for at := 1; at < len(s); at += max(len(s)/40, 1) {
				here := tree.Objects(kind, at, at+1)
				if i := slices.IndexFunc(here, func(o Object) bool { return o.From > at+1 || o.To < at }); i >= 0 {
					t.Errorf("%s: at %d there is a %s from %d to %d", name, at, kind, here[i].From, here[i].To)
				}
				for _, o := range all {
					if o.From <= at && at < o.To && !slices.Contains(here, o) {
						t.Errorf("%s: at %d there is no %s from %d to %d", name, at, kind, o.From, o.To)
					}
				}
			}
		}
	}
}
