package editor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/worker"
)

// minMergeWidth is the least that each of the three columns needs to be of use.
const minMergeWidth = 40

// merged returns the view of the file that a view is about: the one in the middle if it
// is one of the sides of a merge, or else itself.
func (v *View) merged() *View {
	if c := v.compared; c != nil && c.merge {
		return c.cols[c.main].view
	}
	return v
}

// ConflictAt returns what a line is in a conflict, or 0 if it is in none. The sides of a
// merge have no marks, but their lines are in one as well.
func (v *View) ConflictAt(line int) ConflictPart {
	if v.merged() == v {
		return v.doc.ConflictAt(line)
	}
	c := v.compared
	for _, b := range c.column(v).blocks {
		if line >= b[0] && line < b[1] {
			if v == c.cols[0].view {
				return ConflictOurs
			}
			return ConflictTheirs
		}
	}
	return 0
}

// selectedConflicts returns the conflicts that the selection touches, in the file or
// beside it.
func (e *Editor) selectedConflicts() (out []diff.Conflict) {
	v, spans := e.view, e.selectedSpans()
	main := v.merged()
	if main == v {
		for _, c := range v.doc.Conflicts() {
			if spans.touch(c.Start, c.End) {
				out = append(out, c)
			}
		}
		return out
	}
	v.compared.align()
	mine, last := v.compared.column(v), lastLine(v.doc.text)
	var beside []diff.Conflict
	for i, c := range main.doc.Conflicts() {
		from, to := mine.blocks[i][0], mine.blocks[i][1]
		switch {
		case from < to && spans.touch(from, to-1) || from == to && spans.around(from, mine.count()):
			out = append(out, c)
		case from == to && spans.touch(min(from, last), min(from, last)):
			beside = append(beside, c)
		}
	}
	if len(out) == 0 && len(beside) > 0 {
		out = beside[:1] // the side has nothing there, and the cursor is as near as it gets
	}
	return out
}

// around reports whether what is before a line and what is after it are both in the same
// of the spans, as far as there is any of n lines.
func (s lineSpans) around(line, n int) bool {
	return slices.ContainsFunc(s, func(x [2]int) bool {
		return x[0] < x[1] && (x[0] < line || line == 0) && (x[1] >= line || line >= n) && x[0] <= line
	})
}

// changeIn makes changes to the document of a view, whether it has the keys or not, as a
// step of its own to undo.
func (e *Editor) changeIn(v *View, changes []edit.Change) {
	d := v.doc
	if v == e.view {
		d.history.Checkpoint()
		e.changeLines(changes)
		d.history.Checkpoint()
		return
	}
	c, err := edit.NewChangeSet(d.text.Len(), changes...)
	if err != nil {
		e.fail(err)
		return
	}
	e.changeWhole(d, c)
}

