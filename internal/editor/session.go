package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/picker"
	"github.com/jfetkotto/heka/internal/state"
	"github.com/jfetkotto/heka/internal/text"
)

// keptSession is the one that what is open gets kept as.
type keptSession struct {
	keeps     bool
	name      string // or "" for the last one of the project
	root, dir string
	aside     bool   // whether what it replaces is not what this began from
	shape     string // of what was kept last
}

var errNoStore = errors.New("nothing is kept between sessions here")

// projectHere returns the working directory, and the top of the project that it is in.
func (e *Editor) projectHere() (root, dir string, err error) {
	if dir, err = os.Getwd(); err != nil {
		return "", "", err
	}
	return picker.Root(dir, e.options.ProjectMarkers), dir, nil
}

// KeepsSession has what is open kept as the last session of the project. It is for when
// heka was started for the project and not for a file.
func (e *Editor) KeepsSession() {
	if root, dir, err := e.projectHere(); err == nil && e.store != nil {
		e.session = keptSession{keeps: true, root: root, dir: dir, aside: true}
	}
}

// inSession reports whether a document is one to open again.
func (e *Editor) inSession(d *Document) bool {
	return d.path != "" && d.disk.exists && d.commit == nil && !d.fixed && !d.output && !ownState(d.path) && slices.Contains(e.docs, d)
}

// spot returns where a document is, at a selection.
func (e *Editor) spot(d *Document, sel edit.Selection, top int) state.Spot {
	p := place{doc: d, at: sel.Primary()}
	if d.hex != nil {
		line := p.row()
		return state.Spot{Path: d.path, Line: line, Column: p.at.Cursor(d.text) - d.text.LineStart(line), Top: top, Hex: true}
	}
	p.leave()
	if !e.options.PersistentUndo {
		p.text = "" // no text of the files is to be kept
	}
	return state.Spot{Path: d.path, Line: p.line, Column: p.col, Top: top, Text: p.text}
}

// sessionNow returns what is open, or nil if that is nothing to open again.
func (e *Editor) sessionNow() *state.Session {
	s := &state.Session{Name: e.session.name, Root: e.session.root, Dir: e.session.dir, Time: e.now()}
	for _, d := range e.docs {
		if !e.inSession(d) {
			continue
		}
		sel, top := d.sel, d.top
		if v := e.viewOf(d); v != nil {
			sel, top = v.sel, v.top
		}
		s.Files = append(s.Files, e.spot(d, sel, top))
	}
	if len(s.Files) == 0 {
		return nil
	}
	n := 0
	var divide func(*split) *state.Split
	divide = func(x *split) *state.Split {
		if v := x.view; v != nil {
			if !e.inSession(v.doc) {
				return nil
			}
			if v == e.view || e.view.isPanel() && v == e.from {
				s.Focus = n
			}
			n++
			at := e.spot(v.doc, v.sel, v.top)
			return &state.Split{View: &at}
		}
		out := &state.Split{Beside: x.beside}
		for _, c := range x.nodes {
			if p := divide(c); p != nil {
				out.Parts = append(out.Parts, p)
			}
		}
		return joined(out)
	}
	s.Layout = divide(e.splits)
	return s
}

// joined returns a split without what divides nothing.
func joined(s *state.Split) *state.Split {
	switch len(s.Parts) {
	case 0:
		return nil
	case 1:
		return s.Parts[0]
	}
	var parts []*state.Split
	for _, p := range s.Parts {
		if p.View == nil && p.Beside == s.Beside {
			parts = append(parts, p.Parts...)
		} else {
			parts = append(parts, p)
		}
	}
	s.Parts = parts
	return s
}

// shapeOf says which files are open and in which views, but not where in them, as that
// changes with every key.
func (e *Editor) shapeOf() string {
	var sb strings.Builder
	for _, d := range e.docs {
		if e.inSession(d) {
			sb.WriteString(d.path)
			sb.WriteByte(0)
		}
	}
	var add func(*split)
	add = func(x *split) {
		if v := x.view; v != nil {
			fmt.Fprintf(&sb, "%d%t,", v.doc.id, v == e.view)
			return
		}
		fmt.Fprintf(&sb, "%t(", x.beside)
		for _, c := range x.nodes {
			add(c)
		}
		sb.WriteByte(')')
	}
	add(e.splits)
	return sb.String()
}

// SessionChanged reports whether what is open is not what was kept of it.
func (e *Editor) SessionChanged() bool { return e.session.keeps && e.shapeOf() != e.session.shape }

