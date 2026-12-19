package lsp_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/jfetkotto/heka/internal/lsp"
)

func TestParseLocations(t *testing.T) {
	r := lsp.Range{Start: lsp.Position{Line: 1, Character: 2}, End: lsp.Position{Line: 1, Character: 4}}
	const rng = `{"start":{"line":1,"character":2},"end":{"line":1,"character":4}}`
	one := []lsp.Location{{Path: "/a b", Range: r}}
	for in, want := range map[string][]lsp.Location{
		`null`: nil,
		`[]`:   nil,
		`{"uri":"file:///a%20b","range":` + rng + `}`:                                                           one,
		`[{"uri":"file:///a%20b","range":` + rng + `}]`:                                                         one,
		`[{"targetUri":"file:///a%20b","targetRange":{"start":{"line":0}},"targetSelectionRange":` + rng + `}]`: one,
	} {
		got, err := lsp.ParseLocations(json.RawMessage(in))
		if err != nil || len(got) != len(want) || len(want) > 0 && !reflect.DeepEqual(got, want) {
			t.Errorf("%s is %+v, %v", in, got, err)
		}
	}
	for _, in := range []string{`[{"uri":"jar:x"}]`, `3`} {
		if got, err := lsp.ParseLocations(json.RawMessage(in)); err == nil {
			t.Errorf("%s is %+v", in, got)
		}
	}
}

func TestParseHover(t *testing.T) {
	for in, want := range map[string]lsp.Hover{
		`null`: {},
		`{"contents":{"kind":"markdown","value":"a\r\nb"}}`: {Text: "a\nb"},
		`{"contents":{"kind":"plaintext","value":"a"}}`:     {Text: "a", Plain: true},
		`{"contents":"a"}`: {Text: "a"},
		`{"contents":[{"language":"go","value":"x"},"","b"]}`: {Text: "```go\nx\n```\n\n---\n\nb"},
		`{"contents":[]}`: {},
		`{"contents":{"kind":"markdown","value":"  \n"}}`: {},
	} {
		if got, err := lsp.ParseHover(json.RawMessage(in)); err != nil || got != want {
			t.Errorf("%s is %+v, %v", in, got, err)
		}
	}
}

func TestParseSymbols(t *testing.T) {
	got, err := lsp.ParseSymbols(json.RawMessage(`[{"name":"T","kind":23,"detail":"struct{\n}","children":[{"name":"A","kind":8}]},
		{"name":"F","kind":99,"containerName":"x","location":{"uri":"file:///a"}}]`))
	want := []lsp.Symbol{{Name: "T", Kind: "struct", Detail: "struct{ }"}, {Name: "A", Kind: "field", Depth: 1}, {Name: "F", Detail: "x", Path: "/a"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestParseDiagnostics(t *testing.T) {
	three := 3
	got, err := lsp.ParseDiagnostics(json.RawMessage(`{"uri":"file:///a","version":3,"diagnostics":[
		{"message":" a\n","severity":2,"code":"x","tags":[1,2]},{"message":"b","code":7},{"message":"c","severity":9,"code":null}]}`))
	for i := range got.List {
		if got.List[i].Raw == nil {
			t.Error("what it said is gone")
		}
		got.List[i].Raw = nil
	}
	want := lsp.Diagnostics{Path: "/a", Version: &three, List: []lsp.Diagnostic{
		{Message: "a", Severity: lsp.Warning, Code: "x", Unnecessary: true, Deprecated: true}, {Message: "b", Severity: lsp.Error, Code: "7"}, {Message: "c", Severity: lsp.Error}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestParseCompletions(t *testing.T) {
	got, more, err := lsp.ParseCompletions(json.RawMessage(`{"isIncomplete":true,"items":[{"label":"a","kind":3,"documentation":{"kind":"markdown","value":"*x*"}},
		{"label":"b","insertText":"c","filterText":"d","textEdit":{"newText":"e","insert":{"start":{"line":1}},"replace":{"start":{"line":2}}},"documentation":"y"}]}`))
	if err != nil || !more || len(got) != 2 {
		t.Fatalf("got %+v, %v, %v", got, more, err)
	}
	if a := got[0]; a.Text != "a" || a.Filter != "a" || a.Kind != "function" || a.Doc != (lsp.Hover{Text: "*x*"}) || a.Range != nil {
		t.Errorf("the first is %+v", a)
	}
	if b := got[1]; b.Text != "e" || b.Filter != "d" || b.Doc != (lsp.Hover{Text: "y", Plain: true}) || b.Range == nil || b.Range.Start.Line != 1 {
		t.Errorf("the second is %+v", b)
	}
	for _, none := range []string{"null", "[]", `{"items":[]}`} {
		if got, _, err := lsp.ParseCompletions(json.RawMessage(none)); len(got) > 0 || err != nil {
			t.Errorf("%s gives %v, %v", none, got, err)
		}
	}
}

func TestParseSignature(t *testing.T) {
	for in, want := range map[string]string{
		`null`:              "",
		`{"signatures":[]}`: "",
		`{"signatures":[{"label":"f(int a, int aa)","parameters":[{"label":"int a"},{"label":"int aa"}]}],"activeParameter":1}`:       "int aa",
		`{"signatures":[{"label":"🙂(é, b)","parameters":[{"label":[3,4]},{"label":[6,7]}],"activeParameter":1}],"activeParameter":0}`: "b",
		`{"signatures":[{"label":"f()"}]}`: "none",
	} {
		sig, err := lsp.ParseSignature(json.RawMessage(in))
		got := ""
		if sig != nil {
			if got = sig.Label[sig.From:sig.To]; got == "" {
				got = "none"
			}
		}
		if err != nil || got != want {
			t.Errorf("%s gives %q, %v, want %q", in, got, err, want)
		}
	}
}