// carry puts the selected changes of a comparison into what is beside it, or takes them
// from there.
func (e *Editor) carry(take bool) error {
	if e.mode == Select {
		e.mode = Normal
	}
	c := e.view.compared
	if c == nil {
		return errors.New("there is nothing beside this: space g d compares it with the last commit")
	}
	for _, x := range c.cols {
		if x.doc.hex != nil {
			if err := e.hexDone(x.doc); err != nil {
				return err
			}
		}
	}
	c.align()
	mine, main := c.column(e.view), c.cols[c.main]
	if c.merge {
		switch {
		case mine == main && take:
			return errors.New("there are two sides: space g o takes ours, and space g t theirs")
		case mine == main:
			return errors.New("the sides stay as they are: space g p in one of them puts a change into the file")
		case take:
			return errFixed
		case len(e.selectedConflicts()) > 0:
			return e.solve(sides{ours: mine == c.cols[0], theirs: mine != c.cols[0]})
		}
	}
	other := main
	if mine == main {
		other = c.other(mine)
	}
	from, to := mine, other
	if take {
		from, to = other, mine
	}
	if to.doc.fixed {
		return errFixed
	}
	hunks := mine.hunks
	if mine == main {
		hunks = other.hunks
	}
	spans := e.selectedSpans()
	var changes []edit.Change
	for _, h := range hunks {
		if mine == main { // what is to say where it is goes first
			h = diff.Hunk{A: h.B, AEnd: h.BEnd, B: h.A, BEnd: h.AEnd}
		}
		if c.merge && inBlocks(main.doc.Conflicts(), h) {
			continue // it has marks in it, which are not to go like this
		}
		if !spans.touch(hunkLines(h.A, h.AEnd)) {
			continue
		}
		if take {
			h = diff.Hunk{A: h.B, AEnd: h.BEnd, B: h.A, BEnd: h.AEnd}
		}
		s := from.textOf(h.A, h.AEnd)
		if from.doc.loose {
			s = to.doc.withEnds(s)
		}
		changes = append(changes, to.replace(h.B, h.BEnd, s))
	}
	if len(changes) == 0 {
		return errNoHunk
	}
	at := e.cursor(to.view)
	e.changeIn(to.view, changes)
	if d := to.doc; d.hex != nil { // whole rows were replaced, but the cursor is on a byte
		e.layOut(d)
		e.setSelection(to.view, edit.Select(0, edit.Point(min(at, d.text.Len()))))
	}
	if take {
		e.say("%s taken from %s", counted(len(changes)), from.doc.Name())
	} else {
		e.say("%s put into %s", counted(len(changes)), to.doc.Name())
	}
	return nil
}

// replace returns the change that puts lines in place of others. Where the last line
// has no end, it gets one if there is something after it now.
func (x *column) replace(from, to int, s string) edit.Change {
	t := x.doc.text
	at := func(line int) int {
		if line >= x.count() {
			return t.Len()
		}
		return t.LineStart(line)
	}
	c := edit.Change{From: at(from), To: at(to), Text: s}
	if c.Text == "" {
		return c
	}
	if to < x.count() && !strings.HasSuffix(c.Text, "\n") {
		c.Text += x.doc.eol
	}
	if from > 0 && from == x.count() && !strings.HasSuffix(x.textOf(from-1, from), "\n") {
		c.Text = x.doc.eol + c.Text
	}
	return c
}

// toggleMerge shows a file with conflicts between its two sides, or ends that.
func (e *Editor) toggleMerge() error {
	if c := e.view.compared; c != nil {
		e.endCompare(c)
		if c.merge {
			return nil
		}
	}
	return e.startMerge()
}

func (e *Editor) startMerge() error {
	v, d, messages := e.view, e.view.doc, e.messages
	list, t, path := d.Conflicts(), d.text, d.path
	if path == "" && len(list) == 0 {
		return errNoConflicts
	}
	worker.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		m := toMerge{view: v, doc: d}
		var f *git.File
		if path != "" {
			f, _ = git.Read(ctx, path, nil) // the text can do without
		}
		switch {
		case f != nil && f.Conflict && f.OneSided():
			m.choose = f
		case f != nil && f.Conflict:
			u, err := unmerged(ctx, f)
			if m.err = err; err != nil {
				break
			}
			if strings.Contains(u.Ours+u.Theirs, "\x00") {
				m.choose = f
				break
			}
			ours, theirs := sideNames(diff.Conflicts(t.String(), u), f.Repo.Branch(ctx), f.Repo.Doing())
			m.ours, m.theirs, m.unmerged = fixedDocument(ours, path, u.Ours), fixedDocument(theirs, path, u.Theirs), &u
		case len(list) > 0: // git does not know of them, or not any more
			lines := diff.Lines(t.String())
			ours, theirs := sideNames(list, "", "")
			m.ours = fixedDocument(ours, path, sideOf(lines, list, false))
			m.theirs = fixedDocument(theirs, path, sideOf(lines, list, true))
		default:
			m.err = errNoConflicts
		}
		messages <- m
	})
	return nil
}

