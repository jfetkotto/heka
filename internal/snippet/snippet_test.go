package snippet

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func lookup(name string) (string, bool) {
	v, ok := map[string]string{"FILE": "a.sv", "NONE": ""}[name]
	return v, ok
}

// show writes the text with each stop in brackets, such as [1:clk].
func show(s Snippet) string {
	var out strings.Builder
	var order []string
	for _, st := range s.Stops {
		order = append(order, fmt.Sprint(st.Number))
	}
	for i := 0; i <= len(s.Text); i++ {
		for _, st := range s.Stops {
			for _, p := range st.Parts {
				if p.To == i && p.From < i {
					out.WriteString("]")
				}
			}
		}
		for _, st := range s.Stops {
			for _, p := range st.Parts {
				if p.From == i {
					fmt.Fprintf(&out, "[%d:", st.Number)
					if p.To == i {
						out.WriteString("]")
					}
				}
			}
		}
		if i < len(s.Text) {
			out.WriteByte(s.Text[i])
		}
	}
	return out.String() + " " + strings.Join(order, "")
}

func TestParse(t *testing.T) {
	for in, want := range map[string]string{
		"":                                   "[0:] 0",
		"plain":                              "plain[0:] 0",
		"Print(${1:})":                       "Print([1:])[0:] 10",
		"a_i($0)":                            "a_i([0:]) 0",
		"@(posedge ${1:clk})\n\t$2 <= $2;$0": "@(posedge [1:clk])\n\t[2:] <= [2:];[0:] 120",
		"$3 ${3:q} $3":                       "[3:q] [3:q] [3:q][0:] 30",
		"${1|one,t\\,wo|} x":                 "[1:one] x[0:] 10",
		"\\$1 \\} \\\\ \\n":                  "$1 } \\ \\n[0:] 0",
		"$FILE ${FILE:x} ${NONE:y} $NONE ${NO:z} $NO": "a.sv a.sv y  z NO[0:] 0",
		"${FILE/(.*)\\}${1:x}/$1/g}!":                 "a.sv![0:] 0",
		"$ $$ ${ ${1 ${-} $":                          "$ $$ ${ ${1 ${-} $[0:] 0",
		"${1:a${1:b}}":                                "[1:a][0:] 10",
		"${10:x}${9:y}":                               "[10:x][9:y][0:] 9100",
		"é${1:🙂}":                                     "é[1:🙂][0:] 10",
	} {
		if got := show(Parse(in, lookup)); got != want {
			t.Errorf("%q gives %q, want %q", in, got, want)
		}
	}
	got := Parse("${1:a ${2:b} c}", lookup)
	if got.Text != "a b c" || got.Stops[0].Parts[0] != (Part{0, 5, 0, 1}) || got.Stops[1].Parts[0] != (Part{2, 3, 1, 1}) {
		t.Errorf("stops in stops give %+v", got)
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"${1:a${2|b,c|}}$0", "${A/x/${1:/y}/}", "\\$ ${", "${1:${2:$1}}$2"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		s := Parse(in, lookup)
		if len(s.Stops) == 0 || s.Stops[len(s.Stops)-1].Number != 0 {
			t.Errorf("%q has no end", in)
		}
		for _, st := range s.Stops {
			for _, p := range st.Parts {
				if p.From < 0 || p.From > p.To || p.To > len(s.Text) {
					t.Errorf("%q has a stop at %+v of %d", in, p, len(s.Text))
				}
			}
		}
	})
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	for name, s := range map[string]string{
		"verilog.json":      "{\n// a comment, \"x\"\n\"one\": {\"prefix\": [\"a\", \"b\"], \"body\": [\"x // no comment\", \"\\ty,]\"], /* more */ },\n}",
		"all.code-snippets": `{"two": {"prefix": "c", "body": "z", "description": "Two", "scope": "go,tcl"}, "three": {"prefix": "d", "body": "w"}}`,
		"bad.json":          `{"x": 3}`,
		"readme.md":         "no",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Load(dir)
	if err == nil || !strings.Contains(err.Error(), "snippets/bad.json: ") {
		t.Errorf("a wrong file gives %v", err)
	}
	want := "[{c z Two go} {c z Two tcl} {d w three } {a x // no comment\n\ty,] one verilog} {b x // no comment\n\ty,] one verilog}]"
	if fmt.Sprint(got) != want {
		t.Errorf("got  %v\nwant %s", got, want)
	}
	if got, err := Load(filepath.Join(dir, "none")); got != nil || err != nil {
		t.Errorf("without a directory there is %v, %v", got, err)
	}
}

// What is never closed is text, and takes no longer than that to read.
func TestParseUnclosed(t *testing.T) {
	for _, part := range []string{"${1:", "${1:a${2:b}", "${x:", "${1:$", "${1|"} {
		s := strings.Repeat(part, 300)
		began := time.Now()
		got := Parse(s, lookup)
		if took := time.Since(began); took > 2*time.Second {
			t.Errorf("%q takes %v", part, took)
		}
		if part == "${1:" && got.Text != s {
			t.Errorf("%q gives %.40q", part, got.Text)
		}
	}
	if got := show(Parse("${2:${1:x}", lookup)); got != "${2:[1:x][0:] 10" {
		t.Errorf("with one that is not closed it is %q", got)
	}
}

// Stops in stops can multiply without any text.
func TestParseEmptyStops(t *testing.T) {
	var s strings.Builder
	for i := range 40 {
		fmt.Fprintf(&s, "${%d:$%[2]d$%[2]d}", i+1, i+2)
	}
	parts := 0
	for _, stop := range Parse(s.String(), lookup).Stops {
		parts += len(stop.Parts)
	}
	if parts < 1000 || parts > 100_000 {
		t.Errorf("there are %d parts", parts)
	}
}
