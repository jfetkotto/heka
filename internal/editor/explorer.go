package editor

import (
	"cmp"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/picker"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/worker"
)

// explorer is the tree of the files of a project, at the left of all else. Its text is made
// anew from what is known of the directories, each time that this changes. Only those that
// are open in the tree are read, as a project can be too large to go through.
type explorer struct {
	doc  *Document // which is in no list of documents, as it is none to work on
	root string
	rows []*fileRow // one for each line
	open map[string]bool
	dirs map[string]*listedDir // by path, those that were read
	all  bool                  // whether to show what is left out
	// want is the path to put the cursor on as soon as there is a row for it, or "".
	want  string
	told  bool // which keys there are
	watch *dirWatcher
	repos map[string]*repoFiles // by the path of their top, without links
	above map[string]bool       // the directories that those with changes are in
	icons icons
}

type listedDir struct {
	picker.Listing
	err    error
	known  bool // whether it was ever read
	busy   bool // it is being read
	again  bool // and has to be once more after that
	stamps dirStamp
}

// fileRow is a file or a directory in the tree.
type fileRow struct {
	picker.Entry
	path  string
	depth int
	at    int  // where the name begins in the line
	icon  icon // before the name, or none
	gone  bool // it is only there for git
	// repo is the top of the repository that it is in, without links, and rel its path from
	// there with a / between directories. For the top of one they are of that one.
	repo, rel string
	signs     []FileSign
}

const (
	explorerWidth    = 32
	minExplorerSpace = 60 // of the screen, to have one
)

var errNotInExplorer = errors.New("this is for the explorer, which space e opens")

var errOnlyTree = errors.New("a creates a file, r renames one and d deletes it: the tree itself is no text")

func (v *View) isExplorer() bool { return v.doc.explorer != nil }

// Explorer reports whether the view shows the tree of files.
func (v *View) Explorer() bool { return v.isExplorer() }

// explorerKeys are the keys that do something else in the explorer.
var explorerKeys = map[string]string{
	"ret": "explorer_open", "C-s": "explorer_open_below", "C-v": "explorer_open_beside",
	"l": "explorer_expand", "right": "explorer_expand", "h": "explorer_collapse", "left": "explorer_collapse",
	".": "explorer_show_all", "a": "explorer_create", "r": "explorer_rename", "d": "explorer_delete",
	"s": "explorer_stage", "u": "explorer_unstage",
}

// toggleExplorer goes to the explorer, and shows it if it is not there. From inside it
// hides it.
func (e *Editor) toggleExplorer() {
	if e.view.isExplorer() {
		e.hideExplorer()
		return
	}
	if e.side == nil {
		if err := e.showExplorer(); err != nil {
			e.fail(err)
			return
		}
	}
	e.leavePanels()
	path := e.view.doc.path
	e.focus(e.side)
	if path != "" {
		e.reveal(path)
	}
	if x := e.explorer; !x.told && !e.options.ExplorerKeys {
		x.told = true
		e.say("ret: open, a: create, r: rename, d: delete, s: stage, u: unstage, .: show all")
	}
}

func (e *Editor) showExplorer() error {
	if e.w > 0 && e.w < minExplorerSpace {
		return errors.New("there is no room to show the explorer")
	}
	root, _, err := e.projectHere()
	if err != nil {
		return err
	}
	x := e.explorer
	if x == nil || x.root != root {
		d := fixedDocument("["+filepath.Base(root)+"]", "", "")
		x = &explorer{doc: d, root: root, open: map[string]bool{root: true}, dirs: map[string]*listedDir{}, repos: map[string]*repoFiles{}, icons: icons{}}
		d.explorer, e.explorer = x, x
	}
	x.watch = watchDirs(x, e.messages)
	// What was still being read when it was hidden is given up, and nobody waits for it.
	for _, d := range x.dirs {
		d.busy, d.again = false, false
	}
	for _, r := range x.repos {
		r.busy, r.again = false, false
	}
	e.side = &View{doc: x.doc, top: x.doc.top, sel: x.doc.sel}
	e.listViews()
	e.outdateExplorer()
	return nil
}

