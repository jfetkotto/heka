package editor

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
)

// split is a node of the tree that the screen is divided by: either a view,
// or several nodes beside or below one another that share the space evenly.
type split struct {
	view   *View // set if it is a view
	beside bool  // the nodes are side by side
	nodes  []*split
}

// views returns the views in a node, from the top left.
func (s *split) views() []*View {
	if s.view != nil {
		return []*View{s.view}
	}
	var out []*View
	for _, n := range s.nodes {
		out = append(out, n.views()...)
	}
	return out
}

// parent returns the node that has v directly in it, and its place there. It
// returns nil if v is the whole tree.
func (s *split) parent(v *View) (*split, int) {
	for i, n := range s.nodes {
		if n.view == v {
			return s, i
		}
		if p, j := n.parent(v); p != nil {
			return p, j
		}
	}
	return nil, 0
}

// layout gives every view in the node its place. There are across columns between two
// that are side by side and down rows between two that are one above the other, for a line.
// The rows are left out if they would leave a view without text.
func (s *split) layout(x, y, w, h, across, down int) {
	if s.view != nil {
		s.view.place(x, y, w, h)
		return
	}
	n := len(s.nodes)
	if last := s.nodes[n-1].view; !s.beside && n > 1 && last != nil && last.isQuicklist() {
		// It has only as many rows as it needs, for the files to have the others.
		rows := min(max(last.doc.text.Lines(), 2)+1, maxQuickRows, h/3)
		if h-rows-down < 2 {
			down = 0
		}
		(&split{nodes: s.nodes[:n-1]}).layout(x, y, w, h-rows-down, across, down)
		last.place(x, y+h-rows, w, rows)
		return
	}
	if !s.beside && h-(n-1)*down < 2*n {
		down = 0
	}
	for i, c := range s.nodes {
		if s.beside {
			space := max(w-(n-1)*across, 0)
			from, to := space*i/n, space*(i+1)/n
			c.layout(x+from+i*across, y, to-from, h, across, down)
		} else {
			space := h - (n-1)*down
			from, to := space*i/n, space*(i+1)/n
			c.layout(x, y+from+i*down, w, to-from, across, down)
		}
	}
}

// place puts the view on the screen. Its last row is the status line.
// signs is how many columns there are for marks and for changes without line numbers.
const signs = 2

// Numbered reports whether the lines have numbers.
func (v *View) Numbered() bool { return v.Gutter > signs }

func (v *View) place(x, y, w, h int) {
	v.X, v.Y, v.W, v.H = x, y, w, h
	lines := v.doc.text.Lines()
	// A symbol, a space, the number, and what git says. The space is for icons, which many
	// fonts have wider than a column: terminals cut them off if something is right after them.
	v.Gutter = max(len(strconv.Itoa(lines)), 2) + 3
	if v.unnumbered {
		v.Gutter = signs
	}
	if v.Gutter > w/2 || v.isExplorer() {
		v.Gutter = 0
	}
	v.width, v.height = max(w-v.Gutter, 1), max(h-1, 1)
	v.top = v.head(min(v.top, lines-1))
	if v.wrapped() {
		v.skip, v.left = v.first().part, 0
	} else {
		v.skip = 0
	}
}

// layout places all the views.
func (e *Editor) layout() {
	e.settleCompared()
	for _, v := range e.views {
		v.unnumbered, v.scrollOff = e.options.NoNumbers, e.options.ScrollOff
		v.wrap = e.options.SoftWrap && v.doc.hex == nil && !v.isExplorer() // where columns are to stay
	}
	if e.w > 0 {
		tabs, x, across, down := e.tabRows(), 0, 1, 0
		if e.options.NoVerticalLines {
			across = 0
		}
		if e.options.HorizontalLines {
			down = 1
		}
		if e.side != nil {
			w := cmp.Or(e.options.ExplorerWidth, explorerWidth)
			e.side.place(0, tabs, min(w, e.w/3), e.h-tabs)
			_, guide := e.guideFor(e.side.W, e.side.H)
			e.side.height -= guide
			x = e.side.W + across
		}
		e.splits.layout(x, tabs, e.w-x, e.h-tabs, across, down)
	}
}

// listViews is to be called when the splits have changed, or the explorer came or went.
func (e *Editor) listViews() {
	e.views = e.splits.views()
	if e.side != nil {
		e.views = slices.Insert(e.views, 0, e.side)
	}
}

// isPanel reports whether a view shows something about files, and none of them. What is
// opened does not take its place, and it does not count as a view that is left.
func (v *View) isPanel() bool { return v.isQuicklist() || v.isExplorer() }

// fileViews returns the views that are no panels.
func (e *Editor) fileViews() []*View {
	return slices.DeleteFunc(slices.Clone(e.views), (*View).isPanel)
}

// leavePanels gives the keys to the view that had them before a panel, as what is opened is
// not to take its place.
func (e *Editor) leavePanels() {
	if !e.view.isPanel() {
		return
	}
	if files := e.fileViews(); slices.Contains(files, e.from) {
		e.focus(e.from)
	} else if len(files) > 0 {
		e.focus(files[len(files)-1])
	}
}