// sideOf returns the text with one side taken everywhere.
func sideOf(lines []string, list []diff.Conflict, theirs bool) string {
	var sb strings.Builder
	at := 0
	add := func(from, to int) { sb.WriteString(strings.Join(lines[from:to], "")) }
	for _, c := range list {
		add(at, c.Start)
		if theirs {
			add(c.Mid+1, c.End)
		} else {
			add(c.Start+1, c.Base)
		}
		at = c.End + 1
	}
	add(at, len(lines))
	return sb.String()
}

// sideNames returns titles for the sides, with the names that the marks have.
func sideNames(list []diff.Conflict, branch, doing string) (ours, theirs string) {
	ours, theirs = "ours", "theirs"
	if len(list) == 0 {
		return ours, theirs
	}
	name := list[0].Ours
	if name == "HEAD" {
		name = cmp.Or(branch, name)
	}
	if doing == "rebase" {
		// What is picked then are the user's own commits, which git calls theirs.
		return "ours (rebasing onto)", "theirs (your commit): " + list[0].Theirs
	}
	if name != "" {
		ours += ": " + name
	}
	if list[0].Theirs != "" {
		theirs += ": " + list[0].Theirs
	}
	return ours, theirs
}

// toMerge is what was asked of git to show a merge.
type toMerge struct {
	view         *View
	doc          *Document
	ours, theirs *Document
	unmerged     *diff.Unmerged // if git was asked
	choose       *git.File      // if there is nothing to merge by line
	alone        bool
	err          error
}

func (m toMerge) apply(e *Editor) {
	switch {
	case m.err != nil:
		e.fail(m.err)
		return
	case e.view != m.view || e.view.doc != m.doc || e.view.compared != nil || e.mode == Insert || e.picker != nil || e.prompt != nil:
		return // the user has gone on
	case m.choose != nil:
		e.pickSide(m.choose)
		return
	}
	if m.unmerged != nil {
		m.doc.tellConflicts(*m.unmerged)
	}
	if need := 3*minMergeWidth + 2; e.roomForThree() < minMergeWidth {
		e.say("the window is too narrow for ours and theirs beside it, which takes %d columns", need)
		return
	}
	if err := e.compareAll([]*Document{m.ours, m.doc, m.theirs}, 1, true); err != nil {
		e.fail(err)
		return
	}
	e.view.compared.alone = m.alone
	e.settle()
	if n := len(m.doc.Conflicts()); n > 0 {
		e.say("%s: space g o takes ours, space g t theirs, space g a both", countedConflicts(n))
	}
}

// roomForThree returns how wide each column would be, with those that share the space.
func (e *Editor) roomForThree() int {
	v := e.view
	p, _ := e.splits.parent(v)
	if p == nil || !p.beside {
		return (v.W - 2) / 3
	}
	views := p.views()
	from, to := v.X, v.X+v.W
	for _, x := range views {
		from, to = min(from, x.X), max(to, x.X+x.W)
	}
	n := len(p.nodes) + 2
	return (to - from - (n - 1)) / n
}

// pickSide asks which side to take of a file that cannot be merged by line.
func (e *Editor) pickSide(f *git.File) {
	noOurs, noTheirs := f.Deleted()
	title, take := "Not text", func(gone bool) string {
		if gone {
			return "delete the file"
		}
		return "keep the file as it is there"
	}
	switch {
	case noOurs && noTheirs:
		title = "Both sides deleted it"
	case noOurs:
		title = "Ours deleted it"
	case noTheirs:
		title = "Theirs deleted it"
	}
	p := &Picker{
		Title:   title + ": " + f.Path,
		items:   []string{"Take ours", "Take theirs", "Leave it"},
		details: []string{take(noOurs), take(noTheirs), "decide later"},
	}
	p.accept = func(item int, _ openAs) error {
		if item == 2 {
			return nil
		}
		for _, d := range e.docs {
			if d.git.file != nil && d.git.file.Name() == f.Name() && d.Modified() {
				return fmt.Errorf("%s is not written", d.Name())
			}
		}
		e.gitDoFiles(func(ctx context.Context) (string, error) {
			if err := f.SolveWith(ctx, item == 1); err != nil {
				return "", err
			}
			return f.Path + " staged" + nextSolved(ctx, f.Repo), nil
		})
		return nil
	}
	e.openPicker(p)
	p.filter(false)
	e.settlePicker()
}

