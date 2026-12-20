package editor

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
)

// signature is how to call the function whose arguments are being typed.
type signature struct {
	run    int
	cancel context.CancelFunc
	box    *Hover // or nil
	at     int    // where the cursor was when it came up, for it to stay there
	doc    *Document
}

// ActiveScope is the scope of the parameter that is being typed.
const ActiveScope = "heka.parameter.active"

// Signature returns the box that shows how to call a function, or nil.
func (e *Editor) Signature() *Hover {
	if h := e.signature.box; h != nil && h.H >= 3 {
		return h
	}
	return nil
}

func (e *Editor) closeSignature() {
	s := &e.signature
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.box, s.doc = nil, nil
	s.run++
}

type signed struct {
	run int
	sig *lsp.Signature
}

// followSignature asks for the signature if a call was begun, and again for as
// long as there is one, as the cursor can be in another argument by then.
func (e *Editor) followSignature(typed bool, char string) {
	const provider = "signatureHelpProvider"
	s := &e.signature
	if !e.options.Completion.SignatureHelp {
		return
	}
	if s.doc != e.view.doc {
		e.closeSignature()
	}
	d := e.view.doc
	at := e.view.sel.Primary().Head
	for _, srv := range d.servers {
		if srv.client == nil || !srv.ready || !srv.client.Provides(provider) {
			continue
		}
		// What was put in can have begun a call too, with the cursor in it.
		before, _ := d.text.RuneBefore(at)
		begun := typed && (srv.client.Triggers(provider, char) || before == '(')
		if s.box == nil && !begun {
			continue
		}
		if s.cancel != nil {
			s.cancel()
		}
		var ctx context.Context
		ctx, s.cancel = context.WithCancel(context.Background())
		s.run++
		run, send := s.run, e.sender(ctx)
		if s.doc == nil {
			s.doc, s.at = d, at
		}
		srv.client.Call(ctx, "textDocument/signatureHelp", map[string]any{
			"textDocument": map[string]any{"uri": d.uri},
			"position":     srv.client.Encoding().Position(d.text, at),
		}, func(answer json.RawMessage, err error) {
			var sig *lsp.Signature
			if err == nil {
				sig, _ = lsp.ParseSignature(answer)
			}
			send(signed{run, sig}) // an error is only that there is nothing to show
		})
		return
	}
}

func (m signed) apply(e *Editor) {
	s := &e.signature
	if s.run != m.run || e.mode != Insert {
		return
	}
	if m.sig == nil {
		e.closeSignature()
		return
	}
	l := m.sig.Label
	b := block{spans: []HoverSpan{{l[:m.sig.From], ""}, {l[m.sig.From:m.sig.To], ActiveScope}, {l[m.sig.To:], ""}}}
	if m.sig.All > 1 {
		b.spans = append(b.spans, HoverSpan{fmt.Sprintf("  %d of %d", m.sig.Index+1, m.sig.All), "comment"})
	}
	s.box = &Hover{blocks: []block{b}, Fixed: true}
	e.placeSignature()
}

// placeSignature puts it above the cursor, or below if the menu or the edge of
// the screen is there.
func (e *Editor) placeSignature() {
	h := e.signature.box
	if h == nil || e.w == 0 {
		return
	}
	v := e.view
	t := v.doc.text
	head := v.sel.Primary().Head
	row := v.Y + v.RowOf(t.Line(head))
	h.lay(max(min(maxHoverWidth, e.w-4), 1))
	h.W, h.H = min(h.widest()+4, e.w), len(h.lines)+2
	menu := e.Completion()
	up, down := row, e.h-row-2
	if menu != nil && menu.Y < row {
		up = 0
	} else if menu != nil {
		down = 0
	}
	switch {
	case h.H <= up:
		h.Y = row - h.H
	case h.H <= down:
		h.Y = row + 1
	default:
		h.H = 0 // what is being typed matters more
	}
	at := min(e.signature.at, t.Len())
	if t.Line(at) != t.Line(head) {
		at = head
	}
	h.X = max(min(v.X+v.Gutter+v.doc.shownColumn(at)-v.left-1, e.w-h.W), 0)
}

// changeAhead keeps what is shown about the cursor with the text it is about.
func (e *Editor) changeAhead(d *Document, c edit.ChangeSet) {
	if m := e.completion; m != nil && m.doc == d {
		m.start = c.MapPos(m.start, edit.Before)
	}
	if s := &e.signature; s.doc == d {
		s.at = c.MapPos(s.at, edit.Before)
	}
	for f := e.fill; f != nil; f = f.outer {
		if f.doc == d {
			f.change(c)
		}
	}
}
