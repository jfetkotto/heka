package editor

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/editorconfig"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/picker"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/worker"
)

// Picker is a list to choose from, by typing some of what is wanted. Both the
// list and the previews come from other goroutines: a disk can be slow, and
// typing must not wait for it.
type Picker struct {
	Title string
	// Paths is set if the end of an item says more than its beginning.
	Paths  bool
	prompt *Prompt

	items      []string
	details    []string              // more about each item, which is not searched, or nil
	hidden     func(item int) bool   // leaves out items, or is nil
	mark       func(item int) string // goes before all else of an item, or nil
	graph      []string              // how the items hang together, or nil
	severities []lsp.Severity        // of each item, or nil
	pattern    picker.Pattern
	matches    []int // indexes of items, the best first
	chosen     int   // of the matches
	top        int   // the first match shown
	loading    bool
	note       string // what went wrong with the list, or ""

	// Where it is on the screen, with its border. The first row in that is
	// what is typed, the second a line, and the rest the list. The list has
	// ListW columns and ListH rows, and the preview what is right of that or
	// below it, if it has any.
	X, Y, W, H, ListW, ListH int
	// Below is set if the preview goes below the list.
	Below bool
	// unnumbered is set if previews have no line numbers.
	unnumbered bool

	accept func(item int, as openAs) error
	// at returns where an item is, for a quicklist, and what was found there if that is not
	// the text of the line. It is nil if the items are no places.
	at func(item int) (*place, string)
	// dismissed is called if it is closed without anything being chosen, or nil.
	dismissed func()
	// lasts is set if it can be shown again as it is after it was closed. again makes it anew,
	// for one that does not last or that was closed too early. Without either it is gone.
	lasts bool
	again func()
	// places are those that it lists, if nothing else has them, to move with the text. pinned
	// adds those in a document that was opened, or is nil.
	places []*place
	pinned func(d *Document)
	add    func()         // makes another item, or nil
	remove func(item int) // takes an item off what the list is of, or nil
	// source returns what to show of an item: a document, or else the path
	// of one. It is nil if there is nothing to show of any.
	source func(item int) (*Document, string)
	// reveal returns what to show and select in a document for an item. It is
	// nil if that is the start.
	reveal func(d *Document, item int) edit.Range
	// diff returns a difference to show for an item, in place of a document.
	diff func(item int) []DiffLine
	// tabs returns how wide tabs are in that, or is nil if they are as usual.
	tabs func(item int) int
	// wants is told which item is chosen, to find out what to show of it, or nil.
	wants     func(item int)
	tree      *tree               // set if the items have others below them
	search    *searching          // set if the items are found by what is typed
	cancel    context.CancelFunc  // stops the search for items, or nil
	previews  map[string]*Preview // by path
	fetching  bool
	view      *View        // for the preview
	changes   *changesView // if it is of those, or nil
	commits   *historyView // if it is of those, or nil
	replacing *replacing   // if it is what :replace found, or nil
	server    *server      // that is asked for what is typed, or nil
}

// openAs says where to show what was chosen.
type openAs int

const (
	openHere openAs = iota
	openBelow
	openBeside
)

// Preview is what there is to see of a file.
type Preview struct {
	doc  *Document
	note string // why there is nothing to see, or ""
}

const (
	maxPreview       = 1 << 20 // bytes
	maxPreviews      = 32      // how many are kept
	minPreviewWidth  = 80      // of the picker, to have a preview beside the list
	minPreviewHeight = 14      // and to have one below it
)

// Picker returns the picker that is open, or nil.
func (e *Editor) Picker() *Picker { return e.picker }

// Line returns what has been typed, and the offset of the cursor in it.
func (p *Picker) Line() (line string, cursor int) { return p.prompt.Line() }

// Counts returns how many items fit, of how many, and whether more can come.
func (p *Picker) Counts() (fit, all int, loading bool) {
	all = len(p.items)
	if p.hidden != nil {
		for i := range p.items {
			if p.hidden(i) {
				all--
			}
		}
	}
	return len(p.matches), all, p.loading
}

