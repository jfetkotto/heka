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
