package editor

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/sourcegraph/jsonrpc2"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
)

// pulledKey is for the answers about a file, one for each kind of diagnostics that
// a server is asked for.
type pulledKey struct{ pull, path string }

// pulled is the last answer about a file.
type pulled struct {
	id   string // to ask if it is still so, or ""
	list []lsp.Diagnostic
	// own is set if the file was asked about by itself. That is newer than what is
	// said of all files, for as long as it is open.
	own bool
}

// projectPull is how a server is asked about all files.
type projectPull struct {
	asked, stale, waits, due bool
	run, failed              int
	cancel                   context.CancelFunc // nil if nothing is on its way
}

// projectDelay is how long nothing is to be typed before a server has to look at
// all files again.
const projectDelay = time.Second

// known returns all that a server found, by path. What it both said by itself and
// answered is there once.
func (s *server) known() map[string][]lsp.Diagnostic {
	type same struct { // for two that sameDiagnostic is true of, in one place
		at            lsp.Range
		severity      lsp.Severity
		code, message string
	}
	of := func(l lsp.Diagnostic) same { return same{l.Range, l.Severity, l.Code, l.Message} }
	out := maps.Clone(s.diagnostics)
	for k, p := range s.pulled {
		if len(p.list) > 0 {
			list := slices.Clip(out[k.path])
			seen := make(map[same]bool, len(list)+len(p.list)) // there can be too many to compare each with each
			for _, l := range list {
				seen[of(l)] = true
			}
			for _, l := range p.list {
				if !seen[of(l)] {
					seen[of(l)] = true
					list = append(list, l)
				}
			}
			out[k.path] = list
		}
	}
	return out
}

// takeReports takes in what a server answered. If it was asked about one document,
// that is d, as of a version. Else d is nil.
func (e *Editor) takeReports(s *server, pull string, reports []lsp.Report, d *Document, version int) {
	for i, r := range reports {
		if d != nil && i == 0 {
			r.Path, r.Version = d.path, &version
		}
		k := pulledKey{pull, r.Path}
		was := s.pulled[k]
		if was.own && d == nil {
			continue
		}
		p := pulled{r.ID, r.List, d != nil && i == 0 || was.own}
		if r.Unchanged {
			p.list = was.list // and yet it can be elsewhere, in a text that has changed
		}
		s.pulled[k] = p
		if o, _ := e.docOrPath(r.Path); o != nil && slices.Contains(o.servers, s) {
			o.diagnose(s, &pull, r.Version, p.list)
		}
	}
}

// forgetPulled is called when a document is closed. What is asked about all files
// has it again, and without that nothing would ever say that it is mended.
func (s *server) forgetPulled(uri string) {
	path, _ := lsp.Path(uri)
	for k, p := range s.pulled {
		if k.path != path {
			continue
		}
		if s.projects[k.pull] == nil {
			delete(s.pulled, k)
			continue
		}
		p.own = false
		s.pulled[k] = p
	}
	s.outdateProject()
}

func (s *server) outdateProject() {
	for _, p := range s.projects {
		p.stale = true
	}
}

// changedFor is called when a document that a server has is changed, which can
// change what is wrong with others.
func (e *Editor) changedFor(s *server, d *Document) {
	s.outdateProject()
	for _, o := range e.docs {
		for _, u := range o.upkeep {
			if o != d && u.s == s && u.kind == pulls && u.pull.InterFile {
				u.stale = true
			}
		}
	}
}

