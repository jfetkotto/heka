package lsp

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/jfetkotto/heka/internal/text"
)

func TestTokens(t *testing.T) {
	s := TokenSupport{Types: []string{"a", "b"}, Modifiers: []string{"x", "y"}}
	for _, c := range []struct {
		enc       Encoding
		data, out string
	}{
		{UTF16, "0,0,2,0,0, 0,3,1,1,2, 1,1,2,0,3", "[{0 4 a []} {5 6 b [y]} {8 10 a [x y]}]"}, // an é, and a 𝄞
		{UTF8, "0,0,4,0,0, 0,5,1,1,0", "[{0 4 a []} {5 6 b []}]"},
		{UTF16, "0,0,0,0,0, 0,3,1,7,0, 0,0,99,0,0, 7,0,1,0,0, 0,1", "[{5 6 a []}]"}, // empty, unknown, too long, not there, cut off
	} {
		d, err := TokenData{}.Update(json.RawMessage(`{"resultId":"1","data":[` + c.data + `]}`))
		if err != nil || d.ID != "1" {
			t.Fatal(d, err)
		}
		if got := fmt.Sprint(d.Tokens(s, c.enc, text.New("éé x\n\tyy\n"))); got != c.out {
			t.Errorf("%s is %s, want %s", c.data, got, c.out)
		}
	}
}

func TestTokenDelta(t *testing.T) {
	was := TokenData{"1", []uint32{0, 1, 2, 3, 4, 5}}
	for _, c := range []struct {
		edits string
		want  []uint32
	}{
		{`[]`, was.Data},
		{`[{"start":4,"deleteCount":2,"data":[9]},{"start":0,"deleteCount":1}]`, []uint32{1, 2, 3, 9}},
		{`[{"start":6,"deleteCount":0,"data":[7,8]}]`, []uint32{0, 1, 2, 3, 4, 5, 7, 8}},
	} {
		got, err := was.Update(json.RawMessage(`{"resultId":"2","edits":` + c.edits + `}`))
		if err != nil || got.ID != "2" || !slices.Equal(got.Data, c.want) {
			t.Errorf("%s gives %v, %v", c.edits, got, err)
		}
	}
	for _, bad := range []string{`[{"start":7,"deleteCount":0}]`, `[{"start":5,"deleteCount":2}]`, `[{"start":0,"deleteCount":3},{"start":1,"deleteCount":1}]`, `[{"start":-1}]`} {
		if _, err := was.Update(json.RawMessage(`{"edits":` + bad + `}`)); err == nil {
			t.Errorf("%s fits", bad)
		}
	}
	if got, err := was.Update(json.RawMessage(`null`)); err != nil || len(got.Data) > 0 {
		t.Error(got, err)
	}
}

func TestInlayHints(t *testing.T) {
	got, err := ParseInlayHints(json.RawMessage(`[{"position":{"line":1,"character":2},"label":"a:","kind":2,"paddingRight":true},
		{"position":{"line":1,"character":3},"label":[{"value":"in"},{"value":"t\nx"}],"textEdits":[{"range":{},"newText":"int"}]},{"position":{},"label":""}]`))
	if err != nil || len(got) != 2 || got[0].Label != "a:" || got[0].Kind != InlayParameter || !got[0].Right || got[1].Label != "int x" || len(got[1].Edits) != 1 {
		t.Errorf("it is %+v, %v", got, err)
	}
	if got, err := ParseInlayHints(json.RawMessage(`null`)); err != nil || got != nil {
		t.Error(got, err)
	}
}
