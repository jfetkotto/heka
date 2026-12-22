package editor

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/text"
)

func TestReflow(t *testing.T) {
	const code = "nothing" // for a language that is not known
	for _, c := range []struct{ name, lang, in, keys, want string }{
		{"text", code, "one two three four five\nsix\n", ":reflow 14<ret>", "one two three\nfour five six\n"},
		{"only the paragraph", code, "one two three four\n\nfive six seven\n", ":reflow 10<ret>", "one two\nthree four\n\nfive six seven\n"},
		{"selected", code, "one two three four\n\nfive six seven\n", "%:reflow 10<ret>", "one two\nthree four\n\nfive six\nseven\n"},
		{"count", code, "one two three four\n", "10gq", "one two\nthree four\n"},
		{"long word", code, "a abcdefghijklmnop b\n", "10gq", "a\nabcdefghijklmnop\nb\n"},
		{"spaces", code, "a    b\n", "10gq", "a b\n"},
		{"wide", code, "漢字 漢字 漢字\n", "10gq", "漢字 漢字\n漢字\n"},
		{"CRLF", code, "one two three\r\nfour\r\n", "10gq", "one two\r\nthree four\r\n"},
		{"no ending", code, "one two three", "10gq", "one two\nthree"},
		{"indented", code, "  one two three\n  four\n", "12gq", "  one two\n  three four\n"},
		{"list", code, "- one two three\n  four\n- five\n", "%12gq", "- one two\n  three four\n- five\n"},
		{"numbers", code, "10. one two three\n", "%12gq", "10. one two\n    three\n"},
		{"no new list", code, "one two - three 4. five\n", "10gq", "one two -\nthree 4.\nfive\n"},
		{"quote", "markdown", "> one two three\n> four\n", "12gq", "> one two\n> three four\n"},
		{"fence", "markdown", "one two three\n```\na b c d e f g h\n```\none two three\n", "%10gq", "one two\nthree\n```\na b c d e f g h\n```\none two\nthree\n"},
		{"table", "markdown", "one two three\n\n| a | b | c | d |\n|---|---|\n", "%10gq", "one two\nthree\n\n| a | b | c | d |\n|---|---|\n"},
		{"heading", "markdown", "# one two three four\none\ntwo\n", "%10gq", "# one two three four\none two\n"},
		{"code", "markdown", "one\n\n    a b c d e f g h\n", "%10gq", "one\n\n    a b c d e f g h\n"},
		{"in a list", "markdown", "- one\n\n  two three four\n", "%12gq", "- one\n\n  two three\n  four\n"},
		{"line break", "markdown", "one  \ntwo\nthree\n", "%20gq", "one  \ntwo three\n"},
		{"settings", "markdown", "---\na: b\nc: d\n---\none\ntwo\n", "%20gq", "---\na: b\nc: d\n---\none two\n"},
		{"comment", "go", "x()\n\t// one two #[t|]#hree\n\t// four\nx()\n", "12gq", "x()\n\t// one\n\t// two\n\t// three\n\t// four\nx()\n"},
		{"all of the comment", "go", "// one two three\n//\n// #[f|]#our five six\n", "12gq", "// one two\n// three\n//\n// four five\n// six\n"},
		{"code in a comment", "go", "// one two three\n//\n//\ta  b c d e f g\n//\n// - one two\n", "%11gq", "// one two\n// three\n//\n//\ta  b c d e f g\n//\n// - one\n//   two\n"},
		{"between code", "go", "a := b + c + d\n// one two three\nb()\n", "%12gq", "a := b + c + d\n// one two\n// three\nb()\n"},
		{"another sign", "systemverilog", "/// one two three\n// one two three\n", "%12gq", "/// one two\n/// three\n// one two\n// three\n"},
		{"directive", "go", "//go:build linux && amd64\n\n// one\n// two\n", "%20gq", "//go:build linux && amd64\n\n// one two\n"},
		{"drawn line", "systemverilog", "////////////////\n// one two three\n////////////////\n", "%12gq", "////////////////\n// one two\n// three\n////////////////\n"},
		{"code that is out", "go", "// one\n//f(a,  b)\n//g()\n// two\n// three\n", "%20gq", "// one\n//f(a,  b)\n//g()\n// two three\n"},
		{"notes", "go", "// one\n// two\n// TODO: three\n// four\n", "%30gq", "// one two\n// TODO: three four\n"},
		{"no spaces", "go", "//one\n//two\n", "%20gq", "//one two\n"},
		{"stars", "c", "/**\n * one two #[t|]#hree\n * @param a b\n * @param b\n */\n", "12gq", "/**\n * one two\n * three\n * @param a\n * b\n * @param b\n */\n"},
		{"python", "python", "    # one two three\n", "14gq", "    # one two\n    # three\n"},
		{"undo", code, "one two three\n", "10gqu", "one two three\n"},
		{"repeat", code, "one two three\n\none two three\n", "10gqjjj.", "one two\nthree\n\none two\nthree\n"},
	} {
		in := c.in
		if !strings.Contains(in, "#[") {
			in = "#[" + in[:1] + "|]#" + in[1:]
		}
		e := newTest(t, in)
		if c.lang != code {
			e = newTestIn(t, c.lang, in)
		}
		feed(t, e, c.keys)
		if got := e.view.doc.text.String(); got != c.want {
			t.Errorf("%s gives\n%s, want\n%s", c.name, got, c.want)
		}
	}
}

