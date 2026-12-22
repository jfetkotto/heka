package editor

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/jfetkotto/heka/internal/lsp"
)

// some returns a diagnostic in a line, of a few kinds.
func some(line, kind int) lsp.Diagnostic {
	return lsp.Diagnostic{
		Range:    lsp.Range{Start: lsp.Position{Line: line}, End: lsp.Position{Line: line, Character: 3}},
		Severity: lsp.Severity(1 + kind%2), Code: fmt.Sprint(kind % 3), Message: fmt.Sprintf("this is wrong in way %d", kind),
	}
}

// What a server says by itself and what it answers are put together as if each was
// compared with each.
func TestKnown(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	list := func() (out []lsp.Diagnostic) {
		for range r.IntN(12) {
			out = append(out, some(r.IntN(3), r.IntN(4)))
		}
		return out
	}
	for range 2000 {
		s := &server{diagnostics: map[string][]lsp.Diagnostic{}, pulled: map[pulledKey]pulled{}}
		want := map[string][]lsp.Diagnostic{}
		for _, path := range []string{"/a", "/b", "/c"} {
			if said := list(); r.IntN(3) > 0 {
				s.diagnostics[path] = said
				want[path] = slices.Clone(said)
			}
			answered := list()
			s.pulled[pulledKey{"x", path}] = pulled{list: answered}
			for _, l := range answered {
				if !slices.ContainsFunc(want[path], func(o lsp.Diagnostic) bool { return o.Range == l.Range && sameDiagnostic(o, l) }) {
					want[path] = append(want[path], l)
				}
			}
		}
		was := maps.Clone(s.diagnostics)
		if got := s.known(); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, not %v", got, want)
		}
		if !reflect.DeepEqual(s.diagnostics, was) {
			t.Fatal("what the server said has changed")
		}
	}
}

func BenchmarkWorkspaceDiagnostics(b *testing.B) {
	for _, n := range []int{10_000, 50_000} {
		for _, files := range []int{1, 500} {
			b.Run(fmt.Sprintf("%d in %d", n, files), func(b *testing.B) {
				e := newTest(b, "#[o|]#")
				s := &server{ready: true, diagnostics: map[string][]lsp.Diagnostic{}, pulled: map[pulledKey]pulled{}}
				for i := range n {
					k := pulledKey{"x", fmt.Sprintf("/work/project/rtl/block/file%d.sv", i%files)}
					p := s.pulled[k]
					p.list = append(p.list, some(i, i))
					s.pulled[k] = p
				}
				e.servers.running = map[serverKey]*server{{}: s}
				for b.Loop() {
					e.pickWorkspaceDiagnostic()
				}
			})
		}
	}
}
