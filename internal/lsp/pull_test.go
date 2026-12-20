package lsp

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/sourcegraph/jsonrpc2"
)

func TestAskAgain(t *testing.T) {
	no, yes := json.RawMessage(`{"retriggerRequest":false}`), json.RawMessage(`{"retriggerRequest":true}`)
	for _, c := range []struct {
		err  error
		want bool
	}{
		{errors.New("x"), false}, {&jsonrpc2.Error{Code: -32603}, false}, {&jsonrpc2.Error{Code: -32801}, true},
		{&jsonrpc2.Error{Code: -32802}, true}, {&jsonrpc2.Error{Code: -32802, Data: &no}, false}, {&jsonrpc2.Error{Code: -32802, Data: &yes}, true},
	} {
		if got := AskAgain(c.err); got != c.want {
			t.Errorf("%v is %v", c.err, got)
		}
	}
}

func TestPulls(t *testing.T) {
	c, err := parseCapabilities(json.RawMessage(`{"capabilities":{"diagnosticProvider":{"interFileDependencies":true}}}`))
	if err != nil || len(c.pulls) != 1 || !c.pulls[0].InterFile || c.pulls[0].Workspace {
		t.Fatalf("there are %+v, %v", c.pulls, err)
	}
	more := c.with([]registration{{Method: "textDocument/diagnostic", Options: json.RawMessage(`{"identifier":"b","workspaceDiagnostics":true}`)}, {Method: "textDocument/diagnostic", Options: json.RawMessage(`{"identifier":"b"}`)}}, nil)
	if len(more.pulls) != 2 || more.pulls[1].ID != "b" || more.pulls[1].Workspace || len(c.pulls) != 1 {
		t.Errorf("with more there are %+v", more.pulls)
	}
}