// KeepSession keeps what is open, if this is to be a session. With nothing open the one
// there is stays, as it is of more use.
func (e *Editor) KeepSession() {
	k := &e.session
	if !k.keeps || e.store == nil {
		return
	}
	k.shape = e.shapeOf()
	if s := e.sessionNow(); s != nil {
		e.store.SaveSession(s, k.aside)
		k.aside = false
	}
}

// unfinished returns an error if there is something to do before all can be closed.
func (e *Editor) unfinished() error {
	if err := e.leaveCommit(); err != nil {
		return err
	}
	if d := e.toSolve; d != nil && len(d.Conflicts()) > 0 {
		return fmt.Errorf("%s left in %s", countedConflicts(len(d.Conflicts())), d.Name())
	}
	var names []string
	for _, d := range e.docs {
		if d.Modified() {
			names = append(names, d.Name())
		}
	}
	if len(names) > 0 {
		return fmt.Errorf("not written: %s (use :wa to write, or :bc! to lose the changes)", strings.Join(names, ", "))
	}
	return nil
}

// OpenSession closes all that is open, and opens a session in its place.
func (e *Editor) OpenSession(s *state.Session) error {
	if e.store == nil {
		return errNoStore
	}
	if e.isOpen(s) {
		return fmt.Errorf("%s is what is open", titleOf(s))
	}
	if err := e.unfinished(); err != nil {
		return err
	}
	if !slices.ContainsFunc(s.Files, func(f state.Spot) bool { return isFile(f.Path) }) {
		return fmt.Errorf("none of the files of %s are there any more", titleOf(s))
	}
	old, _, err := e.projectHere()
	if err != nil {
		old = ""
	}
	dir, err := enter(s)
	if err != nil {
		return err
	}
	e.KeepSession()
	e.closeAll()
	if old != s.Root {
		e.StopServers() // they are about the other project
	}
	e.session = keptSession{keeps: true, name: s.Name, root: s.Root, dir: dir, aside: s.Before}
	return e.restoreSession(s)
}

