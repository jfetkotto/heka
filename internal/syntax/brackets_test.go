package syntax

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// depths returns the text with each bracket replaced by its depth.
func depths(src string, all []Bracket) string {
	out := []byte(src)
	for _, b := range all {
		out[b.At] = byte('0' + b.Depth)
	}
	return string(out)
}

func TestBrackets(t *testing.T) {
	for _, c := range [][3]string{
		{"go", "package a\n\nfunc f(a []int) { g(a[0], \"(\", '[') } // (\n", "package a\n\nfunc f0a 11int0 0 g1a202, \"(\", '['1 0 // (\n"},
		{"sv", "module m #(P = 1) (input [3:0] a);\n  assign x = '{a[{1, 2}], (b)};\nendmodule\n", "module m #0P = 10 0input 13:01 a0;\n  assign x = '0a121, 221, 1b10;\nendmodule\n"},
		{"py", "x = f({1: [2]}, '(', f'{a(1)}') # (\n", "x = f011: 2221, '(', f'1a2121'0 # (\n"},
		{"c", "int f(void) { return (a[1]); }\n", "int f0void0 0 return 1a2121; 0\n"},
		{"json", "{\"a\": [1, {\"b\": []}]}\n", "0\"a\": 11, 2\"b\": 33210\n"},
		{"markdown", "a [b](c) (d)\n\n```go\nf(a[1])\n```\n", "a [b](c) (d)\n\n```go\nf0a1110\n```\n"},
	} {
		tree := Lookup(c[0]).Parse(text.New(c[1]), nil, edit.ChangeSet{})
		all := tree.Brackets(0, len(c[1]))
		if got := depths(c[1], all); got != c[2] {
			t.Errorf("%s has\n%s\nwant\n%s", c[0], got, c[2])
		}
		// Every part of it has the same, wherever it begins.
		for from := range len(c[1]) {
			for _, to := range []int{from + 1, from + 7, len(c[1])} {
				to = min(to, len(c[1]))
				var want []Bracket
				for _, b := range all {
					if b.At >= from && b.At < to {
						want = append(want, b)
					}
				}
				if got := tree.Brackets(from, to); !slices.Equal(got, want) {
					t.Fatalf("%s from %d to %d has %v, want %v", c[0], from, to, got, want)
				}
			}
		}
	}
}

// What is not balanced must not go below none, nor bring all that follows out of step.
func TestUnbalancedBrackets(t *testing.T) {
	for _, src := range []string{"package a\n\nfunc f() { g(a[1 }\n\nfunc h() { i() }\n", "package a\n)))\nfunc h() { i() }\n", "((((", "}{)("} {
		tree := Lookup("go").Parse(text.New(src), nil, edit.ChangeSet{})
		for _, b := range tree.Brackets(0, len(src)) {
			if b.Depth < 0 || !strings.ContainsRune("()[]{}", rune(src[b.At])) {
				t.Errorf("%q has %v", src, b)
			}
		}
	}
}

func BenchmarkBrackets(b *testing.B) {
	flat := "x = [\n" + strings.Repeat("  (1, [2, 3]),\n", 50_000) + "]\n"
	for name, c := range map[string][2]string{
		"list":   {"py", flat},
		"module": {"sv", "module m;\n" + strings.Repeat("  always_ff @(posedge clk) begin a[1] <= {b, c[2:0]}; end\n", 20_000) + "endmodule\n"},
	} {
		tree := Lookup(c[0]).Parse(text.New(c[1]), nil, edit.ChangeSet{})
		at := len(c[1]) / 2
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if len(tree.Brackets(at, at+4000)) == 0 {
					b.Fatal("there are none")
				}
			}
		})
		b.Run(fmt.Sprint(name, " colours"), func(b *testing.B) {
			for b.Loop() {
				tree.Spans(at, at+4000)
			}
		})
	}
}
