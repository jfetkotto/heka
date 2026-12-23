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
				s := &server{ready: true, client: &lsp.Client{}, diagnostics: map[string][]lsp.Diagnostic{}, pulled: map[pulledKey]pulled{}}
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

// A server can end while what it found is listed.
func TestWorkspaceDiagnosticsAfterEnd(t *testing.T) {
	project(t, "go.mod=", "a.go=one\n", "b.go=two\n")
	e := withServers(t, testServer())
	e.Resize(200, 50)
	feed(t, e, ":open a.go<ret>")
	until(t, e, "ready", allReady(e))
	s := e.view.doc.servers[0]
	s.client.Notify("test/publish", map[string]any{"uri": uriOf(t, "b.go"), "diagnostics": []any{map[string]any{"range": lsp.Range{End: lsp.Position{Character: 1}}, "severity": 1, "message": "bad"}}})
	until(t, e, "found", func() bool { return len(s.diagnostics) > 0 })
	e.pickWorkspaceDiagnostic()
	e.settlePicker()
	shows := func() bool { v, _ := e.Picker().Preview(); return v != nil }
	until(t, e, "in sight", shows)
	s.client.Notify("test/crash", nil)
	until(t, e, "ended", func() bool { return s.client == nil })
	if !shows() {
		t.Error("the preview is gone")
	}
	feed(t, e, "<ret>")
	wantStatus(t, e, "test has ended")
}

// It can also end right after it has answered.
func TestAnswerOfEndedServer(t *testing.T) {
	e := newTest(t, "#[|]#one\n")
	e.asking.run, e.asking.cancel = 1, func() {}
	s := &server{key: serverKey{name: "test"}}
	answered{s, 1, func(*Editor) { s.client.Encoding() }, nil}.apply(e)
	wantStatus(t, e, "test has ended")
}
