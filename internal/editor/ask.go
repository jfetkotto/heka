package editor

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sourcegraph/jsonrpc2"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/text"
)

// asking is what a language server was asked by a key. The next key means that
// the user no longer waits: an answer that moves the cursor while something is
// being typed does harm.
type asking struct {
	run    int // counts the questions, to know the answer to an old one
	cancel context.CancelFunc
}

// slowAnswer is how long nothing is said about waiting.
const slowAnswer = 300 * time.Millisecond

func (e *Editor) stopAsking() {
	if e.asking.cancel != nil {
		e.asking.cancel()
		e.asking.cancel = nil
	}
}

// question is something to ask a server about the document.
type question struct {
	method string // without textDocument/
	// provider is what a server says it can do, without Provider, or "" if that
	// is method.
	provider string
	what     string // for messages
	params   map[string]any
	// read makes something to do of the answer. It is called on another
	// goroutine.
	read func(s *server, answer json.RawMessage) (func(*Editor), error)
}

type answered struct {
	s   *server
	run int
	do  func(*Editor)
	err error
}

func (a answered) apply(e *Editor) {
	if e.asking.run != a.run || e.asking.cancel == nil {
		return
	}
	e.stopAsking()
	e.status, e.statusErr = "", false
	switch {
	case a.err != nil:
		e.fail(a.err)
	case a.s.client == nil: // since it has answered, and most of what there is to do needs it
		e.fail(a.s.ended())
	default:
		a.do(e)
	}
	e.settle()
}

type slow struct {
	run  int
	name string
}

func (s slow) apply(e *Editor) {
	if e.asking.run == s.run && e.asking.cancel != nil {
		e.say("waiting for %s…", s.name)
	}
}

// serverFor returns a server of the document that can do something, or any if method is "".
func (e *Editor) serverFor(method, what string) (*server, error) {
	d := e.view.doc
	if len(d.servers) == 0 {
		if lang := d.Language(); lang != "" {
			return nil, fmt.Errorf("there is no language server for %s", lang)
		}
		return nil, errors.New("there is no language server for this")
	}
	var err error
	for _, s := range d.servers {
		switch {
		case s.missing:
			err = cmp.Or(err, s.notInstalled())
		case s.client == nil:
			err = cmp.Or(err, fmt.Errorf("%s is not running: see :lsp-log", s.key.name))
		case !s.ready:
			err = cmp.Or(err, fmt.Errorf("%s is still starting", s.key.name))
		case !s.provides(method):
			err = cmp.Or(err, fmt.Errorf("%s has no %s", s.key.name, what))
		default:
			return s, nil
		}
	}
	return nil, err
}

// ask asks a server about what is at the cursor.
func (e *Editor) ask(q question) {
	s, err := e.serverFor(cmp.Or(q.provider, q.method), q.what)
	if err != nil {
		e.fail(err)
		return
	}
	d := e.view.doc
	params := map[string]any{
		"textDocument": map[string]any{"uri": d.uri},
		"position":     s.client.Encoding().Position(d.text, e.cursor(e.view)),
	}
	maps.Copy(params, q.params)
	e.request(s, "textDocument/"+q.method, params, q.read)
}

// request asks a server something, for as long as no key is pressed.
func (e *Editor) request(s *server, method string, params any, read func(*server, json.RawMessage) (func(*Editor), error)) {
	e.stopAsking()
	ctx, cancel := context.WithCancel(context.Background())
	e.asking.run++
	e.asking.cancel = cancel
	run, send := e.asking.run, e.sender(ctx)
	late := time.AfterFunc(slowAnswer, func() { send(slow{run, s.key.name}) })
	s.client.Call(ctx, method, params, func(answer json.RawMessage, err error) {
		late.Stop()
		var do func(*Editor)
		if err == nil {
			do, err = read(s, answer)
		}
		send(answered{s, run, do, serverError(s, err)})
	})
	// The keys that follow in a macro are for where the answer leads to.
	if len(e.repeats.playing) > 0 || e.repeats.repeating {
		enough := time.After(5 * time.Second)
		for e.asking.run == run && e.asking.cancel != nil {
			select {
			case m := <-e.messages:
				e.Handle(m)
			case <-enough:
				e.stopAsking()
				e.fail(fmt.Errorf("%s does not answer", s.key.name))
			}
		}
	}
}

func (s *server) ended() error { return fmt.Errorf("%s has ended", s.key.name) }

// serverError returns an error as it is to be shown.
func serverError(s *server, err error) error {
	var reply *jsonrpc2.Error
	switch {
	case err == nil:
		return nil
	case errors.Is(err, jsonrpc2.ErrClosed):
		return s.ended()
	case errors.As(err, &reply):
		return fmt.Errorf("%s: %s", s.key.name, strings.ReplaceAll(reply.Message, "\n", " "))
	}
	return fmt.Errorf("%s: %w", s.key.name, err)
}

// finder turns what servers say of files into places. It can be used on another
// goroutine.
type finder struct {
	enc  lsp.Encoding
	open map[string]text.Rope // what is being edited, by path
	// seen has the files looked at so far, by the path that the server has.
	seen map[string]found
}