// pullProjects asks the servers that can be asked about all files at once.
func (e *Editor) pullProjects() {
	for _, s := range e.servers.running {
		if !s.ready || s.client == nil {
			continue
		}
		for _, pull := range s.client.Pulls() {
			if !pull.Workspace {
				continue
			}
			p := s.projects[pull.ID]
			if p == nil {
				p = &projectPull{}
				s.projects[pull.ID] = p
			}
			switch {
			// A server can keep the question until it has something new to say, so
			// one that is on its way is left alone.
			case p.cancel != nil || p.asked && !p.stale || p.waits:
			case p.due || !p.asked:
				e.pullProject(s, pull.ID, p)
			default:
				p.waits = true
				edits, gone, messages := e.edits, s.gone, e.messages
				time.AfterFunc(projectDelay*time.Duration(1+p.failed), func() {
					select {
					case messages <- projectDue{p, edits}:
					case <-gone:
					}
				})
			}
		}
	}
}

type projectDue struct {
	p     *projectPull
	edits int
}

func (m projectDue) apply(e *Editor) {
	m.p.waits = false
	m.p.due = e.edits == m.edits
	e.keepUp()
}

func (e *Editor) pullProject(s *server, pull string, p *projectPull) {
	ctx, cancel := context.WithCancel(context.Background())
	p.asked, p.stale, p.due, p.cancel = true, false, false, cancel
	p.run++
	ids := []map[string]string{}
	for k, was := range s.pulled {
		if k.pull == pull && was.id != "" && !was.own {
			ids = append(ids, map[string]string{"uri": lsp.URI(k.path), "value": was.id})
		}
	}
	slices.SortFunc(ids, func(a, b map[string]string) int { return strings.Compare(a["uri"], b["uri"]) })
	params := map[string]any{"previousResultIds": ids}
	if pull != "" {
		params["identifier"] = pull
	}
	m := projectPulled{s: s, pull: pull, p: p, run: p.run}
	gone, messages := s.gone, e.messages
	s.client.Call(ctx, "workspace/diagnostic", params, func(answer json.RawMessage, err error) {
		if m.err = err; err == nil {
			m.reports, m.err = lsp.ParseWorkspaceReport(answer)
		}
		select {
		case messages <- m:
		case <-gone:
		}
	})
}

// projectPulled is the answer to pullProject.
type projectPulled struct {
	s       *server
	pull    string
	p       *projectPull
	run     int
	reports []lsp.Report
	err     error
}

func (m projectPulled) apply(e *Editor) {
	p := m.p
	if p.run != m.run || p.cancel == nil || e.servers.running[m.s.key] != m.s {
		return
	}
	p.cancel()
	p.cancel = nil
	switch {
	case m.err == nil:
		p.failed = 0
		if m.s.client != nil {
			e.takeReports(m.s, m.pull, m.reports, nil, 0)
		}
	case lsp.AskAgain(m.err) && p.failed < maxUpkeepFails:
		p.failed++
		p.stale = true
	case !errors.Is(m.err, jsonrpc2.ErrClosed):
		e.servers.log.Add(m.s.key.name, "no diagnostics of the workspace: %v", m.err)
	}
	e.keepUp()
}

// gotoRelated goes to what has to do with what was found at the cursor, or has one
// of several chosen.
func (e *Editor) gotoRelated() {
	d := e.view.doc
	found := e.diagnosticsAt()
	if len(found) == 0 {
		if o, ok := e.DiagnosticHere(); ok {
			found = append(found, o)
		}
	}
	var places []*place
	var labels []string
	var from *server
	for _, o := range found {
		if len(o.Related) == 0 || o.server.client == nil || from != nil && from != o.server {
			continue
		}
		from = o.server
		f := e.finder(from)
		for i, r := range o.Related {
			p := &place{doc: d, path: d.path, at: edit.Point(o.places[i].Anchor)}
			if o.places[i].Anchor < 0 {
				p = f.place(r.Location)
			}
			places, labels = append(places, p), append(labels, r.Message)
		}
	}
	switch len(places) {
	case 0:
		e.nothing("goto_related", "diagnostics", "nothing here has to do with another place")
	case 1:
		e.fail(e.followPlace(from, places[0]))
	default:
		e.pickPlace("Related to error", places, labels, func(p *place) error { return e.followPlace(from, p) }, nil, nil)
	}
}
