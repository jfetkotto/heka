package editor

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/worker"
)

// maxCompared is how many files to look into for what has changed in them. With more
// than that nobody goes through the parts one by one, and each has git run twice.
const maxCompared = 300

// gitRow is something that has changed since the last commit: some lines of a file, or
// all of it.
type gitRow struct {
	file *git.File
	path string    // on disk, by the way that the user went there
	text text.Rope // as it was compared
	// unwritten is set if that is only in the editor.
	unwritten bool
	staged    bool
	hunk      *diff.Hunk // or nil if it is all of the file
	what      string     // what has become of it then
	mode      string     // what the index is to take if it is only about that
	line      int        // where that is in the text
	lines     []DiffLine
	choose    bool // whether a side can only be taken as a whole
}

// key tells a row from the others in its half of the list, also after another one has
// moved to the other half.
func (r *gitRow) key() string {
	at := -1
	if r.hunk != nil {
		at = r.hunk.B // which is in the text, and that stays
		if r.staged {
			at = r.hunk.A // and this is in the last commit
		}
	} else if r.mode != "" {
		at = -2
	}
	return fmt.Sprint(r.staged, " ", at, " ", r.file.Path)
}

func (r *gitRow) label() string {
	if r.hunk == nil {
		return r.file.Path
	}
	return fmt.Sprintf("%s:%d", r.file.Path, r.line+1)
}

func (r *gitRow) detail() string {
	s := r.what
	if r.hunk != nil {
		s = fmt.Sprintf("+%d -%d", r.hunk.BEnd-r.hunk.B, r.hunk.AEnd-r.hunk.A)
	}
	if r.staged {
		return "staged  " + s
	}
	return s
}

// changesView is the list of what has changed in a repository.
type changesView struct {
	dir    string
	picker *Picker
	run    int // of listChanges: an answer to another one is out of date
	rows   []*gitRow
	// want are the keys of rows to choose when the list comes, the best first.
	want []string
	// queued are keys that were typed before the list was there that they are for.
	queued []term.KeyEvent
}

// pickChange shows what has changed since the last commit, to stage it and to commit.
func (e *Editor) pickChange() {
	c := &changesView{dir: e.gitDir()}
	p := &Picker{Title: "Changes (alt-s: stage, alt-u: unstage, alt-c: commit)", loading: true, changes: c, again: e.pickChange}
	c.picker = p
	p.diff = func(item int) []DiffLine { return c.rows[item].lines }
	width := e.tabWidths()
	p.tabs = func(item int) int { return width(c.rows[item].path) }
	p.accept = func(item int, as openAs) error {
		r := c.rows[item]
		if r.choose {
			e.pickSide(r.file)
			return nil
		}
		return e.splitAnd(as, func() error {
			if _, err := os.Stat(r.path); err != nil {
				return errors.New(r.file.Path + " is not there any more")
			}
			var err error
			e.jump(func() { err = e.goTo(&place{path: r.path, line: r.line}) })
			if err == nil && r.file.Conflict && as == openHere {
				e.layout() // which ends what was compared before
				err = e.startMerge()
			}
			return err
		})
	}
	e.openPicker(p)
	e.listChanges(c)
}

// listChanges finds out anew what there is for the list.
func (e *Editor) listChanges(c *changesView) {
	p := c.picker
	p.stop()
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.loading = cancel, true
	c.run++
	open := map[string]text.Rope{}
	for _, d := range e.docs {
		if d.path == "" || !d.Modified() {
			continue // it is what is on disk
		}
		path := d.path
		if real, err := filepath.EvalSymlinks(path); err == nil {
			path = real
		}
		open[path] = d.fileText()
	}
	send, dir, run := e.sender(ctx), c.dir, c.run
	worker.Go(func() {
		limited, cancel := context.WithTimeout(ctx, gitLimit) // of which there is still to be said that it was reached
		defer cancel()
		rows, err := changesIn(limited, dir, open)
		send(changesListed{c, run, rows, err})
	})
}

