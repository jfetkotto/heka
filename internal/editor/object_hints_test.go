package editor

import (
	"strings"
	"testing"
)

// Only the objects that the languages of a file have are among the hints.
func TestObjectHints(t *testing.T) {
	const all = "ftabiecT"
	for _, c := range []struct{ file, text, want string }{
		{"a.go", "package a\n", "ftabecT"},
		{"a.sv", "module m; endmodule\n", "ftabiec"},
		{"a.json", "{}\n", "be"},
		{"a.toml", "a = 1\n", "tec"},
		{"a.md", "# one\n", "tbe"},
		{"b.md", "# one\n\n```go\nfunc f() {}\n```\n", "ftabecT"}, // what is in it counts
		{"none", "text\n", ""},
	} {
		project(t, c.file+"="+c.text)
		e := openTest(t, c.file)
		e.options.KeyHints = true
		if e.view.doc.syntax.lang != nil {
			e.view.doc.structure()
		}
		listed := func(hints []Hint) string {
			var out strings.Builder
			for _, k := range all {
				for _, h := range hints {
					if h.Keys == string(k) {
						out.WriteRune(k)
					}
				}
			}
			return out.String()
		}
		for _, keys := range []string{"mi", "ma", "]", "[", "vmi", "vma", "v]", "v["} {
			feed(t, e, keys)
			_, hints := e.Hints()
			if got := listed(hints); got != c.want {
				t.Errorf("%s: after %s there are %q, want %q", c.file, keys, got, c.want)
			}
			feed(t, e, "<esc><esc>")
		}
		for _, dir := range []string{"next", "prev"} {
			got := ""
			for _, k := range objectKinds {
				feed(t, e, "<space>?^goto_"+dir+"_"+k.name+" ")
				if r, _ := e.picker.Rows(); len(r) > 0 {
					got += string(k.key)
				}
				feed(t, e, "<esc>")
			}
			if got != all { // as that is also for looking things up
				t.Errorf("%s: the palette has %q to the %s, want %q", c.file, got, dir, all)
			}
		}
	}

	e := openTest(t, "none")
	feed(t, e, ":open x.json<ret>")
	for _, keys := range []string{"miT", "maT", "]T", "[T"} {
		feed(t, e, keys)
		wantStatus(t, e, "heka knows no test in json")
	}
}