// Chosen returns which of the items that fit is chosen, counting from 0.
func (p *Picker) Chosen() int { return p.chosen }

// Hint returns what keys there are for what is listed, or "".
func (p *Picker) Hint() string {
	switch {
	case p.replacing != nil:
		return "ctrl-x: leave out, alt-x: all, return: replace"
	case p.add != nil:
		return "alt-a: add, ctrl-x: remove"
	case p.at != nil:
		return "ctrl-q: quicklist"
	}
	return ""
}

// Note returns what went wrong, or "".
func (p *Picker) Note() string { return p.note }

// Rows returns the items in sight, and which of them is chosen.
func (p *Picker) Rows() (rows []Row, chosen int) {
	for _, i := range p.matches[p.top:min(p.top+p.rows(), len(p.matches))] {
		r := Row{Item: p.items[i]}
		if p.details != nil {
			r.Detail = p.details[i]
		}
		if p.severities != nil {
			r.Severity = p.severities[i]
		}
		if p.mark != nil {
			r.Mark = p.mark(i)
		}
		if p.graph != nil && p.prompt.line == "" { // or the rows would not join up
			r.Graph = p.graph[i]
		}
		if p.search != nil {
			from, to := p.search.place(i)
			for at := from; at < to; at++ {
				r.Places = append(r.Places, at)
			}
		} else {
			r.Places = p.pattern.Places(r.Item)
		}
		rows = append(rows, r)
	}
	return rows, p.chosen - p.top
}

// Row is an item, and what else there is to say of it.
type Row struct {
	Item, Detail string
	Mark         string       // goes before the graph
	Graph        string       // goes before the item
	Severity     lsp.Severity // or 0
	Places       []int        // the offsets in Item of what was typed
}

// rows returns how many items there is room for.
func (p *Picker) rows() int { return p.ListH }

// item returns the chosen item.
func (p *Picker) item() (index int, ok bool) {
	if len(p.matches) == 0 {
		return 0, false
	}
	return p.matches[p.chosen], true
}

// hasPreview reports whether there is room for a preview, and use.
func (p *Picker) hasPreview() bool {
	if p.source == nil && p.diff == nil {
		return false
	}
	if p.Below {
		return p.H >= minPreviewHeight
	}
	return p.W >= minPreviewWidth
}

// Preview returns a view of the chosen item, or else why there is none. Both
// are empty while it is on its way.
func (p *Picker) Preview() (v *View, note string) {
	item, ok := p.item()
	if !ok || !p.hasPreview() || p.source == nil {
		return nil, ""
	}
	d, path := p.source(item)
	if d == nil {
		pre := p.previews[path]
		if pre == nil {
			return nil, ""
		}
		if pre.note != "" {
			return nil, pre.note
		}
		d = pre.doc
	}
	v = p.view
	if v == nil || v.doc != d {
		v = &View{doc: d, top: d.top, sel: edit.Select(0, edit.Point(0)), Preview: true, unnumbered: p.unnumbered}
		p.view = v
	}
	// Its last row would be a status line, which is where the border is.
	x, y := p.PreviewAt()
	v.place(x, y, p.X+p.W-1-x, p.Y+p.H-y)
	v.Reveal = p.reveal != nil
	if v.Reveal {
		r := p.reveal(d, item)
		v.sel = edit.Select(0, r)
		v.top = max(d.text.Line(r.From())-v.height/2, 0)
	}
	return v, ""
}

// Diff returns the difference to show for the chosen item. ok is false if what
// there is to show is not that.
func (p *Picker) Diff() (lines []DiffLine, ok bool) {
	item, ok := p.item()
	if !ok || !p.hasPreview() || p.diff == nil {
		return nil, false
	}
	return p.diff(item), true
}

// DiffTabWidth returns how wide tabs are in what Diff returns.
func (p *Picker) DiffTabWidth() int {
	if item, ok := p.item(); ok && p.tabs != nil {
		return p.tabs(item)
	}
	return tabWidth
}

