package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/text"
)

// servers are the language servers that run, and what they and others said.
type servers struct {
	running map[serverKey]*server
	log     lsp.Log
	missing map[string]bool // programs that it was said of that they are missing
}

// serverKey tells servers apart: there is one for each project.
type serverKey struct{ name, root string }

// server is a language server from its start to its end. One that is started
// again is another, so what is still to come from the first is not mixed up
// with it.
type server struct {
	key     serverKey
	conf    lsp.Server
	client  *lsp.Client // nil if it does not run
	missing bool        // it does not run as there is no such program
	ready   bool        // whether it knows the documents
	crashes []time.Time
	// diagnostics is what it last found in each file, by path.
	diagnostics map[string][]lsp.Diagnostic
	// pulled is what it answered when asked for diagnostics, and projects is how it
	// is asked about all files at once, by the name of each kind.
	pulled   map[pulledKey]pulled
	projects map[string]*projectPull
	progress []lsp.Progress    // what it is doing now, the latest last
	commands []*runningCommand // what it was told to do that is not done, the oldest first
	gone     chan struct{}     // closed when nobody listens to it any more
}

// runningCommand is something that a server was told to do.
type runningCommand struct {
	// knows has the versions of the documents that the server had seen by then, or when an edit
	// of it was last answered. An edit that does not say which it is for is for those, however
	// much was typed since.
	knows map[string]int
}

const (
	// A server that ends this often in this time is not started again.
	maxCrashes = 3
	crashTime  = 5 * time.Minute
	// stopTime is how long a server has to end.
	stopTime = time.Second
)

type serverReady struct{ s *server }

func (m serverReady) apply(e *Editor) {
	s := m.s
	if e.servers.running[s.key] != s || s.client == nil {
		return
	}
	s.ready = true
	for _, d := range e.docs {
		if slices.Contains(d.servers, s) {
			s.client.Open(d.snapshot())
		}
	}
	e.keepUp()
}

type serverExited struct {
	s   *server
	err error
}

func (m serverExited) apply(e *Editor) {
	s := m.s
	if e.servers.running[s.key] != s {
		return
	}
	if !s.ready && s.conf.Optional {
		// What has the name of it can be something else, such as what rustup puts there for
		// programs that it could install.
		s.client = nil
		e.say("%s does not start: see :lsp-log", s.key.name)
		return
	}
	s.client, s.ready = nil, false
	now := e.now()
	s.crashes = append(slices.DeleteFunc(s.crashes, func(t time.Time) bool { return now.Sub(t) > crashTime }), now)
	if len(s.crashes) >= maxCrashes {
		for _, d := range e.docs {
			d.undiagnose(s)
		}
		e.fail(fmt.Errorf("%s keeps ending (%w): see :lsp-log, and :lsp-restart to try again", s.key.name, m.err))
		return
	}
	e.say("%s ended (%v), and is started again", s.key.name, m.err)
	again := e.startServer(s.conf, s.key, s.crashes)
	for _, d := range e.docs {
		d.undiagnose(s)
		if i := slices.Index(d.servers, s); i >= 0 {
			d.servers[i] = again
		}
	}
}

// startServer runs a server. If that fails there is one all the same, which does
// nothing, so that it is not tried for each file.
func (e *Editor) startServer(conf lsp.Server, key serverKey, crashes []time.Time) *server {
	s := &server{key: key, conf: conf, crashes: crashes, diagnostics: map[string][]lsp.Diagnostic{}, pulled: map[pulledKey]pulled{}, projects: map[string]*projectPull{}, gone: make(chan struct{})}
	if e.servers.running == nil {
		e.servers.running, e.servers.missing = map[serverKey]*server{}, map[string]bool{}
	}
	e.servers.running[key] = s
	send := func(m Message) {
		select {
		case e.messages <- m:
		case <-s.gone:
		}
	}
	client, err := lsp.Start(conf, key.root, &e.servers.log, lsp.Events{
		Ready:  func() { send(serverReady{s}) },
		Exited: func(err error) { send(serverExited{s, err}) },
		Notified: func(method string, params json.RawMessage) {
			switch method {
			case "$/progress":
				if p, ok := lsp.ParseProgress(params); ok {
					send(progressed{s, p})
				}
				return
			case "window/showMessage":
				if m, err := lsp.ParseMessage(params); err == nil {
					send(serverSays{s, m})
				}
				return
			case "workspace/semanticTokens/refresh":
				send(outdated{s, tokens})
				return
			case "workspace/diagnostic/refresh":
				send(outdated{s, pulls})
				return
			case "workspace/inlayHint/refresh":
				send(outdated{s, inlays})
				return
			case "textDocument/publishDiagnostics":
			default:
				return
			}
			found, err := lsp.ParseDiagnostics(params)
			if err != nil {
				e.servers.log.Add(key.name, "what it found is of no use: %v", err)
				return
			}
			send(published{s, found})
		},
		Asked: func(method string, params json.RawMessage, reply func(any)) {
			send(serverAsks{s, method, params, reply})
		},
		Registered: func(reopen bool) { send(registered{s, reopen}) },
	})
	if err != nil {
		e.servers.log.Add(key.name, "not started: %v", err)
		s.missing = errors.Is(err, exec.ErrNotFound)
		switch {
		case conf.Optional && s.missing:
		case !s.missing:
			e.fail(fmt.Errorf("%s does not start: %w", key.name, err))
		case !e.servers.missing[conf.Command[0]]:
			// Many do without it, so it is said once and not as an error.
			e.servers.missing[conf.Command[0]] = true
			if e.status == "" {
				e.say("%v", s.notInstalled())
			}
		}
		return s
	}
	s.client = client
	return s
}