// Views returns every view, from the top left.
func (e *Editor) Views() []*View { return e.views }

// The smallest a view can be to still be divided.
const minSplitWidth, minSplitHeight = 20, 6

// splitView divides the view in two that show the same, and goes to the new
// one, on the right or below.
func (e *Editor) splitView(beside bool) error {
	e.leavePanels()
	v := e.view
	if e.w > 0 && (beside && v.W < minSplitWidth || !beside && v.H < minSplitHeight) {
		return errors.New("there is no room to split the view")
	}
	c := *v
	c.jumps, c.grown = v.jumps.clone(), slices.Clone(v.grown) // as each adds to its own
	c.compared, c.fillers, c.lead = nil, nil, 0
	p, i := e.splits.parent(v)
	switch {
	case p == nil:
		e.splits = &split{beside: beside, nodes: []*split{{view: v}, {view: &c}}}
	case p.beside == beside:
		p.nodes = slices.Insert(p.nodes, i+1, &split{view: &c})
	default:
		p.nodes[i] = &split{beside: beside, nodes: []*split{{view: v}, {view: &c}}}
	}
	e.listViews()
	e.focus(&c)
	return nil
}

// closeView takes the view off the screen. Its document stays open. The last
// one cannot be closed.
func (e *Editor) closeView() error {
	if c := e.view.compared; c != nil {
		e.endCompare(c)
		return nil
	}
	if len(e.views) > 1 && e.view.doc.output {
		e.closeSaid()
		return nil
	}
	if e.view.isExplorer() {
		e.hideExplorer()
		return nil
	}
	if v := e.view; v.isQuicklist() && len(e.views) > 1 {
		e.hideQuicklist(v)
		return nil
	}
	if len(e.fileViews()) <= 1 {
		return errors.New("this is the only view")
	}
	e.removeView(e.view)
	return nil
}

// removeView takes a view that is not the only one off the screen.
func (e *Editor) removeView(v *View) {
	p, i := e.splits.parent(v)
	next := p.nodes[max(i-1, 0)]
	if i == 0 {
		next = p.nodes[1]
	}
	v.doc.sel, v.doc.top = v.sel, v.top
	p.nodes = slices.Delete(p.nodes, i, i+1)
	if len(p.nodes) == 1 {
		*p = *p.nodes[0]
	}
	e.listViews()
	if v == e.view {
		e.focus(next.views()[0])
	}
}

// closeOthers leaves only the view that keys go to.
func (e *Editor) closeOthers() {
	e.leavePanels()
	for _, v := range slices.Clone(e.views) {
		if v.compared != nil {
			e.endCompare(v.compared)
		}
	}
	for _, v := range e.views {
		if v != e.view {
			v.doc.sel, v.doc.top = v.sel, v.top
		}
	}
	if e.side != nil {
		e.hideExplorer()
	}
	e.splits = &split{view: e.view}
	e.listViews()
}

// focus makes keys go to a view.
func (e *Editor) focus(v *View) {
	if v == e.view {
		return
	}
	e.view.doc.history.Checkpoint()
	if v.isPanel() && !e.view.isPanel() {
		e.from = e.view
	}
	e.view = v
	e.mode = Normal
}

// focusNext goes to the view after this one, and from the last to the first.
func (e *Editor) focusNext() {
	i := slices.Index(e.views, e.view)
	e.focus(e.views[(i+1)%len(e.views)])
}

// focusTowards goes to the nearest view in a direction, level with the cursor.
func (e *Editor) focusTowards(dx, dy int) {
	v := e.view
	row, col := v.at(e.cursor(v))
	x, y := v.X+min(v.Gutter+col, max(v.W-1, 0)), v.Y+row
	switch {
	case dx < 0:
		x = v.X - 1
	case dx > 0:
		x = v.X + v.W
	case dy < 0:
		y = v.Y - 1
	case dy > 0:
		y = v.Y + v.H
	}
	to := e.viewAt(x, y)
	if to == nil {
		to = e.viewAt(x+dx, y+dy) // there is a line between them
	}
	if to != nil {
		e.focus(to)
	}
}

// viewAt returns the view at a place on the screen, or nil.
func (e *Editor) viewAt(x, y int) *View {
	for _, v := range e.views {
		if x >= v.X && x < v.X+v.W && y >= v.Y && y < v.Y+v.H {
			return v
		}
	}
	return nil
}

// isElsewhere reports whether a view that keys do not go to shows a document.
func (e *Editor) isElsewhere(d *Document) bool {
	return slices.ContainsFunc(e.views, func(v *View) bool { return v != e.view && v.doc == d })
}

// viewOf returns a view of a document, preferably the one keys go to, or nil
// if it is in none.
func (e *Editor) viewOf(d *Document) *View {
	if e.view.doc == d {
		return e.view
	}
	for _, v := range e.views {
		if v.doc == d {
			return v
		}
	}
	return nil
}