// nextSolved says how to go on after a file is staged, if no other has conflicts.
func nextSolved(ctx context.Context, r *git.Repo) string {
	if left, err := r.Conflicted(ctx); err != nil || left {
		return ""
	}
	switch doing := r.Doing(); doing {
	case "":
		return ", no conflicts left"
	case "merge":
		return ", no conflicts left: space g c commits the merge"
	default:
		return fmt.Sprintf(", no conflicts left: :git! %s --continue goes on", doing)
	}
}

// inBlocks reports whether some lines of the file are in one of the conflicts.
func inBlocks(list []diff.Conflict, h diff.Hunk) bool {
	return slices.ContainsFunc(list, func(c diff.Conflict) bool { return h.B <= c.End && h.BEnd > c.Start })
}

// Merge is a file with conflicts that git wants to have solved, and its two sides.
type Merge struct {
	file string
	git  diff.Unmerged
}

// FindMerge looks whether there is something to merge in files. What both sides came from
// is not needed, as the file has what git made of it.
func FindMerge(ours, theirs, file string) (*Merge, error) {
	// Anchor the target before :cd can move us. Abs and Join would collapse
	// link/.. before following the link, which can name a different file.
	if !filepath.IsAbs(file) {
		dir, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		file = dir + string(filepath.Separator) + file
	}
	file, err := filepath.EvalSymlinks(file)
	if err != nil {
		return nil, err
	}
	m := &Merge{file: file}
	for _, x := range []struct {
		path string
		out  *string
	}{{ours, &m.git.Ours}, {theirs, &m.git.Theirs}, {file, new(string)}} {
		data, err := os.ReadFile(x.path)
		if err != nil {
			return nil, err
		}
		s, _ := charset.Decode(string(data))
		if strings.Contains(s, "\x00") {
			return nil, fmt.Errorf("%s: %w", file, errBinary)
		}
		*x.out = s
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
	defer cancel()
	if f, err := git.At(ctx, file); err == nil {
		m.git.Size = f.MarkSize(ctx)
	}
	return m, nil
}

// Solved returns an error if the file still has conflicts as it is written.
func (m *Merge) Solved() error {
	data, err := os.ReadFile(m.file)
	if err != nil {
		return err
	}
	if s, _ := charset.Decode(string(data)); diff.Marked(s, m.git) {
		return errors.New("there still are conflicts in " + m.file)
	}
	return nil
}

// ShowMerge shows a file with conflicts between its sides, and nothing else: to close it
// is to leave.
func (e *Editor) ShowMerge(m *Merge) error {
	if err := e.Open(m.file); err != nil {
		return err
	}
	d := e.view.doc
	e.toSolve = d
	d.tellConflicts(m.git)
	list := d.Conflicts()
	if len(list) > 0 {
		e.setSelection(e.view, edit.Select(0, edit.Point(d.text.LineStart(list[0].Start))))
	}
	messages, show := e.messages, toMerge{view: e.view, doc: d, alone: true}
	dir, path := e.gitDir(), d.path
	worker.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		branch, doing := "", ""
		if r, _, err := git.Find(ctx, dir); err == nil {
			branch, doing = r.Branch(ctx), r.Doing()
		}
		ours, theirs := sideNames(list, branch, doing)
		show.ours, show.theirs = fixedDocument(ours, path, m.git.Ours), fixedDocument(theirs, path, m.git.Theirs)
		messages <- show
	})
	return nil
}

// ShowConflicts lists the files with conflicts, before all else that has changed.
func (e *Editor) ShowConflicts() { e.pickChange() }
