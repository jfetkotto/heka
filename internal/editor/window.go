package editor

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os/exec"
	"reflect"
	"runtime"
	"slices"

	"github.com/jfetkotto/heka/internal/lsp"
)

type progressed struct {
	s *server
	p lsp.Progress
}

func (m progressed) apply(_ *Editor) {
	i := slices.IndexFunc(m.s.progress, func(p lsp.Progress) bool { return p.Token == m.p.Token })
	switch {
	case m.p.Kind == "end":
		if i >= 0 {
			m.s.progress = slices.Delete(m.s.progress, i, i+1)
		}
	case i >= 0:
		p := &m.s.progress[i]
		if m.p.Message != "" {
			p.Message = m.p.Message
		}
		if m.p.Percent != nil {
			p.Percent = m.p.Percent
		}
		if m.p.Title != "" {
			p.Title = m.p.Title
		}
	case m.p.Kind == "begin":
		m.s.progress = append(m.s.progress, m.p)
	}
}

// Progress returns what a language server is doing that takes time, or "".
func (e *Editor) Progress() string {
	keys := slices.SortedFunc(maps.Keys(e.servers.running), func(a, b serverKey) int {
		if a.name != b.name {
			if a.name < b.name {
				return -1
			}
			return 1
		}
		if a.root < b.root {
			return -1
		}
		return 1
	})
	for _, key := range keys {
		s := e.servers.running[key]
		if n := len(s.progress); n > 0 && s.client != nil {
			p := s.progress[n-1]
			out := key.name + ": " + p.Title
			if p.Percent != nil {
				out += fmt.Sprintf(" %d%%", *p.Percent)
			}
			if p.Message != "" {
				out += " " + p.Message
			}
			return out
		}
	}
	return ""
}

type serverSays struct {
	s *server
	m lsp.Message
}

func (m serverSays) apply(e *Editor) {
	if said := m.s.key.name + ": " + m.m.Text; m.m.Severity == lsp.Error {
		e.fail(errors.New(said))
	} else {
		e.say("%s", said)
	}
}

// registered is sent when what a server can do has changed.
type registered struct {
	s      *server
	reopen bool
}

func (r registered) apply(e *Editor) {
	if !r.s.ready || r.s.client == nil {
		return
	}
	gone := func(pull string) bool {
		return !slices.ContainsFunc(r.s.client.Pulls(), func(p lsp.Pull) bool { return p.ID == pull })
	}
	for _, d := range e.docs {
		if slices.Contains(d.servers, r.s) && r.reopen {
			r.s.client.Open(d.snapshot())
		}
		for k := range r.s.pulled {
			if gone(k.pull) {
				d.diagnose(r.s, &k.pull, nil, nil)
			}
		}
		d.dropUpkeep(r.s) // there can be another way to ask
	}
	maps.DeleteFunc(r.s.pulled, func(k pulledKey, _ pulled) bool { return gone(k.pull) })
	maps.DeleteFunc(r.s.projects, func(pull string, _ *projectPull) bool { return gone(pull) })
	e.keepUp()
}

// userQuestion is something for the user to choose.
type userQuestion struct {
	title   string
	answers []string
	done    func(answer int) // with -1 if none was chosen
}

// askUser asks at once, or as soon as nothing else is being done: what is being
// typed must not be taken for an answer.
func (e *Editor) askUser(q userQuestion) { e.questions = append(e.questions, q) }

func (e *Editor) askNext() {
	if len(e.questions) == 0 || !e.idle() || e.hover != nil {
		return
	}
	q := e.questions[0]
	e.questions = e.questions[1:]
	p := &Picker{Title: q.title, items: q.answers}
	p.accept = func(item int, _ openAs) error { q.done(item); return nil }
	p.dismissed = func() { q.done(-1) }
	e.openPicker(p)
}

// serverAsks is a request of a server that is for the editor to answer.
type serverAsks struct {
	s      *server
	method string
	params json.RawMessage
	reply  func(any)
}

func (m serverAsks) apply(e *Editor) {
	switch m.method {
	case "workspace/applyEdit":
		var p struct {
			Edit json.RawMessage `json:"edit"`
		}
		_ = json.Unmarshal(m.params, &p) // without one there is nothing to do
		wantsEdit{m.s, p.Edit, func(err error) {
			result := map[string]any{"applied": err == nil}
			if err != nil {
				result["failureReason"] = err.Error()
			}
			m.reply(result)
		}}.apply(e)
	case "window/showMessageRequest":
		q, err := lsp.ParseMessage(m.params)
		if err != nil || len(q.Actions) == 0 {
			m.reply(nil)
			serverSays{m.s, q}.apply(e)
			return
		}
		e.askUser(userQuestion{title: m.s.key.name + ": " + q.Text, answers: q.Titles, done: func(n int) {
			if n < 0 {
				m.reply(nil)
			} else {
				m.reply(q.Actions[n])
			}
		}})
		e.settle()
	case "window/showDocument":
		show, err := lsp.ParseShow(m.params)
		if err != nil {
			m.reply(map[string]any{"success": false})
			return
		}
		e.showDocument(m.s, show, func(err error) {
			if err != nil {
				e.fail(err)
			}
			m.reply(map[string]any{"success": err == nil})
		})
		e.settle()
	}
}

// showDocument goes to what a server wants to be seen. If nobody told the server
// to do something, the user is asked first.
func (e *Editor) showDocument(s *server, show lsp.Show, done func(error)) {
	path, isFile := lsp.Path(show.URI)
	open := func() error {
		if !isFile || show.External {
			u, err := url.Parse(show.URI)
			if err != nil {
				return err
			}
			// Whatever else could start any program there is.
			if u.Scheme != "http" && u.Scheme != "https" {
				return fmt.Errorf("heka does not open %s", show.URI)
			}
			if err := e.openURL(show.URI); err != nil {
				return fmt.Errorf("%s cannot be opened: %w", show.URI, err)
			}
			e.say("opened %s", show.URI)
			return nil
		}
		at := lsp.Location{Path: path}
		if show.Selection != nil {
			at.Range = *show.Selection
		}
		if s.client == nil {
			return fmt.Errorf("%s has ended", s.key.name)
		}
		return e.followPlace(s, e.finder(s).place(at))
	}
	if s.commands > 0 && e.idle() {
		done(open())
		return
	}
	e.askUser(userQuestion{title: fmt.Sprintf("%s wants to open %s", s.key.name, show.URI), answers: []string{"Open it", "Do not"}, done: func(n int) {
		if n != 0 {
			done(errors.New("it was not opened"))
			return
		}
		done(open())
	}})
}

// openURL has the system open a web page.
func openURL(address string) error {
	program := "xdg-open"
	if runtime.GOOS == "darwin" {
		program = "open"
	}
	cmd := exec.Command(program, address)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // it can last as long as the browser
	return nil
}

// configureServers gives servers their new settings, if those are all that is
// different about them. It reports whether that is so.
func (e *Editor) configureServers(was, now []lsp.Server) bool {
	if len(was) != len(now) {
		return false
	}
	for i := range was {
		a, b := was[i], now[i]
		a.Settings, b.Settings = nil, nil
		if !reflect.DeepEqual(a, b) {
			return false
		}
	}
	for i := range now {
		if reflect.DeepEqual(was[i].Settings, now[i].Settings) {
			continue
		}
		for _, s := range e.servers.running {
			if s.key.name != now[i].Name {
				continue
			}
			s.conf = now[i]
			if s.client != nil && s.ready {
				s.client.Configure(now[i].Settings)
			}
		}
	}
	return true
}