// notInstalled returns what to say of a server that is missing.
func (s *server) notInstalled() error {
	return fmt.Errorf("%s is not installed, so there is no language server for %s", s.conf.Command[0], strings.Join(s.conf.Languages, ", "))
}

// attach gives a document to the servers for its language.
func (e *Editor) attach(d *Document) {
	if d.path == "" || d.Language() == "" {
		return
	}
	d.uri = lsp.URI(d.path)
	for _, conf := range e.options.Servers {
		if !slices.Contains(conf.Languages, d.Language()) {
			continue
		}
		key := serverKey{conf.Name, e.rootFor(d, conf)}
		s := e.servers.running[key]
		if s == nil {
			s = e.startServer(conf, key, nil)
		}
		d.servers = append(d.servers, s)
		if s.ready {
			s.client.Open(d.snapshot())
			d.diagnose(s, nil, nil, s.diagnostics[d.path]) // what is known of the file
			for k, p := range s.pulled {
				if k.path == d.path {
					d.diagnose(s, &k.pull, nil, p.list)
				}
			}
		}
	}
}

// detach takes a document away from its servers. They go on running, as the next
// file is often of the same project.
func (e *Editor) detach(d *Document) {
	for _, s := range d.servers {
		if s.ready {
			s.client.Close(d.uri)
			s.forgetPulled(d.uri)
		}
	}
	d.dropUpkeep(nil)
	d.servers, d.diagnostics, d.past = nil, nil, nil
}

// snapshot returns the document as servers are told of it.
func (d *Document) snapshot() lsp.Doc {
	return lsp.Doc{URI: d.uri, Language: d.Language(), Version: d.version, Text: d.text}
}

// tellChange tells the servers of a change that was made to a document.
func (d *Document) tellChange(old text.Rope, c edit.ChangeSet) {
	for _, s := range d.servers {
		if s.ready {
			s.client.Change(d.snapshot(), old, c)
		}
	}
}

func (d *Document) tellSaved() {
	for _, s := range d.servers {
		if s.ready {
			s.client.Save(d.snapshot())
		}
	}
}

// StopServers ends all language servers, and returns when they have.
func (e *Editor) StopServers() {
	e.stopServers(func(*server) bool { return true })
}

func (e *Editor) stopServers(which func(*server) bool) (n int) {
	var all sync.WaitGroup
	for key, s := range e.servers.running {
		if !which(s) {
			continue
		}
		delete(e.servers.running, key)
		close(s.gone)
		if s.client != nil {
			n++
			all.Go(func() { s.client.Stop(stopTime) })
		}
		for _, d := range e.docs {
			d.undiagnose(s)
			d.servers = slices.DeleteFunc(d.servers, func(o *server) bool { return o == s })
		}
	}
	all.Wait()
	return n
}

// restartServers ends all servers, and starts those for the open documents.
func (e *Editor) restartServers() error {
	e.StopServers()
	e.servers.missing = map[string]bool{}
	for _, d := range e.docs {
		e.attach(d)
	}
	var names []string
	for key, s := range e.servers.running {
		if s.client != nil {
			names = append(names, key.name)
		}
	}
	if len(names) == 0 {
		return errors.New("there is no language server for what is open")
	}
	slices.Sort(names)
	e.say("started: %s", strings.Join(slices.Compact(names), ", "))
	return nil
}

const logTitle = "[lsp log]"

// showLog shows what the servers said so far, at its end.
func (e *Editor) showLog() error {
	said := e.servers.log.String()
	if said == "" {
		return errors.New("no language server has run")
	}
	i := slices.IndexFunc(e.docs, func(d *Document) bool { return d.title == logTitle })
	if i < 0 {
		d := newDocument()
		d.title = logTitle
		e.docs = append(e.docs, d)
		i = len(e.docs) - 1
	}
	d := e.docs[i]
	e.show(d)
	e.changeLines(difference(d.text.String(), said))
	d.history.MarkSaved() // nothing is lost with it
	end := d.text.LineStart(lastLine(d.text))
	e.setSelection(e.view, edit.Select(0, edit.Point(end)))
	return nil
}