func (e *Editor) hideExplorer() {
	v := e.side
	e.leavePanels()
	v.doc.sel, v.doc.top = v.sel, v.top
	e.explorer.watch.stop()
	e.side = nil
	e.listViews()
}

// dropExplorer forgets the explorer, as what is worked on is another project.
func (e *Editor) dropExplorer() {
	if e.side != nil {
		e.hideExplorer()
	}
	e.explorer = nil
}

// outdateExplorer has what the explorer shows found out anew. If it is hidden that is done
// when it is shown.
func (e *Editor) outdateExplorer() { e.outdateExplorerFor("") }

// outdateExplorerFor does that for what heka has done with a file, or in a repository. Git is not
// asked about others then, of which there can be hundreds.
func (e *Editor) outdateExplorerFor(path string) {
	if e.side == nil {
		return
	}
	x := e.explorer
	e.drawExplorer()
	for _, r := range x.rows {
		if d := x.dirs[r.path]; r.Dir && x.open[r.path] && d != nil && d.known {
			e.readDir(r.path, true)
		}
	}
	for _, top := range x.reposOf(path) {
		e.readRepo(top, true)
	}
}

// reveal opens the directories that a file is in, and puts the cursor on it.
func (e *Editor) reveal(path string) {
	x := e.explorer
	if !below(x.root, path) {
		return
	}
	for dir := filepath.Dir(path); dir != x.root; dir = filepath.Dir(dir) {
		x.open[dir] = true
	}
	x.want = path
	e.drawExplorer()
}

// drawExplorer has the rows say what is known by now.
func (e *Editor) drawExplorer() {
	x := e.explorer
	if x == nil || e.side == nil {
		return
	}
	was, v := x.rows, e.side
	x.above = x.aboveChanged()
	x.rows = x.tree()
	var sb strings.Builder
	for i, r := range x.rows {
		if i > 0 {
			sb.WriteByte('\n')
		}
		if e.options.Icons {
			r.icon = x.iconOf(r)
		}
		sb.WriteString(r.line(x.open[r.path]))
	}
	for _, r := range x.rows {
		if d := x.dirs[r.path]; r.Dir && !r.gone && x.open[r.path] && (d == nil || !d.known && !d.busy) {
			e.readDir(r.path, false)
		}
	}
	x.watch.look(x)

	t := x.doc.text
	line := t.Line(v.sel.Primary().Cursor(t))
	to := -1
	if x.want != "" {
		to = x.rowOf(x.want)
	}
	if s := sb.String(); s != t.String() {
		x.doc.version++
		x.doc.text = text.New(s)
		e.leavePlaces(x.doc) // which are in the text as it was
		if to < 0 && line < len(was) {
			if to = x.rowOf(was[line].path); to < 0 {
				to = min(line, len(x.rows)-1) // what came after it is there now
				if x.want == "" {
					x.want = was[line].path // it can come back, as what git still has of it
				}
			}
		}
		to = max(to, 0)
		v.top = max(min(v.top+to-line, len(x.rows)-v.height), 0) // what is in sight stays there
		if v == e.view && e.mode == Select {
			e.mode = Normal
		}
	}
	if to < 0 {
		return
	}
	if x.want != "" && x.rows[to].path == x.want {
		x.want = ""
	}
	e.putInExplorer(to)
}

// putInExplorer puts the cursor on a row.
func (e *Editor) putInExplorer(row int) {
	x := e.explorer
	at := x.doc.text.LineStart(row) + x.rows[row].at
	e.setSelection(e.side, edit.Select(0, edit.Point(at)))
	e.side.follow(at)
}

func (x *explorer) rowOf(path string) int {
	return slices.IndexFunc(x.rows, func(r *fileRow) bool { return r.path == path })
}