// enter goes to the directory that a session was in, or if that is gone to its project.
func enter(s *state.Session) (dir string, err error) {
	for _, dir = range []string{s.Dir, s.Root} {
		if err = os.Chdir(dir); err == nil {
			// Programs that are run go by it, and so does workDir.
			return dir, os.Setenv("PWD", dir)
		}
	}
	return "", fmt.Errorf("the directory of %s: %w", titleOf(s), err)
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// closeAll closes every document and view, and leaves an empty document. There are no
// changes that are not written.
func (e *Editor) closeAll() {
	last := e.view.doc
	for _, d := range e.docs {
		if d != last {
			e.keepLast(d)
		}
	}
	if slices.Contains(e.docs, last) {
		e.keepLast(last) // so that it is the most recent
	}
	for _, d := range e.docs {
		e.leavePlaces(d)
		e.detach(d)
	}
	e.docs = nil
	e.quick, e.last, e.start, e.toSolve, e.diffed = nil, nil, nil, nil, nil
	e.hover, e.completion, e.blamed, e.fill = nil, nil, nil, nil
	e.linked.forget()
	e.mode = Normal
	e.onlyView(newDocument())
}

// onlyView shows one document, and adds it to those that are open.
func (e *Editor) onlyView(d *Document) {
	e.docs = append(e.docs, d)
	e.setSplits(&split{view: &View{doc: d}}, 0)
}

func (e *Editor) setSplits(s *split, focus int) {
	e.splits, e.side = s, nil // the explorer was about another project
	e.listViews()
	e.view = e.views[max(min(focus, len(e.views)-1), 0)]
}

// restoreSession opens the files of a session, in place of the empty document there is.
func (e *Editor) restoreSession(s *state.Session) error {
	empty := e.docs
	e.docs = nil
	var first error
	gone := 0
	open := map[string]*Document{}
	for _, f := range s.Files {
		if !isFile(f.Path) {
			gone++
			continue
		}
		d, err := openDocument(f.Path)
		if err != nil {
			gone++
			if first == nil {
				first = err
			}
			continue
		}
		if open[f.Path] != nil {
			continue
		}
		open[f.Path] = d
		e.openBehind(d, "")
		d.sel, d.top = e.spotIn(d, f)
	}
	if len(e.docs) == 0 {
		e.docs = empty
		return first
	}

	focus, n := 0, 0
	var build func(*state.Split, *int) *split
	build = func(x *state.Split, i *int) *split {
		if x.View != nil {
			at := *i
			*i++
			d := open[x.View.Path]
			if d == nil {
				return nil
			}
			if at == s.Focus {
				focus = n
			}
			n++
			v := &View{doc: d}
			v.sel, v.top = e.spotIn(d, *x.View)
			return &split{view: v}
		}
		out := &split{beside: x.Beside}
		for _, p := range x.Parts {
			if c := build(p, i); c != nil {
				out.nodes = append(out.nodes, c)
			}
		}
		switch len(out.nodes) {
		case 0:
			return nil
		case 1:
			return out.nodes[0]
		}
		return out
	}
	var root *split
	if s.Layout != nil {
		root = build(s.Layout, new(int))
	}
	if root == nil {
		d := e.docs[0]
		root = &split{view: &View{doc: d, sel: d.sel, top: d.top}}
	}
	e.setSplits(root, focus)
	e.settle() // also before the first key
	e.session.shape = e.shapeOf()
	if gone > 0 {
		e.session.shape = "" // for it to be kept without them
	}
	e.sayRestored(s, gone)
	return first
}

// spotIn returns where a place of a session is in a document.
func (e *Editor) spotIn(d *Document, at state.Spot) (edit.Selection, int) {
	if at.Hex != (d.hex != nil) {
		return d.sel, d.top // the lines are others, but this is where the cursor last was
	}
	p := place{line: max(at.Line, 0), col: max(at.Column, 0), text: at.Text}
	r := p.in(d)
	if last := d.text.Lines() - 1; p.line == last && d.text.LineStart(last) == d.text.Len() {
		r = edit.Point(d.text.Len()) // which is no line to look for, but one can be on it
	}
	line := d.text.Line(r.Head)
	return edit.Select(0, r), max(min(at.Top+line-p.line, line), 0)
}

func (e *Editor) sayRestored(s *state.Session, gone int) {
	msg := titleOf(s) + ": " + number(len(e.docs), "file", "files")
	if gone > 0 {
		msg += fmt.Sprintf(", and %d that could not be opened", gone)
	}
	var unsaved []string
	for _, d := range e.docs {
		if d.unsaved > 0 {
			unsaved = append(unsaved, d.Name())
		}
	}
	if len(unsaved) > 0 {
		msg += "; unsaved changes were found, see :recover in " + strings.Join(unsaved, ", ")
	}
	e.say("%s", msg)
}

// titleOf returns what to call a session.
func titleOf(s *state.Session) string {
	switch {
	case s.Name != "":
		return "session " + s.Name
	case s.Before:
		return "the session before the last"
	}
	return "the last session"
}

// sessions returns those that there are, the ones of this project first.
func (e *Editor) sessions() []*state.Session {
	if e.store == nil {
		return nil
	}
	root, _, err := e.projectHere()
	if err != nil {
		root = e.session.root
	}
	return e.store.Sessions(root)
}

// FindSession returns a session by its name, or the last one of the project for "".
func FindSession(list []*state.Session, name string) (*state.Session, error) {
	if name != "" {
		if err := state.CheckSessionName(name); err != nil {
			return nil, err
		}
	}
	var names []string
	for _, s := range list {
		if s.Name == name && !s.Before {
			return s, nil
		}
		if s.Name != "" {
			names = append(names, s.Name)
		}
	}
	if name == "" {
		return nil, errors.New("there is no session of this project yet: heka without a file keeps one")
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("there is no session %s: in heka, :session add %s makes one", name, name)
	}
	return nil, fmt.Errorf("there is no session %s, only %s", name, strings.Join(names, ", "))
}

// sessionTyped does what :session is given.
func (e *Editor) sessionTyped(line string, force bool) error {
	if e.store == nil {
		return errNoStore
	}
	args := strings.Fields(line)
	if len(args) == 0 || len(args) == 1 && args[0] == "list" {
		e.pickSession()
		return nil
	}
	word, name := args[0], ""
	if len(args) == 2 {
		name = args[1]
	}
	switch {
	case (word == "add" || word == "rm") && len(args) == 1:
		return errors.New("which session? It is :session " + word + " and a name")
	case word == "add" && len(args) == 2:
		return e.addSession(name, force)
	case word == "rm" && len(args) == 2:
		s, err := FindSession(e.sessions(), name)
		if err != nil {
			return err
		}
		e.removeSession(s)
		e.say("session %s is gone, but not its files", name)
		return nil
	case len(args) > 1:
		return errors.New("it is :session and a name, or one of add, rm and list")
	}
	s, err := FindSession(e.sessions(), word)
	if err != nil {
		return err
	}
	return e.OpenSession(s)
}

// completeSession returns what a line with :session could go on as.
func (e *Editor) completeSession(line, arg string) (from int, items []string) {
	from = strings.LastIndexByte(arg, ' ') + 1
	before := strings.Fields(arg[:from])
	for _, s := range e.sessions() {
		if s.Name != "" {
			items = append(items, s.Name)
		}
	}
	switch {
	case len(before) == 0:
		items = append(items, state.SessionWords...)
	case len(before) > 1 || before[0] != "add" && before[0] != "rm":
		return 0, nil
	}
	return len(line) - len(arg) + from, matching(items, arg[from:])
}

// addSession gives what is open a name, by which it is kept from now on.
func (e *Editor) addSession(name string, force bool) error {
	if err := state.CheckSessionName(name); err != nil {
		return err
	}
	for _, s := range e.sessions() {
		switch {
		case s.Name == name && !s.Here && !force:
			return fmt.Errorf("%s has a session %s: use :session! add %s to replace it", fromHome(s.Root), name, name)
		case s.Name != name && strings.EqualFold(s.Name, name):
			return fmt.Errorf("there is a session %s, and not all disks tell the two apart", s.Name)
		}
	}
	root, dir, err := e.projectHere()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(e.docs, e.inSession) {
		return errors.New("there is no file open to keep")
	}
	if e.session.name != "" && e.session.name != name {
		e.KeepSession() // as it is left
	}
	e.session = keptSession{keeps: true, name: name, root: root, dir: dir}
	e.KeepSession()
	e.say("kept as session %s, from now on also when you quit", name)
	return nil
}

func (e *Editor) removeSession(s *state.Session) {
	e.store.RemoveSession(s)
	if e.isOpen(s) {
		e.session.keeps = false // or it would come back
	}
}

// isOpen reports whether a session is the one in use.
func (e *Editor) isOpen(s *state.Session) bool {
	k := e.session
	return k.keeps && k.name == s.Name && !s.Before && (s.Name != "" || s.Here && !k.aside)
}

// pickSession lists the sessions, to open one or to manage them.
func (e *Editor) pickSession() {
	if e.store == nil {
		e.fail(errNoStore)
		return
	}
	list := e.sessions()
	if len(list) == 0 {
		e.promptTyped("session add ")
		e.say("there are no sessions yet: give this one a name")
		return
	}
	width := 0
	name := func(s *state.Session) string {
		switch {
		case s.Name != "":
			return s.Name
		case s.Before:
			return "(before)"
		}
		return "(last)"
	}
	for _, s := range list {
		width = max(width, len(name(s)))
	}
	p := &Picker{Title: "Sessions"}
	for _, s := range list {
		detail := e.when(s.Time)
		if e.isOpen(s) {
			detail = "open"
		}
		p.items = append(p.items, fmt.Sprintf("%-*s  %s", width, name(s), fromHome(s.Root)))
		p.details = append(p.details, detail)
	}
	p.accept = func(item int, _ openAs) error { return e.OpenSession(list[item]) }
	p.remove = func(item int) {
		e.removeSession(list[item])
		p.details = slices.Delete(p.details, item, item+1)
		list = slices.Delete(list, item, item+1)
	}
	p.add = func() { e.promptTyped("session add ") }
	p.diff = func(item int) []DiffLine {
		if item >= len(list) {
			return nil
		}
		w, h := p.previewSize()
		var out []DiffLine
		for _, line := range sketch(list[item], w-2, h) {
			out = append(out, DiffLine{Kind: DiffNote, Text: line})
		}
		return out
	}
	e.openPicker(p)
}

// fromHome returns a path as it is best read wherever one is.
func fromHome(path string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(home, path); err == nil && filepath.IsLocal(rel) {
			return filepath.Join("~", rel)
		}
	}
	return path
}

