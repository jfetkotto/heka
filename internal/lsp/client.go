// Package lsp talks to language servers.
package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/sourcegraph/jsonrpc2"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/version"
	"github.com/jfetkotto/heka/internal/worker"
)

// Server is how to run a language server, and what for.
type Server struct {
	Name      string
	Command   []string // the program and its arguments
	Languages []string // as the editor calls them
	// Roots are the names of files that the top directory of a workspace has. The
	// first that is found in or above the directory of a file decides.
	Roots []string
	// Settings are the server's own.
	Settings map[string]any
	// Optional is set if nobody asked for it, and nobody has to hear that it is not there.
	Optional bool
}

// Root returns the directory that a server is to work in for a file: the
// nearest with one of its markers, or else the one that the file is in.
func (s Server) Root(file string) string {
	for _, name := range s.Roots {
		for dir := filepath.Dir(file); ; dir = filepath.Dir(dir) {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				return dir
			}
			if dir == filepath.Dir(dir) {
				break
			}
		}
	}
	return filepath.Dir(file)
}

// Events are called when something happens, on other goroutines. None is called
// after Stop has been, other than one that is running already.
type Events struct {
	// Ready is called when documents can be opened.
	Ready func()
	// Exited is called when the server has ended without being asked to.
	Exited func(error)
	// Notified is called with what the server sends of its own accord, in order.
	Notified func(method string, params json.RawMessage)
	// Asked is called when the server wants something that is for the editor or the
	// user to say, such as window/showMessageRequest. reply is to be called once.
	Asked func(method string, params json.RawMessage, reply func(any))
	// Registered is called when the server can do something more, or less. reopen
	// is set if it has not heard of documents that are open, and now wants to.
	Registered func(reopen bool)
}

// Client is a running server. Its methods do not wait for the server, however
// busy it is: what it is sent goes in a queue.
type Client struct {
	server Server
	root   string
	log    *Log
	events Events

	cmd  *exec.Cmd
	conn *jsonrpc2.Conn
	// now is what it can do, and nil until it has said so.
	now atomic.Pointer[capabilities]
	// What now is made of: what it said to begin with, and what it has registered since. The
	// two come on different goroutines, and in any order.
	capsMu     sync.Mutex
	caps       *capabilities // nil until it has answered
	registered []registration
	watching   chan []watcher // nil until it has files to watch, and for watch alone to send on
	look       chan struct{}
	settings   atomic.Pointer[map[string]any]
	started    atomic.Bool // whether it can be told of settings
	stopping   chan struct{}
	stopOnce   sync.Once
	done       chan struct{} // closed when the process has ended
	lastID     atomic.Uint64 // of the requests
	// open are the documents that it was told of. They are for one goroutine, as all is that it is
	// told of them.
	open map[string]bool

	mu     sync.Mutex
	wake   *sync.Cond
	queue  []message
	closed bool // nothing more goes in the queue
}

// message is something to send.
type message struct {
	send func(context.Context) error
	// full is the document that this is the whole text of, or "".
	full string
}

// Start runs a server in a directory.
func Start(s Server, root string, log *Log, events Events) (*Client, error) {
	if len(s.Command) == 0 {
		return nil, errors.New("there is no command to run it")
	}
	c := &Client{server: s, root: root, log: log, events: events, stopping: make(chan struct{}), done: make(chan struct{}), look: make(chan struct{}, 1), open: map[string]bool{}}
	c.settings.Store(&s.Settings)
	c.wake = sync.NewCond(&c.mu)
	c.cmd = exec.Command(s.Command[0], s.Command[1:]...)
	c.cmd.Dir = root
	// In a group of its own it does not get the signals of the terminal, and can
	// be ended along with what it has started.
	c.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Something it has started can hold on to this after it is gone.
	c.cmd.WaitDelay = time.Second
	stderr := &lineWriter{log: log, server: s.Name}
	c.cmd.Stderr = stderr
	stdin, err := c.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	// The pipe that cmd has for this would be closed as soon as the server has ended, and what it
	// said last with it.
	stdout, theirs, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	c.cmd.Stdout = theirs
	err = c.cmd.Start()
	_ = theirs.Close()
	if err != nil {
		_ = stdout.Close()
		return nil, err
	}
	log.Add(s.Name, "started in %s: %s", root, strings.Join(s.Command, " "))
	stream := jsonrpc2.NewBufferedStream(pipes{output{stdout}, stdin}, codec{noise: func(line string) { log.Add(s.Name, "%s", line) }})
	c.conn = jsonrpc2.NewConn(context.Background(), stream, handler{c}, jsonrpc2.SetLogger(logger{c}))
	worker.Go(c.write)
	worker.Go(func() { c.wait(stdout, stderr) })
	c.initialize()
	return c, nil
}