// tree returns the rows there are to be, from the top directory on.
func (x *explorer) tree() []*fileRow {
	top := &fileRow{Entry: picker.Entry{Name: filepath.Base(x.root), Dir: true}, path: x.root}
	if d := x.dirs[x.root]; d != nil {
		top.repo, top.rel = d.Repo, relIn(d.Repo, d.Real)
	}
	var out []*fileRow
	var add func(r *fileRow)
	add = func(r *fileRow) {
		x.sign(r)
		out = append(out, r)
		if !r.Dir || !x.open[r.path] {
			return
		}
		for _, c := range x.inside(r) {
			if !c.Out || x.all {
				add(c)
			}
		}
	}
	add(top)
	return out
}

// inside returns what is in a directory: what is on disk, and what git has besides.
func (x *explorer) inside(r *fileRow) []*fileRow {
	var out []*fileRow
	repo, rel := r.repo, r.rel
	there := map[string]bool{}
	add := func(f picker.Entry, gone bool) {
		c := &fileRow{Entry: f, path: filepath.Join(r.path, f.Name), depth: r.depth + 1, gone: gone, repo: repo}
		if repo != "" {
			c.rel = strings.TrimPrefix(rel+"/"+f.Name, "/")
		}
		out = append(out, c)
		there[f.Name] = true
	}
	if d := x.dirs[r.path]; d != nil && !r.gone {
		repo, rel = d.Repo, relIn(d.Repo, d.Real)
		for _, f := range d.Entries {
			f.Out = f.Out || r.Out
			add(f, false)
			if c := out[len(out)-1]; f.Repo {
				c.repo, c.rel = filepath.Join(d.Real, f.Name), ""
			}
		}
		if !d.known || d.err != nil {
			return out // so nobody knows what is gone
		}
	}
	for _, f := range x.goneIn(repo, rel) {
		if !there[f.Name] {
			add(f, true)
		}
	}
	slices.SortFunc(out, func(a, b *fileRow) int {
		return cmp.Or(btoi(b.Dir)-btoi(a.Dir), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.Name, b.Name))
	})
	return out
}

// relIn returns the path of a directory from the top of the repository that it is in, which
// is "" for the top itself.
func relIn(top, dir string) string {
	if top == "" || top == dir {
		return ""
	}
	return filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(dir, top), string(filepath.Separator)))
}

// oneLine shows characters in names that would do something to the line.
func oneLine(name string) string {
	return strings.Map(func(c rune) rune {
		if c < ' ' || c == 0x7f || c == 0x85 || c == 0x2028 || c == 0x2029 {
			return '␤'
		}
		return c
	}, strings.ToValidUTF8(name, "�"))
}

// iconOf returns the symbol for a row. The top has none, as it is what all is in.
func (x *explorer) iconOf(r *fileRow) icon {
	switch {
	case r.depth == 0:
		return icon{}
	case r.Dir && x.open[r.path]:
		return icon{openFolderIcon, "directory"}
	case r.Dir:
		return icon{folderIcon, "directory"}
	case r.Link:
		return linkIcon
	}
	return x.icons.of(r.Name)
}

// line returns the text of a row, and keeps where the name is in it.
func (r *fileRow) line(open bool) string {
	name := oneLine(r.Name)
	if r.Dir {
		name += "/"
	}
	before := " "
	if r.depth > 0 {
		before += strings.Repeat("  ", r.depth-1)
		switch {
		case r.icon.symbol != "":
			before += r.icon.symbol + " " // which says too if a directory is open
		case !r.Dir:
			before += "  "
		case open:
			before += "▾ "
		default:
			before += "▸ "
		}
	}
	r.at = len(before)
	return before + name
}

// spans returns the colours of the rows.
func (x *explorer) spans(from, to int) (out []syntax.Span) {
	t := x.doc.text
	for line := t.Line(from); line < len(x.rows); line++ {
		start, r := t.LineStart(line), x.rows[line]
		if start >= to {
			break
		}
		scope := ""
		if r.Out || r.gone {
			scope = "comment"
		} else if r.Dir {
			scope = "directory"
		}
		add := func(a, b int, scope string) {
			if a, b = max(a, from), min(b, to); a < b && scope != "" {
				out = append(out, syntax.Span{From: a, To: b, Scope: scope})
			}
		}
		if scope != "" {
			add(start, t.LineEnd(line), scope)
		} else {
			add(start, start+r.at, r.icon.scope)
		}
	}
	return out
}

