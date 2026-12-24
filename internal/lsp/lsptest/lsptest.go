// Package lsptest is a language server for tests. It knows no language, but
// keeps the documents as it is told to, so that a test can compare them.
package lsptest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sourcegraph/jsonrpc2"

	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/text"
)

const arg = "run-as-language-server"

// Command returns what runs the server from a test whose TestMain calls Main.
// The modes are utf8, pull (has diagnostics to ask for), ranges (lays out a part of a text, also while typing), tokens (has semantic tokens, inlay hints, highlights and colours), linked (has linked editing and selection ranges), unprepared (no prepareRename), full (whole texts only), late (asks to be told of documents after the start), crash (at once), eager (registers
// commands before the start is over), deaf (never
// reads or answers after the start) and stubborn (does not end when asked to). hover= is followed by what it says to
// that, and publish= by what it finds when something is opened.
func Command(modes ...string) []string {
	return append([]string{os.Args[0], arg}, modes...)
}

// Main is the server, if the process is to be one. Else it returns.
func Main() {
	if len(os.Args) < 2 || os.Args[1] != arg {
		return
	}
	s := &server{docs: map[string]*doc{}, modes: map[string]bool{}, answers: map[string]json.RawMessage{}, asked: map[string]json.RawMessage{}, counts: map[string]int{}}
	for _, m := range os.Args[2:] {
		s.modes[m] = true
		if found, ok := strings.CutPrefix(m, "publish="); ok {
			s.publish = json.RawMessage(found)
		}
		if said, ok := strings.CutPrefix(m, "hover="); ok {
			s.answers["textDocument/hover"] = json.RawMessage(said)
		}
	}
	fmt.Fprintln(os.Stderr, "this is the test server")
	if s.modes["crash"] {
		os.Exit(3)
	}
	conn := jsonrpc2.NewConn(context.Background(), jsonrpc2.NewBufferedStream(stdio{}, jsonrpc2.VSCodeObjectCodec{}),
		jsonrpc2.HandlerWithError(s.handle))
	<-conn.DisconnectNotify()
	if s.modes["stubborn"] {
		time.Sleep(time.Hour)
	}
	os.Exit(0)
}

type stdio struct{}

func (stdio) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdio) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stdio) Close() error                { return nil }

var _ io.ReadWriteCloser = stdio{}

// Doc is what the server has of a document, as test/doc gives it.
type Doc struct {
	Open     bool
	Language string
	Version  int
	Text     string
	Changes  int // messages about changes
	Saved    int
}

type doc struct {
	Doc
	text text.Rope
}

type server struct {
	docs      map[string]*doc
	modes     map[string]bool
	answers   map[string]json.RawMessage // by method, as test/answers has set them
	asked     map[string]json.RawMessage // the last parameters, by method
	counts    map[string]int             // how often it was asked, by method
	cancelled int
	publish   json.RawMessage // what it finds when something is opened, or nil
}

func (s *server) encoding() lsp.Encoding {
	if s.modes["utf8"] {
		return lsp.UTF8
	}
	return lsp.UTF16
}