// pipes is both ways to a server as one. Closing it closes only its input, which
// ends the server, and with it the output.
type pipes struct {
	io.Reader
	io.WriteCloser
}

// output is what a server says. That it is closed here is no mistake: nothing more is to come.
type output struct{ *os.File }

func (o output) Read(p []byte) (int, error) {
	n, err := o.File.Read(p)
	if errors.Is(err, os.ErrClosed) {
		err = io.EOF
	}
	return n, err
}

type logger struct{ c *Client }

func (l logger) Printf(format string, args ...any) {
	l.c.log.Add(l.c.server.Name, "%s", strings.TrimPrefix(fmt.Sprintf(format, args...), "jsonrpc2: "))
}

// write sends what is in the queue. It is the only one to, so a server that
// does not read holds up nobody else.
func (c *Client) write() {
	ctx := context.Background()
	for {
		c.mu.Lock()
		for len(c.queue) == 0 && !c.closed {
			c.wake.Wait()
		}
		if len(c.queue) == 0 {
			c.mu.Unlock()
			return
		}
		m := c.queue[0]
		c.queue[0] = message{}
		c.queue = c.queue[1:]
		c.mu.Unlock()
		if err := m.send(ctx); err != nil && !errors.Is(err, jsonrpc2.ErrClosed) && !c.isStopping() {
			c.log.Add(c.server.Name, "not sent: %v", err)
		}
	}
}

// put adds to the queue, and reports whether it will be sent.
func (c *Client) put(m message) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return false
	}
	// A whole text that still waits is of no use once there is a newer one.
	if n := len(c.queue); m.full != "" && n > 0 && c.queue[n-1].full == m.full {
		c.queue[n-1] = m
		return true
	}
	c.queue = append(c.queue, m)
	c.wake.Signal()
	return true
}

func (c *Client) closeQueue() {
	c.mu.Lock()
	c.closed = true
	c.wake.Signal()
	c.mu.Unlock()
}

// wait waits for the process to end, and for its output to.
func (c *Client) wait(stdout io.Closer, stderr *lineWriter) {
	ended := make(chan error, 1)
	worker.Go(func() { ended <- c.cmd.Wait() })
	var err error
	select {
	case <-c.conn.DisconnectNotify():
		c.closeQueue()
		// It may be there still, if it is what it said that made no sense.
		kill := time.AfterFunc(time.Second, c.kill)
		err = <-ended
		kill.Stop()
	case err = <-ended:
		// What it has said last is read. Something it has started can have the same output, which
		// then goes on for as long as that does.
		select {
		case <-c.conn.DisconnectNotify():
		case <-time.After(c.cmd.WaitDelay):
		}
	}
	_ = stdout.Close()
	<-c.conn.DisconnectNotify()
	c.closeQueue()
	stderr.flush()
	if err == nil || errors.Is(err, exec.ErrWaitDelay) {
		err = errors.New("it ended")
	}
	close(c.done)
	if !c.isStopping() {
		c.log.Add(c.server.Name, "ended without being asked to: %v", err)
		c.events.Exited(err)
	}
}

func (c *Client) kill() { _ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGKILL) }

func (c *Client) isStopping() bool {
	select {
	case <-c.stopping:
		return true
	default:
		return false
	}
}