// tabWidths returns a function for how wide tabs are in a file, open or not. It is for as long
// as a list is open: it reads the .editorconfig files only once for each file.
func (e *Editor) tabWidths() func(path string) int {
	known := map[string]int{}
	return func(path string) int {
		if d, _ := e.docOrPath(path); d != nil {
			return d.TabWidth()
		}
		n, ok := known[path]
		if !ok {
			if e.options.EditorConfig {
				conf, _ := editorconfig.For(path) // mistakes are told when it is opened
				n = conf.TabWidth
			}
			n = cmp.Or(n, tabWidth)
			known[path] = n
		}
		return n
	}
}

// PreviewAt returns the first column and row of the preview, if there is one. It
// goes on to the border.
func (p *Picker) PreviewAt() (x, y int) {
	if p.Below {
		return p.X + 1, p.Y + 4 + p.ListH
	}
	return p.X + p.ListW + 2, p.Y + 1
}

// previewSize returns how many columns and rows PreviewAt has.
func (p *Picker) previewSize() (w, h int) {
	x, y := p.PreviewAt()
	return p.X + p.W - 1 - x, p.Y + p.H - 1 - y
}

// place gives it its place on a screen of w by h.
func (p *Picker) place(w, h int) {
	dx, dy := w/20, h/20
	if w < minPreviewWidth {
		dx = 0 // every column counts
	}
	p.X, p.Y, p.W, p.H = dx, dy, w-2*dx, h-2*dy
	p.ListW, p.ListH = max(p.W-2, 0), max(p.H-4, 0)
	if p.hasPreview() {
		if p.Below {
			p.ListH = (p.H - 5) * 2 / 5 // code needs more lines than names do
		} else {
			p.ListW = (p.W - 3) / 2
		}
	}
	p.follow()
}

// follow scrolls so that the chosen item is in sight.
func (p *Picker) follow() {
	rows := max(p.rows(), 1)
	p.top = min(p.top, p.chosen, max(len(p.matches)-rows, 0))
	p.top = max(p.top, p.chosen-rows+1)
}

// filter finds anew what fits. The choice stays with its item if keep is set.
func (p *Picker) filter(keep bool) {
	chosen := -1
	if keep && p.chosen > 0 {
		chosen = p.matches[p.chosen]
	}
	if p.search != nil {
		p.matches = p.search.order()
	} else {
		p.matches = picker.Filter(p.items, p.pattern)
		if p.hidden != nil {
			p.matches = slices.DeleteFunc(p.matches, p.hidden)
		}
	}
	p.chosen = max(slices.Index(p.matches, chosen), 0)
	p.follow()
}

// move chooses another item. One at a time it goes round at the ends.
func (p *Picker) move(by int) {
	n := len(p.matches)
	if n == 0 {
		return
	}
	if by == 1 || by == -1 {
		p.chosen = (p.chosen + by + n) % n
	} else {
		p.chosen = max(min(p.chosen+by, n-1), 0)
	}
	p.follow()
}

func (e *Editor) closePicker() {
	if e.picker != nil {
		p := e.picker
		p.stop()
		e.picker = nil
		e.rememberPicker(p)
		if p.dismissed != nil {
			p.dismissed()
		}
	}
}

// stop ends the search for items.
func (p *Picker) stop() {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
}

// sender returns a function for another goroutine to send messages with, until
// the context ends.
func (e *Editor) sender(ctx context.Context) func(Message) {
	messages := e.messages
	return func(m Message) {
		if ctx.Err() != nil {
			return // or it could still be sent, as there mostly is room for it
		}
		select {
		case messages <- m:
		case <-ctx.Done():
		}
	}
}

// await takes messages until a picker has all its items. Only a macro needs
// it: the keys that follow are there already, and are about those.
func (e *Editor) await(p *Picker) {
	enough := time.After(5 * time.Second)
	for e.picker == p && p.loading {
		select {
		case m := <-e.messages:
			e.Handle(m)
		case <-enough:
			return
		}
	}
}