func (s *server) handle(ctx context.Context, conn *jsonrpc2.Conn, r *jsonrpc2.Request) (any, error) {
	var p struct {
		TextDocument struct {
			URI, LanguageID, Text string
			Version               int
		}
		ContentChanges []lsp.ContentChange
	}
	if r.Params != nil {
		_ = json.Unmarshal(*r.Params, &p)
	}
	uri := p.TextDocument.URI
	d := s.docs[uri]
	if d == nil {
		d = &doc{}
		s.docs[uri] = d
	}
	switch r.Method {
	case "initialize":
		sync := map[string]any{"openClose": true, "change": 2, "save": map[string]any{"includeText": true}}
		if s.modes["full"] {
			sync["change"] = 1
		}
		if s.modes["late"] {
			sync = nil
		}
		if s.modes["eager"] {
			register := func(id, command string) {
				_, _ = conn.DispatchCall(ctx, "client/registerCapability", map[string]any{"registrations": []any{
					map[string]any{"id": id, "method": "workspace/executeCommand", "registerOptions": map[string]any{"commands": []string{command}}},
				}})
			}
			register("before", "test/before")
			go register("after", "test/after") // at about the same time as the answer
		}
		caps := map[string]any{"textDocumentSync": sync}
		for _, name := range []string{"definition", "references", "hover", "documentSymbol", "workspaceSymbol"} {
			caps[name+"Provider"] = true
		}
		caps["callHierarchyProvider"], caps["typeHierarchyProvider"] = true, true
		caps["implementationProvider"] = false
		caps["documentLinkProvider"] = map[string]any{"resolveProvider": true}
		caps["renameProvider"] = map[string]any{"prepareProvider": !s.modes["unprepared"]}
		caps["documentFormattingProvider"] = true
		caps["documentRangeFormattingProvider"] = s.modes["ranges"]
		if s.modes["ranges"] {
			caps["documentOnTypeFormattingProvider"] = map[string]any{"firstTriggerCharacter": "}", "moreTriggerCharacter": []string{"\n"}}
		}
		caps["codeActionProvider"] = map[string]any{"resolveProvider": true}
		caps["completionProvider"] = map[string]any{"triggerCharacters": []string{"."}, "resolveProvider": true, "allCommitCharacters": []string{";"}}
		caps["executeCommandProvider"] = map[string]any{"commands": []string{"test/do"}}
		caps["signatureHelpProvider"] = map[string]any{"triggerCharacters": []string{"(", ","}}
		if s.modes["pull"] {
			caps["diagnosticProvider"] = map[string]any{"identifier": "x", "interFileDependencies": true, "workspaceDiagnostics": true}
		}
		if s.modes["tokens"] {
			caps["semanticTokensProvider"] = map[string]any{
				"legend": map[string]any{"tokenTypes": []string{"variable", "parameter", "type", "keyword", "lifetime"}, "tokenModifiers": []string{"declaration", "readonly"}},
				"full":   map[string]any{"delta": true}, "range": true,
			}
			caps["documentHighlightProvider"], caps["colorProvider"] = true, true
			caps["inlayHintProvider"] = map[string]any{"resolveProvider": true}
		}
		caps["linkedEditingRangeProvider"], caps["selectionRangeProvider"] = s.modes["linked"], s.modes["linked"]
		caps["foldingRangeProvider"] = s.modes["folds"]
		if s.modes["utf8"] {
			caps["positionEncoding"] = "utf-8"
		}
		return map[string]any{"capabilities": caps}, nil
	case "initialized":
		if s.modes["deaf"] {
			time.Sleep(time.Hour)
		}
		if s.modes["late"] {
			_, _ = conn.DispatchCall(ctx, "client/registerCapability", map[string]any{"registrations": []any{
				map[string]any{"id": "open", "method": "textDocument/didOpen"},
				map[string]any{"id": "change", "method": "textDocument/didChange", "registerOptions": map[string]any{"syncKind": 2}},
			}})
		}
	case "shutdown":
		if s.modes["stubborn"] {
			time.Sleep(time.Hour)
		}
	case "exit":
		os.Exit(0)
	case "textDocument/didOpen":
		if d.Open {
			return nil, s.wrong("%s is open already", uri)
		}
		*d = doc{Doc{Open: true, Language: p.TextDocument.LanguageID, Version: p.TextDocument.Version}, text.New(p.TextDocument.Text)}
		if s.publish != nil {
			_ = conn.Notify(ctx, "textDocument/publishDiagnostics", s.publish)
		}
	case "textDocument/didChange":
		if !d.Open || p.TextDocument.Version <= d.Version {
			return nil, s.wrong("change %d to %s, which has %d", p.TextDocument.Version, uri, d.Version)
		}
		d.Version = p.TextDocument.Version
		d.Changes++
		for _, c := range p.ContentChanges {
			if c.Range == nil {
				d.text = text.New(c.Text)
				continue
			}
			from, to := s.encoding().Offset(d.text, c.Range.Start), s.encoding().Offset(d.text, c.Range.End)
			d.text = d.text.Replace(from, to, c.Text)
		}
	case "textDocument/didSave":
		d.Saved++
	case "textDocument/didClose":
		if !d.Open {
			return nil, s.wrong("%s is not open", uri)
		}
		d.Open = false
	case "test/doc":
		out := d.Doc
		out.Text = d.text.String()
		return out, nil
	case "test/ask": // the client, and return its answer
		var ask struct {
			Method string
			Params any
			Log    bool // whether the answer is to be in the log
		}
		if err := json.Unmarshal(*r.Params, &ask); err != nil {
			return nil, err
		}
		go func() { // what reads its answer is what called this
			var answer json.RawMessage
			err := conn.Call(ctx, ask.Method, ask.Params, &answer)
			_ = conn.Notify(ctx, "test/answer", []any{answer, fmt.Sprint(err)})
			if ask.Log {
				_ = conn.Notify(ctx, "window/logMessage", map[string]any{"message": ask.Method + " answered: " + string(answer)})
			}
		}()
	case "workspace/executeCommand":
		if r.Params != nil {
			s.asked[r.Method] = *r.Params
		}
		// It changes files before it is done, if it has edits to make.
		if edit := s.answers["edit"]; edit != nil {
			go func() {
				var answer json.RawMessage
				_ = conn.Call(ctx, "workspace/applyEdit", map[string]any{"edit": edit}, &answer)
				_ = conn.Notify(ctx, "window/logMessage", map[string]any{"message": "edit: " + string(answer)})
			}()
			time.Sleep(100 * time.Millisecond)
		}
	case "test/answers":
		_ = json.Unmarshal(*r.Params, &s.answers)
	case "test/notify": // the client of something
		var p struct {
			Method string
			Params any
		}
		if err := json.Unmarshal(*r.Params, &p); err != nil {
			return nil, err
		}
		_ = conn.Notify(ctx, p.Method, p.Params)
	case "test/publish":
		_ = conn.Notify(ctx, "textDocument/publishDiagnostics", r.Params)
	case "test/asked":
		return s.asked, nil
	case "test/counts":
		return s.counts, nil
	case "test/slow":
		time.Sleep(100 * time.Millisecond)
	case "$/cancelRequest":
		s.cancelled++
	case "test/cancelled":
		return s.cancelled, nil
	case "test/crash":
		os.Exit(3)
	default:
		if r.Params != nil {
			s.asked[r.Method] = *r.Params
		}
		s.counts[r.Method]++
		if a := s.answers[r.Method]; string(a) == `"later"` {
			delete(s.answers, r.Method)
			return nil, &jsonrpc2.Error{Code: -32801, Message: "content modified"}
		} else if strings.HasPrefix(string(a), `"error`) {
			return nil, errors.New("something is wrong")
		} else if a != nil {
			return a, nil
		}
	}
	return nil, nil
}

// wrong ends the server, as a client that gets this wrong should not pass.
func (s *server) wrong(format string, args ...any) error {
	fmt.Fprintln(os.Stderr, strings.ToUpper("wrong: ")+fmt.Sprintf(format, args...))
	os.Exit(4)
	return errors.New("not reached")
}