// Stop ends the server, and waits until it has. It is killed if it takes longer
// than the time given.
func (c *Client) Stop(limit time.Duration) {
	c.stopOnce.Do(func() {
		close(c.stopping)
		ctx, cancel := context.WithTimeout(context.Background(), limit)
		defer cancel()
		kill := time.AfterFunc(limit, c.kill)
		defer kill.Stop()
		answered := make(chan struct{})
		if c.call(ctx, "shutdown", nil, func(json.RawMessage, error) { close(answered) }) {
			select {
			case <-answered:
			case <-c.done:
			case <-ctx.Done():
			}
		}
		c.Notify("exit", nil)
		c.put(message{send: func(context.Context) error { return c.conn.Close() }})
		c.closeQueue()
		select {
		case <-c.done:
		case <-ctx.Done():
			c.kill()
			_ = c.conn.Close()
			<-c.done
		}
		c.log.Add(c.server.Name, "stopped")
	})
	<-c.done
}

// Notify sends something that has no reply.
func (c *Client) Notify(method string, params any) {
	c.put(message{send: func(ctx context.Context) error { return c.conn.Notify(ctx, method, params) }})
}

// Provides reports whether the server can do something, by the name that this
// has among its capabilities. As with Encoding, Ready has to be called first.
func (c *Client) Provides(name string) bool { return c.can().provides[name] }

// Triggers reports whether a character is one to ask for something at, such as a
// dot for completionProvider.
func (c *Client) Triggers(name, char string) bool {
	o := c.can().options[name]
	return slices.Contains(o.Triggers, char) || o.First == char || slices.Contains(o.More, char)
}

// Commits returns the characters that put in any completion which has none of its
// own.
func (c *Client) Commits() []string { return c.can().options["completionProvider"].Commit }

// Runs reports whether the server has a command. Some offer those of one editor.
func (c *Client) Runs(command string) bool {
	return slices.Contains(c.can().options["executeCommandProvider"].Commands, command)
}

// Resolves reports whether there is more to ask about each thing in a reply.
func (c *Client) Resolves(name string) bool { return c.can().options[name].Resolve }

// Prepares reports whether the server can be asked first if something has a name
// that can change.
func (c *Client) Prepares(name string) bool { return c.can().options[name].Prepare }

// Encoding returns what the characters of positions are.
func (c *Client) Encoding() Encoding { return c.can().encoding }

// Call sends a request. reply is called on another goroutine. If the context
// ends first, the server is told that nobody waits any more.
func (c *Client) Call(ctx context.Context, method string, params any, reply func(json.RawMessage, error)) {
	if !c.call(ctx, method, params, reply) {
		worker.Go(func() { reply(nil, jsonrpc2.ErrClosed) })
	}
}

func (c *Client) call(ctx context.Context, method string, params any, reply func(json.RawMessage, error)) bool {
	return c.put(message{send: func(context.Context) error {
		if err := ctx.Err(); err != nil {
			worker.Go(func() { reply(nil, err) })
			return nil
		}
		id := jsonrpc2.ID{Num: c.lastID.Add(1)}
		w, err := c.conn.DispatchCall(ctx, method, params, jsonrpc2.PickID(id))
		if err != nil {
			worker.Go(func() { reply(nil, err) })
			return err
		}
		worker.Go(func() {
			var result json.RawMessage
			err := w.Wait(ctx, &result)
			if ctx.Err() != nil {
				c.Notify("$/cancelRequest", map[string]any{"id": id}) // it need not go on
			}
			reply(result, err)
		})
		return nil
	}})
}