// pickerKey does what a key does in a picker.
func (e *Editor) pickerKey(k term.KeyEvent) {
	p := e.picker
	if len(e.repeats.playing) > 0 && k.Text == "" {
		e.await(p)
	}
	if e.treeKey(k.String()) || e.changesKey(k) || e.historyKey(k.String()) || e.replaceKey(k) {
		return
	}
	switch k.String() {
	case "down", "C-n", "tab":
		p.move(1)
	case "up", "C-p", "S-tab":
		p.move(-1)
	case "pagedown", "C-f":
		p.move(max(p.rows(), 2))
	case "pageup", "C-b":
		p.move(-max(p.rows(), 2))
	case "C-x":
		if item, ok := p.item(); ok && p.remove != nil {
			p.remove(item)
			at := p.chosen
			p.items = slices.Delete(p.items, item, item+1)
			p.filter(false)
			p.chosen = max(min(at, len(p.matches)-1), 0) // what comes after it
			p.follow()
		}
	case "A-a":
		if p.add != nil {
			e.closePicker()
			p.add()
		}
	case "C-q":
		e.keepPicked()
	case "ret":
		e.acceptPicked(openHere)
	case "C-s":
		e.acceptPicked(openBelow)
	case "C-v":
		e.acceptPicked(openBeside)
	default:
		p.prompt.key(e, k)
	}
}

func (e *Editor) acceptPicked(as openAs) {
	p := e.picker
	item, ok := p.item()
	if !ok || p.search != nil && p.search.stale {
		return // it can still come, or what is typed can be changed
	}
	p.dismissed = nil
	e.closePicker()
	e.fail(p.accept(item, as))
}

// openPicker shows a picker.
func (e *Editor) openPicker(p *Picker) {
	p.previews = map[string]*Preview{}
	if p.prompt == nil {
		p.prompt = &Prompt{
			changed: func(line string) {
				p.pattern = picker.Parse(line)
				p.filter(false)
			},
			cancel: e.closePicker,
		}
	}
	p.filter(false)
	e.picker = p
}