type found struct {
	path string
	text text.Rope
}

func (e *Editor) finder(s *server) *finder {
	f := &finder{s.client.Encoding(), map[string]text.Rope{}, map[string]found{}}
	for _, d := range e.docs {
		if d.path != "" && d.hex != nil {
			f.open[d.path] = d.hex.side.text // servers know nothing of the dump
		} else if d.path != "" {
			f.open[d.path] = d.text
		}
	}
	return f
}

// file returns a file as it is in the editor, or else on disk. One that is open
// keeps its path, where a server may have followed a link: it must not be
// opened again as another.
func (f *finder) file(path string) found {
	if got, ok := f.seen[path]; ok {
		return got
	}
	got := found{path: path}
	if t, ok := f.open[path]; ok {
		got.text = t
	} else if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		for name, t := range f.open {
			if other, err := os.Stat(name); err == nil && os.SameFile(info, other) {
				got = found{name, t}
			}
		}
		if got.path == path {
			if data, err := os.ReadFile(path); err == nil {
				s, _ := charset.Decode(string(data))
				got.text = text.New(s)
			}
		}
	}
	f.seen[path] = got
	return got
}

// place returns the place that a range of a file starts at.
func (f *finder) place(l lsp.Location) *place {
	file := f.file(l.Path)
	d := &Document{path: file.path, text: file.text}
	at := f.enc.Offset(d.text, l.Range.Start)
	line := d.text.Line(at)
	return &place{path: file.path, line: line, col: at - d.text.LineStart(line), text: lineText(d, line)}
}

// gotoAnswer asks for places, and goes to the one there is or has one chosen.
func (e *Editor) gotoAnswer(method, what, title string, params map[string]any) {
	var f *finder
	if s, err := e.serverFor(method, what); err == nil {
		f = e.finder(s)
	}
	e.ask(question{method: method, what: what, params: params, read: func(s *server, answer json.RawMessage) (func(*Editor), error) {
		locations, err := lsp.ParseLocations(answer)
		if err != nil {
			return nil, err
		}
		places := f.places(locations)
		return func(e *Editor) { e.choosePlace(s, places, what, title) }, nil
	}})
}

// places returns where locations are, each once and in their order.
func (f *finder) places(locations []lsp.Location) []*place {
	var places []*place
	for _, l := range locations {
		places = append(places, f.place(l))
	}
	compare := func(a, b *place) int {
		return cmp.Or(cmp.Compare(a.path, b.path), cmp.Compare(a.line, b.line), cmp.Compare(a.col, b.col))
	}
	slices.SortFunc(places, compare)
	return slices.CompactFunc(places, func(a, b *place) bool { return compare(a, b) == 0 })
}

// choosePlace goes to the only place there is, or has one chosen.
func (e *Editor) choosePlace(s *server, places []*place, what, title string) {
	switch len(places) {
	case 0:
		e.miss("there is no %s", what)
	case 1:
		e.fail(e.followPlace(s, places[0]))
	default:
		e.pickPlace(title, places, nil, func(p *place) error { return e.followPlace(s, p) }, nil, nil)
	}
}

// followPlace goes to a place that a server gave.
func (e *Editor) followPlace(s *server, p *place) error {
	e.home = s.key.root
	defer func() { e.home = "" }()
	if d, _ := e.docOrPath(p.path); d != nil {
		p = &place{at: p.in(d), doc: d}
	}
	var err error
	e.jump(func() { err = e.goTo(p) })
	return err
}

// rootFor returns the directory of the server to give a document to. A file
// outside of any project that one came to from another, as those of a library
// are, stays with the server that led there, which knows it already.
func (e *Editor) rootFor(d *Document, conf lsp.Server) string {
	root := conf.Root(d.path)
	if d.home == "" || e.servers.running[serverKey{conf.Name, root}] != nil {
		return root
	}
	if rel, err := filepath.Rel(d.home, d.path); err == nil && filepath.IsLocal(rel) {
		return root
	}
	return d.home
}

// symbolRange returns the range of a symbol's name in a document.
func symbolRange(enc lsp.Encoding, d *Document, s lsp.Symbol) edit.Range {
	return edit.Range{Anchor: enc.Offset(d.text, s.Range.Start), Head: enc.Offset(d.text, s.Range.End)}
}