// selectedRows returns the rows of the explorer that are selected, without those that are
// below another one of them.
func (e *Editor) selectedRows() ([]*fileRow, error) {
	if !e.view.isExplorer() {
		return nil, errNotInExplorer
	}
	x, t := e.explorer, e.view.doc.text
	var out []*fileRow
	next, dir := 0, "" // the row after those looked at, and the last directory that is selected
	for _, r := range e.view.sel.Ranges() {
		a, b := lines(t, r)
		for i := max(a, next); i <= min(b, len(x.rows)-1); i++ {
			f := x.rows[i]
			if dir != "" && below(dir, f.path) {
				continue
			}
			if dir = ""; f.Dir { // what is in it comes next
				dir = f.path
			}
			out = append(out, f)
		}
		next = max(next, b+1)
	}
	return out, nil
}

// currentRow returns the row that the cursor is on.
func (e *Editor) currentRow() (*fileRow, error) {
	if !e.view.isExplorer() {
		return nil, errNotInExplorer
	}
	x := e.explorer
	if i := x.doc.text.Line(e.cursor(e.view)); i < len(x.rows) {
		return x.rows[i], nil
	}
	return nil, errors.New("there is nothing here yet")
}

// onRow returns a command that does something with the row of the cursor.
func onRow(f func(e *Editor, r *fileRow) error) func(*Editor) {
	return func(e *Editor) {
		r, err := e.currentRow()
		if err == nil {
			err = f(e, r)
		}
		e.fail(err)
	}
}

// openRow opens a file, or opens or closes a directory.
func openRow(as openAs) func(*Editor, *fileRow) error {
	return func(e *Editor, r *fileRow) error {
		switch {
		case r.Dir && as == openHere:
			return e.expandDir(r, !e.explorer.open[r.path])
		case r.Dir:
			return errors.New(oneLine(r.Name) + " is a directory")
		case r.gone:
			return errors.New(oneLine(r.Name) + " is deleted, and only git still has it")
		}
		if info, err := os.Stat(r.path); err != nil {
			return err // opening it would begin a new one
		} else if !info.Mode().IsRegular() {
			return errors.New(oneLine(r.Name) + " is no file to edit")
		}
		e.leavePanels()
		var err error
		e.jump(func() { err = e.openPath(r.path, as) })
		return err
	}
}

// expand opens a directory in the tree, or closes it.
func (e *Editor) expandDir(r *fileRow, open bool) error {
	x := e.explorer
	if r.path == x.root {
		return nil // which is all there is
	}
	if !open {
		delete(x.open, r.path)
	} else {
		x.open[r.path] = true
		if x.dirs[r.path] != nil {
			e.readDir(r.path, true) // it was not looked at while it was closed
		}
	}
	x.want = r.path
	e.drawExplorer()
	return nil
}

// expandRow opens a directory, and in one that is open goes to the first thing in it.
func expandRow(e *Editor, r *fileRow) error {
	x := e.explorer
	if !r.Dir {
		return nil
	}
	if !x.open[r.path] {
		return e.expandDir(r, true)
	}
	if i := x.rowOf(r.path) + 1; i < len(x.rows) && x.rows[i].depth > r.depth {
		e.putInExplorer(i)
	}
	return nil
}

// collapseRow closes a directory, and from anything else goes to the one that it is in.
func collapseRow(e *Editor, r *fileRow) error {
	x := e.explorer
	if r.Dir && x.open[r.path] && r.path != x.root {
		return e.expandDir(r, false)
	}
	if i := x.rowOf(filepath.Dir(r.path)); i >= 0 {
		e.putInExplorer(i)
	}
	return nil
}

func (e *Editor) toggleLeftOut() {
	if !e.view.isExplorer() {
		e.fail(errNotInExplorer)
		return
	}
	x := e.explorer
	x.all = !x.all
	e.drawExplorer()
	if x.all {
		e.say("all files are shown")
	} else {
		e.say("what git ignores and what exclude has is left out")
	}
}