// pickFile has a file below a directory chosen, and opens it.
func (e *Editor) pickFile(dir string) {
	// What to leave out is said from the top of the project that this is in.
	exclude, base, links := e.options.Exclude, "", e.options.FollowSymlinks
	if rel, err := filepath.Rel(picker.Root(dir, e.options.ProjectMarkers), dir); err == nil {
		base = filepath.ToSlash(rel)
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &Picker{Title: "Files", Paths: true, cancel: cancel, loading: true, lasts: true, again: func() { e.pickFile(dir) }}
	p.source = func(item int) (*Document, string) { return e.docOrPath(filepath.Join(dir, p.items[item])) }
	p.accept = func(item int, as openAs) error { return e.openPath(filepath.Join(dir, p.items[item]), as) }
	e.openPicker(p)
	send := e.sender(ctx)
	worker.Go(func() {
		err := picker.Files(ctx, dir, exclude, base, links, func(f []string) { send(listed{p, f, false, nil}) })
		send(listed{p, nil, true, err})
	})
}

// docOrPath returns the document for a file if it is open, with what was not
// written, or else the path.
func (e *Editor) docOrPath(path string) (*Document, string) {
	for _, d := range e.docs {
		if d.path == path {
			return d, ""
		}
	}
	return nil, path
}

func (e *Editor) openPath(path string, as openAs) error {
	path = e.asOpened(path) // or a file would be open twice, by a link as well
	if as == openHere {
		return e.Open(path)
	}
	return e.openSplit(path, as == openBeside)
}

// listed is more of the items for a picker.
type listed struct {
	picker *Picker
	items  []string
	done   bool
	err    error
}

func (l listed) apply(e *Editor) {
	p := l.picker
	if e.picker != p {
		return
	}
	p.loading = !l.done
	if l.err != nil {
		p.note = l.err.Error()
	}
	if len(l.items) > 0 {
		p.items = append(p.items, l.items...)
		p.filter(true)
	}
	e.settlePicker()
}

// settlePicker places the picker and sees to the preview.
func (e *Editor) settlePicker() {
	p := e.picker
	if p == nil || e.w == 0 {
		return
	}
	p.Below, p.unnumbered = e.options.PreviewBelow, e.options.NoNumbers
	p.place(e.w, e.h)
	item, ok := p.item()
	if ok && p.wants != nil && p.hasPreview() {
		p.wants(item)
	}
	if !ok || p.fetching || !p.hasPreview() || p.source == nil {
		return // one at a time: going through the list must not read it all
	}
	have, path := p.source(item)
	if have != nil || p.previews[path] != nil {
		return
	}
	p.fetching = true
	d := newDocument()
	d.path = path
	messages := e.messages
	configured := e.options.EditorConfig
	worker.Go(func() { messages <- fetched{p, path, preview(d, configured)} })
}

func (p *Picker) keep(path string, pre *Preview) {
	if len(p.previews) >= maxPreviews {
		clear(p.previews)
	}
	p.previews[path] = pre
}

// preview reads a document to look at. Until it returns nothing else can use
// the document.
func preview(d *Document, configured bool) *Preview {
	info, err := os.Stat(d.path)
	switch {
	case err != nil:
		return &Preview{note: reason(err)}
	case info.IsDir():
		return &Preview{note: "a directory"}
	case info.Size() > maxPreview:
		return &Preview{note: fmt.Sprintf("too large to preview (%.1f MB)", float64(info.Size())/(1<<20))}
	}
	if err := d.read(); err != nil {
		return &Preview{note: reason(err)}
	}
	if d.text.Len() == 0 {
		return &Preview{note: "empty"}
	}
	if bytes.IndexByte([]byte(d.text.Text(0, min(d.text.Len(), 8000))), 0) >= 0 {
		return &Preview{note: "a binary file"}
	}
	if configured {
		d.conf, _ = editorconfig.For(d.path)
	}
	d.detectLanguage()
	if s := &d.syntax; s.lang != nil {
		s.since = unchanged(d.text.Len())
		s.tree = s.lang.Parse(d.text, nil, s.since)
	}
	return &Preview{doc: d}
}

// reason returns an error without the path, which can be seen already.
func reason(err error) string {
	var p *fs.PathError
	if errors.As(err, &p) {
		err = p.Err
	}
	return err.Error()
}

type fetched struct {
	picker  *Picker
	path    string
	preview *Preview
}

func (f fetched) apply(e *Editor) {
	if e.picker != f.picker {
		return
	}
	f.picker.fetching = false
	f.picker.keep(f.path, f.preview)
	e.settlePicker() // another can have been chosen since
}

// pickFileFrom has a file chosen from below the working directory, or from all
// of the project that is in.
func (e *Editor) pickFileFrom(project bool) {
	dir, err := os.Getwd()
	if err != nil {
		e.fail(err)
		return
	}
	if project {
		dir = picker.Root(dir, e.options.ProjectMarkers)
	}
	e.pickFile(dir)
}

// pickBuffer has one of the open documents chosen. The one in view is the last
// of them, and the others are in the order they were last seen, so that the
// first is the one to go back to.
func (e *Editor) pickBuffer() {
	docs := slices.Clone(e.docs)
	slices.SortStableFunc(docs, func(a, b *Document) int {
		if a == e.view.doc || b == e.view.doc {
			return cmp.Compare(btoi(a == e.view.doc), btoi(b == e.view.doc))
		}
		return cmp.Compare(b.seen, a.seen)
	})
	p := &Picker{Title: "Buffers", Paths: true, again: e.pickBuffer}
	for _, d := range docs {
		if v := e.viewOf(d); v != nil {
			d.top = v.top // for the preview to show what is seen of it
		}
		detail := ""
		if d.Modified() {
			detail = "[+]"
		}
		p.items, p.details = append(p.items, d.Name()), append(p.details, detail)
	}
	p.source = func(item int) (*Document, string) { return docs[item], "" }
	p.accept = func(item int, as openAs) error {
		if !slices.Contains(e.docs, docs[item]) { // its directory was deleted, say
			return errClosed(docs[item])
		}
		if as != openHere {
			if err := e.splitView(as == openBeside); err != nil {
				return err
			}
		}
		e.show(docs[item])
		return nil
	}
	e.openPicker(p)
}

// errClosed is for a document that was closed while a list that has it was open.
func errClosed(d *Document) error { return fmt.Errorf("%s was closed meanwhile", d.Name()) }

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