// changesIn returns all that has changed in a repository: files with conflicts first, and
// then what is staged. open has
// the texts of the documents that are not written, which count for more than their files.
func changesIn(ctx context.Context, dir string, open map[string]text.Rope) ([]*gitRow, error) {
	repo, prefix, err := git.Find(ctx, dir)
	if err != nil {
		return nil, err
	}
	root := repo.RootFrom(dir, prefix)
	files, err := repo.Status(ctx)
	if err != nil {
		return nil, err
	}
	listed := func(path string) bool {
		return slices.ContainsFunc(files, func(f *git.File) bool { return f.Name() == path })
	}
	// One that is not written is the same on disk, so git says nothing of it.
	for _, path := range slices.Collect(maps.Keys(open)) {
		if listed(path) || !strings.HasPrefix(path, repo.Root+string(os.PathSeparator)) {
			continue
		}
		if f, err := git.Read(ctx, path, nil); err == nil && f.Repo.Root == repo.Root && f.Index.Exists() {
			open[f.Name()] = open[path] // which can be another name of it
			if !listed(f.Name()) {
				files = append(files, f)
			}
		}
	}
	slices.SortFunc(files, func(a, b *git.File) int { return strings.Compare(a.Path, b.Path) })

	found := make([][]*gitRow, len(files))
	var wait sync.WaitGroup
	free := make(chan struct{}, 8)
	for i, f := range files {
		wait.Go(func() {
			defer worker.Catch()
			free <- struct{}{}
			defer func() { <-free }()
			t, ok := open[f.Name()]
			found[i] = rowsFor(ctx, f, t, ok, len(files) <= maxCompared)
		})
	}
	wait.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var rows []*gitRow
	half := func(r *gitRow) int {
		switch {
		case r.file.Conflict:
			return 0
		case r.staged:
			return 1
		}
		return 2
	}
	for n := range 3 {
		for _, of := range found {
			for _, r := range of {
				if half(r) == n {
					r.path = filepath.Join(root, filepath.FromSlash(r.file.Path))
					rows = append(rows, r)
				}
			}
		}
	}
	return rows, nil
}

// rowsFor returns what has changed in a file.
func rowsFor(ctx context.Context, f *git.File, t text.Rope, open, detail bool) (out []*gitRow) {
	there := open
	if !open {
		if info, err := os.Lstat(f.Name()); err == nil {
			there = true
			if info.Mode().IsRegular() && info.Size() <= maxPreview && detail {
				data, _ := os.ReadFile(f.Name())
				s, _ := charset.Decode(string(data))
				t = text.New(s)
			} else {
				detail = false
			}
		}
	}
	whole := func(staged bool, what string, lines []DiffLine) {
		out = append(out, &gitRow{file: f, text: t, unwritten: open, staged: staged, what: what, lines: lines})
	}
	note := func(s string) []DiffLine { return []DiffLine{{Kind: DiffNote, Text: s}} }
	if f.Conflict {
		r := conflictRow(ctx, f, t, detail || open)
		r.unwritten = open
		return []*gitRow{r}
	}
	// mode is for one that differs, which the lines do not say. to is what the index then has.
	mode := func(staged bool, now, to string) {
		what, about := "now executable", "It can be run, which it could not before."
		if now != "100755" {
			what, about = "no longer executable", "It cannot be run any more."
		}
		whole(staged, what, note(about))
		out[len(out)-1].mode = to
	}
	nothing := note("There is nothing to show of it.")
	if detail = detail && f.Lines(); detail {
		if err := f.Load(ctx); err != nil {
			detail, nothing = false, note(err.Error())
		}
	}
	if detail && there && withEndsOf(t.String(), f.Index.Text) != t.String() {
		f.Loose = f.Repo.Loose(ctx, f.Path) // which is worth to ask only then
	}
	x := gitTexts{diff.Lines(f.Head.Text), diff.Lines(f.Index.Text), diff.Lines(textFor(f, t))}
	detail = detail && !strings.Contains(f.Head.Text+f.Index.Text+t.String(), "\x00")
	all := func(kind DiffKind, lines []string) []DiffLine {
		if !detail {
			return nothing
		}
		return addLines(nil, kind, lines, 0, len(lines))
	}

	switch {
	case f.Head == f.Index: // nothing is staged
	case !f.Head.Exists():
		whole(true, "new", all(DiffAdded, x.index))
	case !f.Index.Exists():
		whole(true, "deleted", all(DiffRemoved, x.head))
	case !detail:
		whole(true, "changed", nothing)
	case f.Head.ID == f.Index.ID:
		mode(true, f.Index.Mode, f.Head.Mode)
	default:
		open := diff.Hunks(x.index, x.now)
		for _, h := range stagedHunks(x, open) {
			first, _ := hunkLines(h.first, h.end)
			out = append(out, &gitRow{file: f, text: t, staged: true, hunk: &h.Hunk, line: first, lines: hunkDiff(x.head, x.index, h.Hunk)})
		}
		if f.Head.Mode != f.Index.Mode {
			mode(true, f.Index.Mode, f.Head.Mode)
		}
	}

	switch {
	case !there && f.Index.Exists():
		whole(false, "deleted", all(DiffRemoved, x.index))
	case there && !f.Index.Exists():
		whole(false, "new", all(DiffAdded, x.now))
	case !there:
	case !detail:
		if f.Head == f.Index {
			whole(false, "changed", nothing)
		}
	default:
		hunks := diff.Hunks(x.index, x.now)
		for _, h := range hunks {
			first, _ := hunkLines(h.B, h.BEnd)
			out = append(out, &gitRow{file: f, text: t, hunk: &h, line: first, lines: hunkDiff(x.index, x.now, h)})
		}
		if f.ModeChanged() {
			mode(false, f.Mode, f.Mode)
		} else if len(hunks) == 0 && f.Head == f.Index && !open {
			whole(false, "changed", note("Its lines are the same, but not what else git keeps of it."))
		}
	}
	return out
}