func (c *Client) initialize() {
	uri := URI(c.root)
	params := map[string]any{
		"processId":        os.Getpid(),
		"clientInfo":       map[string]any{"name": "heka", "version": version.String()},
		"rootPath":         c.root,
		"rootUri":          uri,
		"workspaceFolders": c.folders(),
		"capabilities": map[string]any{
			"general": map[string]any{"positionEncodings": []string{"utf-8", "utf-16"}},
			"textDocument": map[string]any{
				"synchronization": map[string]any{"didSave": true, "willSave": true, "willSaveWaitUntil": true},
				"definition":      map[string]any{"linkSupport": true},
				"declaration":     map[string]any{"linkSupport": true},
				"typeDefinition":  map[string]any{"linkSupport": true},
				"implementation":  map[string]any{"linkSupport": true},
				"references":      map[string]any{},
				"publishDiagnostics": map[string]any{
					"versionSupport":     true,
					"tagSupport":         map[string]any{"valueSet": []int{1, 2}},
					"relatedInformation": true, "codeDescriptionSupport": true, "dataSupport": true,
				},
				"completion": map[string]any{
					"contextSupport": true,
					// Only these can come later. What to put in cannot: it is
					// needed at once.
					"completionItem": map[string]any{
						"snippetSupport": true, "preselectSupport": true, "documentationFormat": []string{"markdown", "plaintext"},
						"commitCharactersSupport": true, "insertReplaceSupport": true, "labelDetailsSupport": true, "deprecatedSupport": true,
						"tagSupport":            map[string]any{"valueSet": []int{1}},
						"insertTextModeSupport": map[string]any{"valueSet": []int{1, 2}},
						"resolveSupport":        map[string]any{"properties": []string{"documentation", "detail", "additionalTextEdits", "command"}},
					},
					"insertTextMode": 2,
					"completionList": map[string]any{
						"itemDefaults":     []string{"commitCharacters", "editRange", "insertTextFormat", "insertTextMode", "data"},
						"applyKindSupport": true,
					},
				},
				"signatureHelp": map[string]any{
					"signatureInformation": map[string]any{"activeParameterSupport": true, "parameterInformation": map[string]any{"labelOffsetSupport": true}},
				},
				"rename":     map[string]any{"prepareSupport": true},
				"formatting": map[string]any{}, "rangeFormatting": map[string]any{}, "onTypeFormatting": map[string]any{},
				"codeAction": map[string]any{
					"dataSupport": true, "isPreferredSupport": true, "disabledSupport": true,
					"resolveSupport":           map[string]any{"properties": []string{"edit"}},
					"codeActionLiteralSupport": map[string]any{"codeActionKind": map[string]any{"valueSet": []string{"", "quickfix", "refactor", "source", "source.organizeImports"}}},
				},
				"semanticTokens": map[string]any{
					"requests":   map[string]any{"range": true, "full": map[string]any{"delta": true}},
					"tokenTypes": tokenTypes, "tokenModifiers": tokenModifiers, "formats": []string{"relative"},
					"overlappingTokenSupport": false, "multilineTokenSupport": false, "serverCancelSupport": true, "augmentsSyntaxTokens": true,
				},
				"diagnostic": map[string]any{
					"relatedDocumentSupport": true, "relatedInformation": true, "codeDescriptionSupport": true, "dataSupport": true,
					"tagSupport": map[string]any{"valueSet": []int{1, 2}},
				},
				"documentHighlight": map[string]any{}, "linkedEditingRange": map[string]any{}, "foldingRange": map[string]any{"lineFoldingOnly": false},
				"selectionRange": map[string]any{},
				"documentLink":   map[string]any{}, "callHierarchy": map[string]any{}, "typeHierarchy": map[string]any{},
				"colorProvider":  map[string]any{},
				"inlayHint":      map[string]any{"resolveSupport": map[string]any{"properties": []string{"textEdits", "tooltip", "label.tooltip", "label.location"}}},
				"hover":          map[string]any{"contentFormat": []string{"markdown", "plaintext"}},
				"documentSymbol": map[string]any{"hierarchicalDocumentSymbolSupport": true},
			},
			"workspace": map[string]any{
				"configuration": true, "workspaceFolders": true, "symbol": map[string]any{"dynamicRegistration": true}, "applyEdit": true, "executeCommand": map[string]any{"dynamicRegistration": true},
				"semanticTokens":         map[string]any{"refreshSupport": true},
				"diagnostics":            map[string]any{"refreshSupport": true},
				"inlayHint":              map[string]any{"refreshSupport": true},
				"didChangeConfiguration": map[string]any{"dynamicRegistration": true},
				"didChangeWatchedFiles":  map[string]any{"dynamicRegistration": true, "relativePatternSupport": true},
				"fileOperations": map[string]any{
					"dynamicRegistration": true, "willCreate": true, "didCreate": true, "willRename": true, "didRename": true, "willDelete": true, "didDelete": true,
				},
				"workspaceEdit": map[string]any{"documentChanges": true, "resourceOperations": []string{"create", "rename", "delete"}, "failureHandling": "abort"},
			},
		},
	}
	caps := params["capabilities"].(map[string]any)
	caps["window"] = map[string]any{
		"workDoneProgress": true, "showDocument": map[string]any{"support": true},
		"showMessage": map[string]any{"messageActionItem": map[string]any{"additionalPropertiesSupport": true}},
	}
	for name, feature := range caps["textDocument"].(map[string]any) {
		if name != "publishDiagnostics" {
			feature.(map[string]any)["dynamicRegistration"] = true
		}
	}
	if len(c.server.Settings) > 0 {
		params["initializationOptions"] = c.server.Settings
	}
	c.Call(context.Background(), "initialize", params, func(result json.RawMessage, err error) {
		if err == nil {
			err = c.takeCapabilities(result)
		}
		if err != nil {
			if !errors.Is(err, jsonrpc2.ErrClosed) {
				c.log.Add(c.server.Name, "initialize failed: %v", err)
				_ = c.conn.Close()
			}
			return
		}
		c.Notify("initialized", struct{}{})
		c.started.Store(true)
		// Some do not look at what they begin with, and there can be others since.
		if len(c.server.Settings) > 0 || len(*c.settings.Load()) > 0 {
			c.tellSettings()
		}
		c.watch() // what it may have registered before
		if !c.isStopping() {
			c.events.Ready()
		}
	})
}

