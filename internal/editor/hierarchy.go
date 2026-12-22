package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
)

// hierarchy is one way to go from a function or a type to others.
type hierarchy struct {
	title         string
	prepare, next string // the methods
	provider      string
	what          string // for messages
	none          string
	callers       bool // whether the calls are in what is found, and not in what it is found from
}

var (
	callers = hierarchy{"Callers", "prepareCallHierarchy", "callHierarchy/incomingCalls", "callHierarchy", "call hierarchy", "there is no function here", true}
	callees = hierarchy{"Calls", "prepareCallHierarchy", "callHierarchy/outgoingCalls", "callHierarchy", "call hierarchy", "there is no function here", false}
	supers  = hierarchy{"Supertypes", "prepareTypeHierarchy", "typeHierarchy/supertypes", "typeHierarchy", "type hierarchy", "there is no type here", false}
	subs    = hierarchy{"Subtypes", "prepareTypeHierarchy", "typeHierarchy/subtypes", "typeHierarchy", "type hierarchy", "there is no type here", false}
)

// branch is an item in the tree of a hierarchy. What is below it is asked for when
// it is opened, as a tree can go round in circles.
type branch struct {
	lsp.HierarchyItem
	above       *branch
	below       []*branch
	depth       int
	asked, have bool
	open        bool
	at          *place // if its file is open
}

// tree is what a picker of a hierarchy has.
type tree struct {
	kind  hierarchy
	s     *server
	roots []*branch
	shown []*branch // as the items of the picker
	ctx   context.Context
	enc   lsp.Encoding
}

// pickHierarchy shows what is next to what is at the cursor, and next to that.
func (e *Editor) pickHierarchy(kind hierarchy) {
	e.ask(question{method: kind.prepare, provider: kind.provider, what: kind.what, read: func(s *server, answer json.RawMessage) (func(*Editor), error) {
		items, err := lsp.ParseHierarchy(answer)
		if err != nil {
			return nil, err
		}
		return func(e *Editor) {
			if len(items) == 0 {
				e.say("%s", kind.none)
				return
			}
			e.openHierarchy(kind, s, items)
		}, nil
	}})
}

func (e *Editor) openHierarchy(kind hierarchy, s *server, items []lsp.HierarchyItem) {
	ctx, cancel := context.WithCancel(context.Background())
	h := &tree{kind: kind, s: s, ctx: ctx, enc: s.client.Encoding()}
	for _, it := range items {
		h.roots = append(h.roots, &branch{HierarchyItem: it})
	}
	p := &Picker{Title: kind.title + " (right: open, left: close)", tree: h, cancel: cancel, lasts: true}
	p.source = func(item int) (*Document, string) {
		path, _ := h.place(h.shown[item])
		return e.docOrPath(path)
	}
	p.reveal = func(d *Document, item int) edit.Range {
		if at := h.shown[item].at; at != nil {
			return at.in(d)
		}
		_, r := h.place(h.shown[item])
		return edit.Range{Anchor: h.enc.Offset(d.text, r.Start), Head: h.enc.Offset(d.text, r.End)}
	}
	p.pinned = func(d *Document) {
		var visit func([]*branch)
		visit = func(list []*branch) {
			for _, b := range list {
				if path, r := h.place(b); b.at == nil && path == d.path {
					if b.at = e.pin(h.enc, path, r); b.at != nil {
						p.places = append(p.places, b.at)
					}
				}
				visit(b.below)
			}
		}
		visit(h.roots)
	}
	pinAll(e, p)
	p.accept = func(item int, as openAs) error {
		path, r := h.place(h.shown[item])
		switch {
		case path == "":
			return fmt.Errorf("%s is not in a file", h.shown[item].Name)
		case h.shown[item].at != nil:
			return e.splitAnd(as, func() error { return e.followPlace(s, h.shown[item].at.start()) })
		case s.client == nil:
			return fmt.Errorf("%s has ended", s.key.name)
		}
		return e.splitAnd(as, func() error { return e.followPlace(s, e.finder(s).place(lsp.Location{Path: path, Range: r})) })
	}
	h.list(p)
	e.openPicker(p)
	for _, b := range h.roots {
		e.openBranch(p, b)
	}
}