func TestReflowSays(t *testing.T) {
	for _, c := range [][3]string{
		{"go", "#[x|]# := 1\n", "no comment here"},
		{"markdown", "#[\n|]#\n", "no text here"},
		{"markdown", "```\n#[a|]# b\n```\n", "no text here"},
	} {
		e := newTestIn(t, c[0], c[1])
		feed(t, e, "gq")
		wantError(t, e, c[2])
	}
	e := newTest(t, "#[a|]# b\n")
	feed(t, e, "gq")
	wantStatus(t, e, "it is as wide as 80 columns allow already")
	e.options.TextWidth = 10
	feed(t, e, "gq")
	wantStatus(t, e, "it is as wide as 10 columns allow already")
	e.view.doc.conf.MaxLine = 20
	feed(t, e, "gq")
	wantStatus(t, e, "it is as wide as 20 columns allow already")
	feed(t, e, ":reflow 3<ret>")
	wantError(t, e, "3 is too small")
	feed(t, e, ":reflow x<ret>")
	wantError(t, e, "not a number")
}

// The cursor stays at its word, wherever that goes.
func TestReflowKeepsCursor(t *testing.T) {
	e := newTest(t, "one two three four #[f|]#ive six\n")
	feed(t, e, "10gq")
	if got := shown(e); got != "one two\nthree four\n#[f|]#ive six\n" {
		t.Errorf("it is %q", got)
	}
}

// All words stay and keep their order, no line is too long if it could be shorter, and once more
// changes nothing.
func TestReflowRandom(t *testing.T) {
	words := strings.Fields("a I to and - * 3. 12) # > | == ``` ~~~ @x \\y don't 漢字 é longer considerably [a]: <b> 7 e.g. (this) --flag // word word")
	r := rand.New(rand.NewPCG(1, 2))
	for n := range 3000 {
		lang := []string{"", "markdown", "go", "c", "python"}[n%5]
		lead := map[string]string{"go": "\t// ", "c": " * ", "python": "# "}[lang]
		var sb strings.Builder
		if lang == "c" {
			sb.WriteString("/**\n")
		}
		for range 1 + r.IntN(6) {
			sb.WriteString(lead + "word")
			for range r.IntN(12) {
				sb.WriteString(strings.Repeat(" ", 1+r.IntN(5)/4) + words[r.IntN(len(words))])
			}
			sb.WriteByte('\n')
		}
		in, width := sb.String(), 10+r.IntN(40)
		e := newTest(t, "#[|]#")
		if lang != "" {
			e = newTestIn(t, lang, "#[|]#")
		}
		e.view.doc.text = text.New(in)
		keys := fmt.Sprintf("%%%dgq", width)
		feed(t, e, keys)
		got := e.view.doc.text.String()
		plain := func(s string) string {
			var out []string
			for line := range strings.Lines(s) {
				out = append(out, strings.Fields(strings.TrimPrefix(line, lead))...)
			}
			return strings.Join(out, " ")
		}
		if plain(got) != plain(in) {
			t.Fatalf("%s, %d: %q loses words: %q", lang, width, in, got)
		}
		for line := range strings.Lines(got) {
			body := strings.TrimPrefix(strings.TrimRight(line, "\n"), lead)
			cols := text.Width(strings.ReplaceAll(lead, "\t", "    ") + body)
			long := 0 // words that a line could start with
			for i, w := range strings.Fields(body) {
				if i > 0 && !startsNew(w) {
					long++
				}
			}
			if cols > width && long > 0 && lang != "markdown" {
				t.Fatalf("%s, %d: %q is too long after %q", lang, width, line, in)
			}
		}
		feed(t, e, keys)
		if again := e.view.doc.text.String(); again != got {
			t.Fatalf("%s, %d: %q becomes\n%q and then\n%q", lang, width, in, got, again)
		}
	}
}