// when says when something was.
func (e *Editor) when(t time.Time) string { return When(t, e.now()) }

// When says when something was, as short as is clear at a time.
func When(t, now time.Time) string {
	t = t.In(now.Location())
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, t.Location()) }
	switch day(t) {
	case day(now):
		return t.Format("15:04")
	case day(now.AddDate(0, 0, -1)):
		return "yesterday " + t.Format("15:04")
	}
	if t.Year() == now.Year() {
		return t.Format("2 Jan 15:04")
	}
	return t.Format("2 Jan 2006")
}

// SessionList returns the sessions as lines, for the shell.
func SessionList(list []*state.Session, now time.Time) string {
	var sb strings.Builder
	for _, s := range list {
		name := s.Name
		switch {
		case s.Before:
			continue // which the shell cannot open
		case name == "":
			name = "(last here)"
		}
		fmt.Fprintf(&sb, "%-16s %s  %s, %s\n", name, fromHome(s.Root), number(len(s.Files), "file", "files"), When(s.Time, now))
	}
	return sb.String()
}

// The least room that a view gets in a sketch, with the lines around it.
const minSketchWidth, minSketchHeight = 8, 3

// sketch draws how a session divides the screen, with its files below that.
func sketch(s *state.Session, w, h int) (out []string) {
	views := s.Layout.Views()
	if boxes := min(h/2, 11); len(views) > 1 && fits(s.Layout, min(w, 60), boxes) {
		c := newCanvas(min(w, 60), boxes)
		n := 0
		c.split(s.Layout, 0, 0, c.w-1, c.h-1, func(at *state.Spot) string {
			label := " "
			if n == s.Focus {
				label = "›"
			}
			n++
			return label + filepath.Base(at.Path) + ":" + strconv.Itoa(at.Line+1)
		})
		out = append(c.lines(), "")
	}
	for _, f := range s.Files {
		name := f.Path
		if rel, err := filepath.Rel(s.Root, f.Path); err == nil && filepath.IsLocal(rel) {
			name = rel
		} else {
			name = fromHome(name)
		}
		out = append(out, name+":"+strconv.Itoa(f.Line+1))
	}
	if over := len(out) - h; over > 0 && h > 1 {
		out = append(out[:h-1], fmt.Sprintf("and %d more", over+1))
	}
	return out
}