// place returns where to go for an item: for a caller to where it calls, as that is
// what one wants to see of it, and else to its name.
func (h *tree) place(b *branch) (string, lsp.Range) {
	if h.kind.callers && len(b.Calls) > 0 {
		return b.Path, b.Calls[0]
	}
	return b.Path, b.Range
}

// list makes the items of the picker from what is open.
func (h *tree) list(p *Picker) {
	h.shown, p.items, p.details, p.graph = nil, nil, nil, nil
	var add func(b *branch)
	add = func(b *branch) {
		sign := "▸ "
		if b.open {
			sign = "▾ "
		}
		if b.have && len(b.below) == 0 {
			sign = "  "
		}
		_, r := h.place(b)
		detail := b.Kind
		if b.Path != "" {
			detail += fmt.Sprintf("  %s:%d", (&Document{path: b.Path}).Name(), r.Start.Line+1)
		}
		if n := len(b.Calls); n > 1 {
			detail += fmt.Sprintf(" (%d calls)", n)
		}
		h.shown = append(h.shown, b)
		p.items, p.details = append(p.items, b.Name), append(p.details, strings.TrimSpace(detail))
		p.graph = append(p.graph, strings.Repeat("  ", b.depth)+sign)
		if b.open {
			for _, c := range b.below {
				add(c)
			}
		}
	}
	for _, b := range h.roots {
		add(b)
	}
}

// relist does that with the same item chosen as before.
func (h *tree) relist(p *Picker, chosen *branch) {
	h.list(p)
	p.filter(false)
	for i, m := range p.matches {
		if h.shown[m] == chosen {
			p.chosen = i
		}
	}
	p.follow()
}

func (p *Picker) branch() *branch {
	if item, ok := p.item(); ok {
		return p.tree.shown[item]
	}
	return nil
}

// treeKey takes the keys that open and close what is in a tree. While something is
// typed they are for that.
func (e *Editor) treeKey(key string) bool {
	p := e.picker
	if p.tree == nil || p.prompt.line != "" || key != "left" && key != "right" {
		return false
	}
	b := p.branch()
	switch {
	case b == nil:
	case key == "right":
		if b.open && len(b.below) > 0 {
			p.move(1)
		} else {
			e.openBranch(p, b)
		}
	case b.open && len(b.below) > 0:
		b.open = false
		p.tree.relist(p, b)
	case b.above != nil:
		p.tree.relist(p, b.above)
	}
	return true
}

// openBranch shows what is below an item, which the server is asked for the first
// time.
func (e *Editor) openBranch(p *Picker, b *branch) {
	h := p.tree
	b.open = true
	if b.have || b.asked {
		h.relist(p, p.branch())
		return
	}
	if h.s.client == nil {
		p.note = h.s.key.name + " has ended"
		return
	}
	b.asked, p.loading = true, true
	ctx := h.ctx
	send := e.sender(ctx)
	h.s.client.Call(ctx, h.kind.next, map[string]any{"item": b.Raw}, func(answer json.RawMessage, err error) {
		var items []lsp.HierarchyItem
		if err == nil {
			items, err = lsp.ParseHierarchy(answer)
		}
		send(branched{p, b, ctx, items, serverError(h.s, err)})
	})
}

// branched is what there is below an item.
type branched struct {
	picker *Picker
	b      *branch
	ctx    context.Context // it was asked for with
	items  []lsp.HierarchyItem
	err    error
}

func (m branched) apply(e *Editor) {
	p, b := m.picker, m.b
	if e.picker != p || p.tree.ctx != m.ctx {
		return
	}
	b.asked, p.note = false, ""
	p.loading = p.tree.waiting(p.tree.roots)
	if m.err != nil {
		p.note, b.open = m.err.Error(), false
	} else {
		b.have = true
		for _, it := range m.items {
			b.below = append(b.below, &branch{HierarchyItem: it, above: b, depth: b.depth + 1})
		}
		pinAll(e, p)
	}
	p.tree.relist(p, p.branch())
	e.settlePicker()
}

func (h *tree) waiting(list []*branch) bool {
	for _, b := range list {
		if b.asked || h.waiting(b.below) {
			return true
		}
	}
	return false
}
