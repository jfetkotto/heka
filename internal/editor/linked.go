package editor

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
)

// linkedDelay is how long the cursor is to rest in a place before the server is
// asked what is linked to it. It is short, as what follows can be a change.
const linkedDelay = 50 * time.Millisecond

// linked is the places in a document that have the same name as the one at the
// cursor, and are to keep it: the two tags of an element in HTML.
type linked struct {
	doc     *Document
	version int // that the places are in
	at      int // the cursor that they were asked for
	run     int
	cancel  context.CancelFunc

	places  []span
	here    int // the one with the cursor
	name    *regexp.Regexp
	changed bool
	// typing is set during a change of the user's, and copying during that which
	// makes the others the same.
	typing, copying bool
}

type span struct{ from, to int }

// anyName is what a name can be if the server does not say.
var anyName = regexp.MustCompile("^[^\\s<>\"'`=/]*$")

func (l *linked) forget() {
	l.places, l.changed = nil, false
}

// change keeps the places where they are. If what changes is not all in the one at
// the cursor, they are no longer linked as far as heka knows.
func (l *linked) change(d *Document, c edit.ChangeSet) {
	if l.doc != d || len(l.places) == 0 {
		return
	}
	if !l.copying {
		here := l.places[l.here]
		for x := range c.Changes() {
			if !l.typing || x.From < here.from || x.To > here.to {
				l.forget()
				return
			}
		}
		l.changed = true
	}
	for i, p := range l.places {
		l.places[i] = span{c.MapPos(p.from, edit.Before), c.MapPos(p.to, edit.After)}
	}
	l.version = d.version
}

// copyLinked makes the other places the same as the one that was changed. That is a
// part of the same step to undo.
func (e *Editor) copyLinked() {
	l, v := &e.linked, e.view
	if !l.changed {
		return
	}
	l.changed = false
	t := v.doc.text
	name := t.Text(l.places[l.here].from, l.places[l.here].to)
	// A space after the name of a tag is the end of it, and not a part.
	if l.doc != v.doc || l.version != v.doc.version || len(v.sel.Ranges()) > 1 || name != "" && !l.name.MatchString(name) {
		l.forget()
		return
	}
	var changes []edit.Change
	for i, p := range l.places {
		if i != l.here && t.Text(p.from, p.to) != name {
			changes = append(changes, edit.Change{From: p.from, To: p.to, Text: name})
		}
	}
	if len(changes) == 0 {
		return
	}
	c, err := edit.NewChangeSet(t.Len(), changes...)
	if err != nil {
		l.forget()
		return
	}
	if m := e.completion; m != nil && m.doc == v.doc {
		m.start = c.MapPos(m.start, edit.Before)
	}
	l.copying = true
	e.apply(c, v.sel.Map(c))
	l.copying = false
}

// findLinked sees to it that the places are those for where the cursor is.
func (e *Editor) findLinked() {
	l, d, at := &e.linked, e.view.doc, e.cursor(e.view)
	if l.doc == d && l.version == d.version {
		if n := len(l.places); n == 0 && l.at == at || n > 0 && l.places[l.here].from <= at && at <= l.places[l.here].to {
			return
		}
	}
	if l.cancel != nil {
		l.cancel()
	}
	*l = linked{doc: d, version: d.version, at: at, run: l.run + 1}
	inName := at < d.text.Len() && wordByte(d.text.Byte(at)) || at > 0 && wordByte(d.text.Byte(at-1))
	if !e.options.LinkedEditing || !inName || e.playingBack() {
		return
	}
	s, err := e.serverFor("linkedEditingRange", "linked editing")
	if err != nil {
		return // it is not asked for by the user, so nothing is said
	}
	ctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	run, send := l.run, e.sender(ctx)
	time.AfterFunc(linkedDelay, func() { send(linkedDue{run, ctx, s}) })
}

type linkedDue struct {
	run int
	ctx context.Context
	s   *server
}

func (m linkedDue) apply(e *Editor) {
	l := &e.linked
	if l.run != m.run || l.doc.version != l.version || m.s.client == nil || !slices.Contains(l.doc.servers, m.s) {
		return
	}
	t, enc, send := l.doc.text, m.s.client.Encoding(), e.sender(m.ctx)
	m.s.client.Call(m.ctx, "textDocument/linkedEditingRange", positionParams(l.doc, enc, l.at), func(answer json.RawMessage, err error) {
		if err != nil {
			return // each is then changed by itself
		}
		ranges, pattern, err := lsp.ParseLinked(answer)
		if err != nil || len(ranges) < 2 {
			return
		}
		found := linkedFound{run: m.run, name: anyName}
		if re, err := regexp.Compile("^(?:" + pattern + ")$"); err == nil && pattern != "" {
			found.name = re // if not, it has something that only JavaScript knows
		}
		for _, r := range ranges {
			found.places = append(found.places, span{enc.Offset(t, r.Start), enc.Offset(t, r.End)})
		}
		slices.SortFunc(found.places, func(a, b span) int { return a.from - b.from })
		send(found)
	})
}

type linkedFound struct {
	run    int
	places []span
	name   *regexp.Regexp
}

func (m linkedFound) apply(e *Editor) {
	l := &e.linked
	if l.run != m.run || l.doc.version != l.version {
		return
	}
	here, t := -1, l.doc.text
	for i, p := range m.places {
		if p.from > p.to || t.Text(p.from, p.to) != t.Text(m.places[0].from, m.places[0].to) || i > 0 && p.from < m.places[i-1].to {
			return // it would be a change that nobody made
		}
		if p.from <= l.at && l.at <= p.to {
			here = i
		}
	}
	if here >= 0 {
		l.places, l.here, l.name = m.places, here, m.name
	}
}