// conflictRow is what the list has of a file that git could not merge, with what is in
// the conflicts.
func conflictRow(ctx context.Context, f *git.File, t text.Rope, read bool) *gitRow {
	r := &gitRow{file: f, text: t, what: "conflict"}
	note := func(s string) { r.lines = append(r.lines, DiffLine{Kind: DiffNote, Text: s}) }
	s := t.String()
	if r.choose = f.OneSided() || strings.Contains(s, "\x00"); r.choose {
		switch ours, theirs := f.Deleted(); {
		case ours && theirs:
			r.what = "conflict, both deleted it"
		case ours:
			r.what = "conflict, ours deleted it"
		case theirs:
			r.what = "conflict, theirs deleted it"
		default:
			r.what = "conflict, not text"
		}
		note("There are no lines to merge. Return asks which side to take.")
		return r
	}
	u := diff.Unmerged{Size: f.MarkSize(ctx)}
	list := diff.Conflicts(s, u)
	if len(list) == 0 {
		if !read {
			note("It is too large to look into here.")
		} else if !diff.Marked(s, u) {
			r.what = "conflicts solved"
			note("Alt-s stages all of it, which tells git that it is solved.")
		} else {
			note("There still are marks of conflicts in it, but none is whole.")
		}
		return r
	}
	r.what, r.line = countedConflicts(len(list)), list[0].Start
	note("Return goes to the first. Once they are solved, alt-s stages all of it.")
	lines := diff.Lines(s)
	for _, c := range list {
		note("")
		r.lines = addLines(r.lines, DiffSame, lines, c.Start, c.End+1)
	}
	return r
}

func hunkDiff(a, b []string, h diff.Hunk) []DiffLine {
	out := addLines(nil, DiffSame, a, max(h.A-diffContext, 0), h.A)
	out = addLines(out, DiffRemoved, a, h.A, h.AEnd)
	out = addLines(out, DiffAdded, b, h.B, h.BEnd)
	return addLines(out, DiffSame, a, h.AEnd, min(h.AEnd+diffContext, len(a)))
}

func addLines(out []DiffLine, kind DiffKind, lines []string, from, to int) []DiffLine {
	for n := from; n < to && len(out) < maxDiff; n++ {
		out = append(out, DiffLine{kind, n, strings.TrimRight(lines[n], "\r\n")})
	}
	return out
}

type changesListed struct {
	c    *changesView
	run  int
	rows []*gitRow
	err  error
}