func (c *Client) folders() []folder {
	return []folder{{URI(c.root), filepath.Base(c.root)}}
}

// Doc is a document as it is at some time.
type Doc struct {
	URI      string
	Language string
	Version  int
	Text     text.Rope
}

// Open tells the server of a document, which is then no longer what the file
// says but what the editor does. One that it knows already is not opened again: a server can say
// at any time that it wants to hear of documents, also while it is told of them.
func (c *Client) Open(d Doc) {
	if !c.can().openClose || c.open[d.URI] {
		return
	}
	c.open[d.URI] = true
	c.put(message{send: func(ctx context.Context) error {
		s := Seen(d.Text.String())
		return c.conn.Notify(ctx, "textDocument/didOpen", didOpen{textDocument{d.URI, languageID(d.Language), &d.Version, &s}})
	}})
}

// knows reports whether a server that wants to hear of documents has heard of one. If not it
// is still to come, with all that has changed by then.
func (c *Client) knows(uri string) bool { return c.open[uri] || !c.can().openClose }

// Change tells the server of a change that made d out of old.
func (c *Client) Change(d Doc, old text.Rope, change edit.ChangeSet) {
	if !c.knows(d.URI) {
		return
	}
	doc := textDocument{URI: d.URI, Version: &d.Version}
	switch c.can().change {
	case syncIncremental:
		c.Notify("textDocument/didChange", didChange{doc, c.can().encoding.changes(old, d.Text, change)})
	case syncFull:
		c.put(message{full: d.URI, send: func(ctx context.Context) error {
			return c.conn.Notify(ctx, "textDocument/didChange", didChange{doc, []ContentChange{{Text: Seen(d.Text.String())}}})
		}})
	}
}

// Save tells the server that a document was written.
func (c *Client) Save(d Doc) {
	if !c.can().save || !c.knows(d.URI) {
		return
	}
	c.put(message{send: func(ctx context.Context) error {
		p := didSave{TextDocument: textDocument{URI: d.URI}}
		if c.can().saveText {
			s := Seen(d.Text.String())
			p.Text = &s
		}
		return c.conn.Notify(ctx, "textDocument/didSave", p)
	}})
}

// Configure gives the server other settings. If it is still starting it is told of them after that.
func (c *Client) Configure(settings map[string]any) {
	c.settings.Store(&settings)
	if c.started.Load() {
		c.tellSettings()
	}
}

// tellSettings sends those that there are by then, so that the last that are sent are the last
// that were given.
func (c *Client) tellSettings() {
	c.put(message{send: func(ctx context.Context) error {
		return c.conn.Notify(ctx, "workspace/didChangeConfiguration", map[string]any{"settings": *c.settings.Load()})
	}})
}

// savedByHand is why a document is written: not after some time, or as it is
// left, which heka does not do.
const savedByHand = 1