// readDir has a directory read on another goroutine. If that is going on already it is done
// once more after that with again, as there is news since it began.
func (e *Editor) readDir(path string, again bool) {
	x := e.explorer
	d := x.dirs[path]
	if d == nil {
		d = &listedDir{}
		x.dirs[path] = d
	}
	if d.busy {
		d.again = d.again || again
		return
	}
	d.busy = true
	base, err := filepath.Rel(x.root, path)
	if err != nil || base == "." {
		base = ""
	}
	send, exclude, w := e.sender(x.watch.ctx), e.options.Exclude, x.watch
	worker.Go(func() {
		stamps := stampOf(path) // before it is read, for what comes after to be noticed
		l, err := picker.List(w.ctx, path, exclude, filepath.ToSlash(base))
		send(dirListed{x, w, path, l, err, stamps})
	})
}

type dirListed struct {
	x       *explorer
	watch   *dirWatcher // that there was when it was asked for
	path    string
	listing picker.Listing
	err     error
	stamps  dirStamp
}

func (m dirListed) apply(e *Editor) {
	x := m.x
	if e.explorer != x || e.side == nil || x.watch != m.watch || x.dirs[m.path] == nil {
		return
	}
	d := x.dirs[m.path]
	again, first := d.again, !d.known
	d.busy, d.again, d.stamps = false, false, m.stamps
	if m.err != nil && errors.Is(m.err, fs.ErrNotExist) && m.path != x.root {
		delete(x.dirs, m.path)
		delete(x.open, m.path)
		e.drawExplorer()
		return
	}
	d.Listing, d.err, d.known = m.listing, m.err, true
	if m.err != nil && first {
		e.fail(m.err)
	}
	tops := []string{d.Repo}
	for _, f := range d.Entries {
		if f.Repo && !f.Out {
			tops = append(tops, filepath.Join(d.Real, f.Name))
		}
	}
	for _, top := range tops {
		if x.repos[top] == nil {
			e.readRepo(top, false)
		}
	}
	e.drawExplorer()
	if again {
		e.readDir(m.path, false)
	}
}

// moved has a directory that was renamed stay open, with all that is open in it.
func (x *explorer) moved(from, to string) {
	if x == nil {
		return
	}
	for path := range maps.Clone(x.open) {
		if path == from || below(from, path) {
			delete(x.open, path)
			x.open[to+path[len(from):]] = true
		}
	}
}

// clickRow puts the cursor on a row that was clicked on, and opens it if it was there.
func (e *Editor) clickRow(row int, focused bool) {
	x := e.explorer
	x.want = ""
	if row >= len(x.rows) {
		return
	}
	if focused && e.view.sel.Len() == 1 && x.doc.text.Line(e.cursor(e.view)) == row {
		e.fail(openRow(openHere)(e, x.rows[row]))
		return
	}
	e.putInExplorer(row)
}

// toNames moves cursors in the explorer to where the name of their row begins, or only those
// that are before it. An icon is often wider than its column, and would have a cursor on a
// part of it. Ranges of more than a character stay as they are.
func (e *Editor) toNames(v *View, all bool) {
	x, t := v.doc.explorer, v.doc.text
	v.sel = v.sel.Transform(func(r edit.Range) edit.Range {
		line := t.Line(r.From())
		if line >= len(x.rows) || r.To() > t.NextGrapheme(r.From()) {
			return r
		}
		at := t.LineStart(line) + x.rows[line].at
		if all || r.From() < at {
			return edit.Point(at).Block(t)
		}
		return r
	})
}

// FileName returns where the name in a row of the explorer begins, and whether the row is one
// that something would be done with.
func (v *View) FileName(line int) (at int, chosen bool) {
	x, t := v.doc.explorer, v.doc.text
	if x == nil || line >= len(x.rows) {
		return 0, false
	}
	for _, r := range v.sel.Ranges() {
		a, b := lines(t, r)
		chosen = chosen || a <= line && line <= b
	}
	return t.LineStart(line) + x.rows[line].at, chosen
}
