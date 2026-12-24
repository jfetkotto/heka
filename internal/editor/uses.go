package editor

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/text"
)

// usesDelay is how long the cursor is to rest on a name before its uses show, not
// to have them flash by on the way to somewhere else.
const usesDelay = 150 * time.Millisecond

// Use is a place where the name at the cursor is used.
type Use struct {
	From, To int
	Write    bool // whether it gets a value there
}

// uses is where the name at the cursor is used.
type uses struct {
	doc     *Document
	version int
	at      int // the cursor that they were asked for
	list    []Use
	asked   bool
	run     int
	cancel  context.CancelFunc
}

// Uses returns where in a document the name at the cursor is used, if it has
// rested there.
func (e *Editor) Uses(d *Document) []Use {
	if u := &e.uses; u.doc == d && u.version == d.version && e.mode != Insert && len(u.list) > 1 {
		return u.list
	}
	return nil // that it is only here is nothing to show
}

// findUses sees to it that the uses are those of what is at the cursor.
func (e *Editor) findUses() {
	u, d, at := &e.uses, e.view.doc, e.cursor(e.view)
	if u.asked && u.doc == d && u.version == d.version && e.mode != Insert &&
		(u.at == at || slices.ContainsFunc(u.list, func(x Use) bool { return x.From <= at && at < x.To })) {
		return
	}
	if u.cancel != nil {
		u.cancel()
	}
	*u = uses{doc: d, version: d.version, at: at, run: u.run + 1}
	if !e.options.SymbolHighlights || e.mode == Insert || at >= d.text.Len() || !wordByte(d.text.Byte(at)) {
		return
	}
	s, err := e.serverFor("documentHighlight", "highlights")
	if err != nil {
		return // it is not asked for by the user, so nothing is said
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.asked, u.cancel = true, cancel
	run, send := u.run, e.sender(ctx)
	time.AfterFunc(usesDelay, func() { send(usesDue{run, ctx, s}) })
}

type usesDue struct {
	run int
	ctx context.Context
	s   *server
}

func (m usesDue) apply(e *Editor) {
	u := &e.uses
	if u.run != m.run || u.doc.version != u.version || m.s.client == nil || !slices.Contains(u.doc.servers, m.s) {
		return
	}
	t, enc, send := u.doc.text, m.s.client.Encoding(), e.sender(m.ctx)
	m.s.client.Call(m.ctx, "textDocument/documentHighlight", positionParams(u.doc, enc, u.at), func(answer json.RawMessage, err error) {
		if err != nil {
			return // there is no more to it than that they do not show
		}
		if list, err := lsp.ParseUses(answer); err == nil {
			send(usesFound{m.run, usesIn(list, enc, t)})
		}
	})
}

func positionParams(d *Document, enc lsp.Encoding, at int) map[string]any {
	return map[string]any{"textDocument": map[string]any{"uri": d.uri}, "position": enc.Position(d.text, at)}
}

func usesIn(list []lsp.Use, enc lsp.Encoding, t text.Rope) []Use {
	var out []Use
	for _, l := range list {
		if u := (Use{enc.Offset(t, l.Range.Start), enc.Offset(t, l.Range.End), l.Write}); u.From < u.To {
			out = append(out, u)
		}
	}
	slices.SortFunc(out, func(a, b Use) int { return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To)) })
	return slices.CompactFunc(out, func(b, a Use) bool { return b.From < a.To }) // one place counts once
}

type usesFound struct {
	run  int
	list []Use
}

func (m usesFound) apply(e *Editor) {
	if u := &e.uses; u.run == m.run {
		u.list = m.list
	}
}

// selectUses selects all uses of what is at the cursor, to change them together.
func (e *Editor) selectUses() {
	d, version, at := e.view.doc, e.view.doc.version, e.cursor(e.view)
	e.ask(question{method: "documentHighlight", what: "highlights", read: func(s *server, answer json.RawMessage) (func(*Editor), error) {
		list, err := lsp.ParseUses(answer)
		if err != nil {
			return nil, err
		}
		return func(e *Editor) {
			if e.view.doc != d || d.version != version {
				return
			}
			found := usesIn(list, s.client.Encoding(), d.text)
			if len(found) == 0 {
				e.miss("there is nothing with a name here")
				return
			}
			primary := 0
			var ranges []edit.Range
			for i, u := range found {
				if u.From <= at {
					primary = i
				}
				ranges = append(ranges, edit.Range{Anchor: u.From, Head: u.To})
			}
			e.setSelection(e.view, edit.Select(primary, ranges...))
		}, nil
	}})
}
