package editor

import (
	"context"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
)

// rememberPicker keeps a picker that is closed, if it is one to come back to.
func (e *Editor) rememberPicker(p *Picker) {
	if !p.lasts && p.again == nil {
		return
	}
	p.view, p.previews, p.fetching = nil, nil, false // files can change until then
	e.lastPicker = p
}

// reopenPicker shows the last list again, with what was typed and chosen. The answer to a
// question is what it was then, and what lists something of the editor is made anew.
func (e *Editor) reopenPicker() {
	p := e.lastPicker
	if p == nil {
		e.miss("no list has been closed yet")
		return
	}
	unfinished := p.loading && p.tree == nil || p.search != nil && p.search.stale || len(p.items) == 0
	ended := p.server != nil && p.server.client == nil // so there is another by now, or none
	if p.lasts && !((unfinished || ended) && p.again != nil) {
		p.previews = map[string]*Preview{}
		e.picker, e.lastPicker = p, nil
		e.resumeTree(p)
		e.settlePicker()
		return
	}
	p.again()
	n := e.picker
	if n == nil {
		return // it has been said why
	}
	if line := p.prompt.line; line != "" {
		n.prompt.put(line, len(line))
	}
	item, ok := p.item()
	switch {
	case !ok:
	case p.changes != nil:
		n.changes.want = []string{p.changes.rows[item].key()}
	default:
		n.chooseLike(p, item)
	}
	e.settlePicker()
}

// chooseLike chooses what was chosen in another picker of the same things. Of items that look
// alike it is the one as far from the end, as what is new comes first where the order is by time.
func (p *Picker) chooseLike(old *Picker, item int) {
	away := func(i int) int {
		by := (len(p.items) - i) - (len(old.items) - item)
		return max(by, -by)
	}
	best := -1
	for k, i := range p.matches {
		if p.items[i] == old.items[item] && (best < 0 || away(i) < away(p.matches[best])) {
			best = k
		}
	}
	if best < 0 {
		best = max(min(old.chosen, len(p.matches)-1), 0)
	}
	p.chosen = best
	p.follow()
}

// resumeTree asks again for what was on its way when a tree was closed.
func (e *Editor) resumeTree(p *Picker) {
	h := p.tree
	if h == nil {
		return
	}
	h.ctx, p.cancel = context.WithCancel(context.Background())
	p.loading = false
	var visit func([]*branch)
	visit = func(list []*branch) {
		for _, b := range list {
			if b.asked {
				b.asked = false
				e.openBranch(p, b)
			}
			visit(b.below)
		}
	}
	visit(h.roots)
}

// pin returns the place of what a server found in a file, if that is open, for it to move with
// the text from then on. Until then it is where the server said.
func (e *Editor) pin(enc lsp.Encoding, path string, r lsp.Range) *place {
	if path == "" {
		return nil
	}
	d, _ := e.docOrPath(path)
	if d == nil || d.hex != nil {
		return nil
	}
	at := edit.Range{Anchor: enc.Offset(d.text, r.Start), Head: enc.Offset(d.text, r.End)}
	return &place{doc: d, path: path, at: at, size: at.Len()}
}

// pinAll does that for all that a list has in files that are open.
func pinAll(e *Editor, p *Picker) {
	for _, d := range e.docs {
		if d.path != "" {
			p.pinned(d)
		}
	}
}

// start returns where a place begins, to go to.
func (p *place) start() *place {
	q := *p
	q.at, q.size = edit.Point(p.at.From()), 0
	return &q
}