// pickSymbol has a symbol of the document chosen.
func (e *Editor) pickSymbol() {
	d, at := e.view.doc, e.cursor(e.view)
	e.ask(question{method: "documentSymbol", what: "symbols", read: func(s *server, answer json.RawMessage) (func(*Editor), error) {
		symbols, err := lsp.ParseSymbols(answer)
		if err != nil {
			return nil, err
		}
		return func(e *Editor) {
			if len(symbols) == 0 {
				e.miss("there are no symbols")
				return
			}
			enc := s.client.Encoding()
			p := &Picker{Title: "Symbols", lasts: true}
			inside := 0
			for i, sym := range symbols {
				p.items = append(p.items, sym.Name)
				p.details = append(p.details, sym.Kind)
				p.graph = append(p.graph, strings.Repeat("  ", sym.Depth))
				name := symbolRange(enc, d, sym)
				p.places = append(p.places, &place{path: d.path, doc: d, at: name, size: name.Len()})
				if enc.Offset(d.text, sym.Whole.Start) <= at && at < enc.Offset(d.text, sym.Whole.End) {
					inside = i
				}
			}
			p.source = func(item int) (*Document, string) {
				if d := p.places[item].doc; d != nil {
					return d, ""
				}
				return e.docOrPath(p.places[item].path)
			}
			p.reveal = func(d *Document, item int) edit.Range { return p.places[item].in(d) }
			p.accept = func(item int, as openAs) error {
				return e.splitAnd(as, func() error { return e.followPlace(s, p.places[item].start()) })
			}
			p.at = func(item int) (*place, string) { return p.places[item], "" }
			e.openPicker(p)
			p.move(inside) // the one that the cursor is in
		}, nil
	}})
}

// splitAnd does something in this view, or in a new one.
func (e *Editor) splitAnd(as openAs, f func() error) error {
	if as != openHere {
		if err := e.splitView(as == openBeside); err != nil {
			return err
		}
	}
	return f()
}

// pickWorkspaceSymbol has a symbol of the project chosen. There are too many to
// have them all, so the server looks for what is typed.
func (e *Editor) pickWorkspaceSymbol() {
	s, err := e.serverFor("workspaceSymbol", "symbols of the workspace")
	if err != nil {
		e.fail(err)
		return
	}
	enc := s.client.Encoding()
	p := &Picker{Title: "Workspace symbols", search: &searching{ranked: true}, lasts: true, again: e.pickWorkspaceSymbol, server: s}
	p.source = func(item int) (*Document, string) { return e.docOrPath(p.search.symbols[item].Path) }
	p.reveal = func(d *Document, item int) edit.Range {
		if at := p.search.at[item]; at != nil {
			return at.in(d)
		}
		return symbolRange(enc, d, p.search.symbols[item])
	}
	p.pinned = func(d *Document) {
		for i, sym := range p.search.symbols {
			if p.search.at[i] == nil && sym.Path == d.path {
				if at := e.pin(enc, sym.Path, sym.Range); at != nil {
					p.search.at[i] = at
					p.places = append(p.places, at)
				}
			}
		}
	}
	p.accept = func(item int, as openAs) error {
		sym := p.search.symbols[item]
		return e.splitAnd(as, func() error {
			if at := p.search.at[item]; at != nil {
				return e.followPlace(s, at.start())
			}
			if s.client == nil {
				return s.ended()
			}
			return e.followPlace(s, e.finder(s).place(lsp.Location{Path: sym.Path, Range: sym.Range}))
		})
	}
	f := e.finder(s)
	p.at = func(item int) (*place, string) {
		if at := p.search.at[item]; at != nil {
			return at, ""
		}
		sym := p.search.symbols[item]
		return f.place(lsp.Location{Path: sym.Path, Range: sym.Range}), ""
	}
	p.prompt = &Prompt{cancel: e.closePicker, changed: func(line string) {
		p.stop()
		p.note, p.loading, p.search.stale = "", true, true
		p.search.run++
		if s.client == nil { // it can end while the list is open
			symbolsFound{p, p.search.run, line, nil, s.ended()}.apply(e)
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		p.cancel = cancel
		run, send := p.search.run, e.sender(ctx)
		s.client.Call(ctx, "workspace/symbol", map[string]any{"query": line}, func(answer json.RawMessage, err error) {
			var symbols []lsp.Symbol
			if err == nil {
				symbols, err = lsp.ParseSymbols(answer)
			}
			send(symbolsFound{p, run, line, symbols, serverError(s, err)})
		})
	}}
	e.openPicker(p)
	p.prompt.changed("")
}

type symbolsFound struct {
	picker  *Picker
	run     int
	query   string
	symbols []lsp.Symbol
	err     error
}

func (f symbolsFound) apply(e *Editor) {
	p := f.picker
	if e.picker != p || p.search.run != f.run {
		return
	}
	p.search.clear(p)
	p.loading = false
	if f.err != nil {
		p.note = f.err.Error()
	}
	p.search.symbols, p.search.at, p.places = f.symbols, make([]*place, len(f.symbols)), nil
	pinAll(e, p)
	query := regexp.MustCompile("(?i)" + regexp.QuoteMeta(f.query)) // one letter can be longer than its other case
	for _, s := range f.symbols {
		name := (&Document{path: s.Path}).Name()
		p.items = append(p.items, s.Name)
		p.details = append(p.details, fmt.Sprintf("%s  %s:%d", s.Kind, name, s.Range.Start.Line+1))
		var mark [2]int
		if at := query.FindStringIndex(s.Name); at != nil {
			mark = [2]int(at)
		}
		p.search.marks = append(p.search.marks, mark)
	}
	p.filter(false)
	e.settlePicker()
}