// WillSave tells the server that a document is about to be written.
func (c *Client) WillSave(d Doc) {
	if c.can().willSave && c.knows(d.URI) {
		c.Notify("textDocument/willSave", WillSaveParams(d))
	}
}

// ChangesOnSave reports whether the server is to be asked for changes before a
// document is written, with textDocument/willSaveWaitUntil.
func (c *Client) ChangesOnSave() bool { return c.can().waitSave }

// WillSaveParams is what both of these have.
func WillSaveParams(d Doc) any {
	return map[string]any{"textDocument": textDocument{URI: d.URI}, "reason": savedByHand}
}

// Close tells the server that the file is what counts again.
func (c *Client) Close(uri string) {
	if c.can().openClose && c.open[uri] {
		c.Notify("textDocument/didClose", didClose{textDocument{URI: uri}})
	}
	delete(c.open, uri)
}

// handler takes what the server sends. It is called for one message at a time,
// so it must not wait for the server: replies go through the queue as well.
type handler struct{ c *Client }

func (h handler) Handle(_ context.Context, _ *jsonrpc2.Conn, r *jsonrpc2.Request) {
	defer worker.Catch()
	c := h.c
	var params json.RawMessage
	if r.Params != nil {
		params = *r.Params
	}
	if r.Notif {
		switch r.Method {
		case "window/logMessage", "window/showMessage", "$/logTrace":
			var m struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(params, &m) == nil {
				c.log.Add(c.server.Name, "%s", m.Message)
			}
		}
		if !c.isStopping() {
			c.events.Notified(r.Method, params)
		}
		return
	}
	switch r.Method {
	case "workspace/applyEdit", "window/showMessageRequest", "window/showDocument":
		if c.events.Asked != nil && !c.isStopping() {
			c.events.Asked(r.Method, params, func(result any) {
				c.put(message{send: func(ctx context.Context) error { return c.conn.Reply(ctx, r.ID, result) }})
			})
			return
		}
	}
	if strings.HasSuffix(r.Method, "/refresh") && !c.isStopping() {
		c.events.Notified(r.Method, params) // all that it wants is to be asked again
	}
	result, err := c.answer(r.Method, params)
	c.put(message{send: func(ctx context.Context) error {
		if err != nil {
			return c.conn.ReplyWithError(ctx, r.ID, err)
		}
		return c.conn.Reply(ctx, r.ID, result)
	}})
}

// answer returns the reply to a request of the server.
func (c *Client) answer(method string, params json.RawMessage) (any, *jsonrpc2.Error) {
	switch method {
	case "workspace/configuration":
		var p struct {
			Items []struct {
				Section string `json:"section"`
			} `json:"items"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &jsonrpc2.Error{Code: jsonrpc2.CodeInvalidParams, Message: err.Error()}
		}
		out := make([]any, len(p.Items))
		for i, item := range p.Items {
			out[i] = section(c.server.Name, *c.settings.Load(), item.Section)
		}
		return out, nil
	case "workspace/workspaceFolders":
		return c.folders(), nil
	case "client/registerCapability", "client/unregisterCapability":
		f := c.register
		if method == "client/unregisterCapability" {
			f = c.unregister
		}
		if err := f(params); err != nil {
			return nil, &jsonrpc2.Error{Code: jsonrpc2.CodeInvalidParams, Message: err.Error()}
		}
		return nil, nil
	case "window/workDoneProgress/create", "window/showMessageRequest", "workspace/semanticTokens/refresh", "workspace/inlayHint/refresh", "workspace/diagnostic/refresh":
		return nil, nil
	}
	return nil, &jsonrpc2.Error{Code: jsonrpc2.CodeMethodNotFound, Message: "heka has no " + method}
}

// section returns the settings with a name such as a.b, or nil. A server that
// asks for those with its own name means all of them.
func section(server string, settings map[string]any, name string) any {
	if name == "" || name == server {
		if len(settings) == 0 {
			return nil
		}
		return settings
	}
	var at any = settings
	for part := range strings.SplitSeq(name, ".") {
		m, ok := at.(map[string]any)
		if !ok {
			return nil
		}
		at = m[part]
	}
	return at
}