// fits reports whether every view gets enough room.
func fits(s *state.Split, w, h int) bool {
	if s.View != nil {
		return w >= minSketchWidth && h >= minSketchHeight
	}
	n := len(s.Parts)
	return !slices.ContainsFunc(s.Parts, func(p *state.Split) bool {
		if s.Beside {
			return !fits(p, (w-1)/n+1, h)
		}
		return !fits(p, w, (h-1)/n+1)
	})
}

// canvas is a drawing made of lines. Each cell has which of its neighbours it is joined to,
// or else some text.
type canvas struct {
	w, h  int
	joins [][]int
	text  [][]string
}

const (
	joinUp = 1 << iota
	joinDown
	joinLeft
	joinRight
)

var joints = map[int]string{
	joinUp | joinDown: "│", joinLeft | joinRight: "─",
	joinDown | joinRight: "┌", joinDown | joinLeft: "┐", joinUp | joinRight: "└", joinUp | joinLeft: "┘",
	joinUp | joinDown | joinRight: "├", joinUp | joinDown | joinLeft: "┤",
	joinLeft | joinRight | joinDown: "┬", joinLeft | joinRight | joinUp: "┴",
	joinUp | joinDown | joinLeft | joinRight: "┼",
}

func newCanvas(w, h int) *canvas {
	c := &canvas{w: w, h: h}
	for range h {
		c.joins = append(c.joins, make([]int, w))
		c.text = append(c.text, make([]string, w))
	}
	return c
}

// split draws a part of the screen with a line around it, that it has in common with its
// neighbours.
func (c *canvas) split(s *state.Split, x0, y0, x1, y1 int, label func(*state.Spot) string) {
	if s.View == nil {
		n := len(s.Parts)
		for i, p := range s.Parts {
			if s.Beside {
				c.split(p, x0+(x1-x0)*i/n, y0, x0+(x1-x0)*(i+1)/n, y1, label)
			} else {
				c.split(p, x0, y0+(y1-y0)*i/n, x1, y0+(y1-y0)*(i+1)/n, label)
			}
		}
		return
	}
	for x := x0; x < x1; x++ {
		for _, y := range []int{y0, y1} {
			c.joins[y][x] |= joinRight
			c.joins[y][x+1] |= joinLeft
		}
	}
	for y := y0; y < y1; y++ {
		for _, x := range []int{x0, x1} {
			c.joins[y][x] |= joinDown
			c.joins[y+1][x] |= joinUp
		}
	}
	t, x := text.New(label(s.View)), x0+1
	for at := 0; at < t.Len(); {
		next := t.NextGrapheme(at)
		g := t.Text(at, next)
		w := max(text.Width(g), 1)
		if x+w > x1-1 && next < t.Len() || x+w > x1 {
			c.text[y0+1][x] = "…"
			break
		}
		c.text[y0+1][x] = g
		for i := 1; i < w; i++ {
			c.text[y0+1][x+i] = "\x00" // which g covers
		}
		x, at = x+w, next
	}
}

func (c *canvas) lines() (out []string) {
	for y := range c.h {
		var sb strings.Builder
		for x := range c.w {
			switch t := c.text[y][x]; {
			case t == "\x00":
			case t != "":
				sb.WriteString(t)
			case c.joins[y][x] != 0:
				sb.WriteString(joints[c.joins[y][x]])
			default:
				sb.WriteByte(' ')
			}
		}
		out = append(out, sb.String())
	}
	return out
}