func (m changesListed) apply(e *Editor) {
	c := m.c
	p := c.picker
	if e.picker != p || c.run != m.run {
		return
	}
	p.stop()
	p.loading = false
	if m.err == nil && len(m.rows) == 0 && p.prompt.line == "" {
		e.closePicker()
		e.miss("nothing has changed since the last commit")
		return
	}
	if m.err != nil {
		e.closePicker()
		e.fail(m.err)
		return
	}
	c.rows = m.rows
	p.items, p.details = nil, nil
	at := map[string]int{}
	for i, r := range c.rows {
		p.items, p.details = append(p.items, r.label()), append(p.details, r.detail())
		at[r.key()] = i
	}
	p.chosen = 0
	p.filter(false)
	for _, key := range c.want {
		i, ok := at[key]
		if k := slices.Index(p.matches, i); ok && k >= 0 {
			p.chosen = k
			break
		}
	}
	p.follow()
	c.want = nil
	keys := c.queued
	c.queued = nil
	for _, k := range keys {
		e.pickerKey(k)
	}
	e.settlePicker()
}

// changesKey does what a key does that only the list of changes has. It returns false
// for others.
func (e *Editor) changesKey(k term.KeyEvent) bool {
	p := e.picker
	c := p.changes
	if c == nil {
		return false
	}
	key := k.String()
	if key == "A-c" {
		e.closePicker()
		e.draftCommit(c.dir, true)
		return true
	}
	if !slices.Contains([]string{"A-s", "A-u", "A-S", "A-U"}, key) {
		return false
	}
	if p.loading {
		c.queued = append(c.queued, k) // it is about what is chosen by then
		return true
	}
	i, ok := p.item()
	if !ok {
		return true
	}
	r, unstage := c.rows[i], key == "A-u" || key == "A-U"
	switch {
	case r.staged && !unstage:
		e.say("this is staged already")
		return true
	case !r.staged && unstage:
		e.say("this is not staged")
		return true
	}
	// Those that follow are likely what is to be staged next, and then those before.
	for _, m := range slices.Concat(p.matches[p.chosen+1:], reversed(p.matches[:p.chosen])) {
		if c.rows[m].staged == r.staged {
			c.want = append(c.want, c.rows[m].key())
		}
	}
	p.loading = true
	whole := key == "A-S" || key == "A-U"
	e.gitDo(func(ctx context.Context) (string, error) { return r.move(ctx, whole) })
	return true
}

func reversed(s []int) []int {
	s = slices.Clone(s)
	slices.Reverse(s)
	return s
}

var errMoved = errors.New("this has changed meanwhile: look again")

// move stages what a row is about, or unstages it if it is staged.
func (r *gitRow) move(ctx context.Context, whole bool) (string, error) {
	f := r.file
	if !whole && (r.hunk != nil || r.mode != "") {
		now, err := git.Read(ctx, f.Name(), nil)
		switch {
		case err != nil:
			return "", err
		case r.mode == "":
		case !now.Index.Exists():
			return "", errMoved
		case r.staged:
			return "the mode of " + f.Path + " unstaged", now.StageMode(ctx, r.mode)
		default:
			return "the mode of " + f.Path + " staged", now.StageMode(ctx, r.mode)
		}
		if now.Index.ID != f.Index.ID || now.Head.ID != f.Head.ID {
			return "", errMoved
		}
		this := func(h diff.Hunk, _, _ int) bool { return h == *r.hunk }
		if r.staged {
			return unstageSome(ctx, now, r.text, this)
		}
		return stageSome(ctx, now, r.text, this)
	}
	if r.staged {
		return f.Path + " unstaged", f.Reset(ctx)
	}
	if f.Conflict {
		if r.choose {
			return "", errors.New("return asks which side to take of " + f.Path)
		}
		s := r.text.String()
		if !r.unwritten {
			data, _ := os.ReadFile(f.Name())
			s, _ = charset.Decode(string(data))
		}
		if stillMarked(ctx, f, s) {
			return "", errors.New("there still are conflicts in " + f.Path)
		}
	}
	// What is staged is what the list shows, also if that is only in the editor.
	switch only := ", but the file itself is not written yet"; {
	case r.unwritten && f.Conflict:
		return f.Path + " staged" + only, f.Solve(ctx, r.text.String())
	case r.unwritten:
		return "all of " + f.Path + " staged" + only, f.StageWhole(ctx, r.text.String())
	case r.hunk != nil || r.mode != "":
		return "all of " + f.Path + " staged", f.StageWhole(ctx, r.text.String())
	}
	if err := f.Add(ctx); err != nil || !f.Conflict {
		return "all of " + f.Path + " staged", err
	}
	return f.Path + " staged" + nextSolved(ctx, f.Repo), nil
}
