package editor

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/worker"
)

const (
	// gitDelay is how long nothing is to be typed before a text is compared again.
	// Until then what was found moves along with it.
	gitDelay = 100 * time.Millisecond
	// gitLimit is how long git can take for something.
	gitLimit = 30 * time.Second
	// gitWatch is how often to look whether something else has used git. The terminal
	// says when the user comes back to it, but not each one does.
	gitWatch = 2 * time.Second
	// gitSum is how often to look what has changed in all of a repository.
	gitSum = 10 * time.Second
)

// GitKind is what is different about some lines.
type GitKind int

const (
	GitAdded GitKind = iota + 1
	GitChanged
	GitDeleted
)

// GitChange is some lines that are not as git has them. For lines that were deleted it
// is the line before, or the first one.
type GitChange struct {
	From, To int // offsets, from the start of a line to the end of one
	Kind     GitKind
	// Staged is set for what the next commit will have.
	Staged bool
}

// gitState is what git has of a document, and how that differs from it. Both are found
// out on another goroutine.
type gitState struct {
	path   string // that git was asked about
	file   *git.File
	branch string
	err    error // why there is nothing

	changes []GitChange
	version int // of the text that they are of
	stale   bool
	busy    bool
	reading bool           // whether git is asked too, and not only compared with again
	since   edit.ChangeSet // what has changed since it got busy
	waits   bool           // until nothing has changed for a while
	due     bool           // it has waited
}

func (g *gitState) change(c edit.ChangeSet) {
	if g.busy {
		g.since = g.since.Compose(c)
	}
	g.changes = movedChanges(g.changes, c)
}

func movedChanges(list []GitChange, c edit.ChangeSet) []GitChange {
	var out []GitChange
	for _, x := range list {
		from, to := c.MapPos(x.From, edit.After), c.MapPos(x.To, edit.Before)
		if from < to || x.From == x.To {
			x.From, x.To = from, max(from, to)
			out = append(out, x)
		}
	}
	return out
}

// Branch returns the branch of the repository that the document is in, or "".
func (d *Document) Branch() string { return d.git.branch }

// GitChange returns what is different in some lines, from the first to the last. What
// is not staged counts for more.
func (d *Document) GitChange(first, last int) (GitChange, bool) {
	if len(d.git.changes) == 0 {
		return GitChange{}, false
	}
	from, to := d.text.LineStart(first), d.text.LineEnd(last)
	var found GitChange
	for _, x := range d.git.changes {
		if x.From <= to && x.To >= from && (found.Kind == 0 || found.Staged && !x.Staged) {
			found = x
		}
	}
	return found, found.Kind != 0
}

// keepGit finds out what git has of the documents in view, if that is not known or not
// true any more.
func (e *Editor) keepGit() {
	if !e.options.Git {
		return
	}
	for _, v := range e.views {
		d := v.doc
		g := &d.git
		if d.path == "" || g.busy || d.hex != nil {
			continue
		}
		switch {
		case g.path != d.path || g.stale:
			e.compareGit(d, true)
		case g.file == nil || g.version == d.version:
		case g.due:
			e.compareGit(d, false)
		case !g.waits:
			g.waits = true
			edits, messages := e.edits, e.messages
			time.AfterFunc(gitDelay, func() { messages <- gitDue{d, edits} })
		}
	}
}

type gitDue struct {
	d     *Document
	edits int
}

func (m gitDue) apply(e *Editor) {
	m.d.git.waits = false
	m.d.git.due = e.edits == m.edits // or it waits again
	e.keepGit()
}

// compareGit compares a document with what git has, which is read before if need be.
func (e *Editor) compareGit(d *Document, read bool) {
	g := &d.git
	if g.path != d.path {
		*g = gitState{path: d.path}
	}
	g.busy, g.stale, g.due, g.since = true, false, false, unchanged(d.text.Len())
	g.reading = read
	m := gitCompared{d: d, path: d.path, version: d.version, file: g.file, branch: g.branch}
	t, messages := d.text, e.messages
	worker.Go(func() {
		if read {
			ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
			defer cancel()
			was := m.file
			if m.file, m.err = git.Read(ctx, m.path, was); m.err != nil {
				m.file = nil
			}
			m.branch = ""
			if m.file != nil {
				m.branch = m.file.Repo.Branch(ctx)
			}
			if m.file != nil && m.file.Conflict {
				u, _ := unmerged(ctx, m.file) // of a side that cannot be read there is no text
				m.unmerged = &u
			}
		}
		if m.file != nil {
			m.changes = gitChanges(m.file, t)
		}
		messages <- m
	})
}

type gitCompared struct {
	d       *Document
	path    string
	version int
	file    *git.File
	branch  string
	err     error
	changes []GitChange
	// unmerged is what git says of a file with conflicts, if it was asked.
	unmerged *diff.Unmerged
}

func (m gitCompared) apply(e *Editor) {
	g := &m.d.git
	if g.path != m.path || !g.busy {
		return
	}
	g.busy, g.reading = false, false
	g.file, g.branch, g.err, g.version = m.file, m.branch, m.err, m.version
	g.changes = movedChanges(m.changes, g.since)
	if m.unmerged != nil {
		m.d.tellConflicts(*m.unmerged)
		e.layout() // the sides beside it can go elsewhere now
	}
	if m.file != nil {
		e.watchGit(m.file.Repo)
	}
	e.keepGit()
}

// gitTexts are the lines of a file as the last commit has it, as the index has it, and
// as it is.
type gitTexts struct{ head, index, now []string }

// textFor returns a text as git compares it with what it has of the file: with the line ends of
// that if others are no change to it, or else every line would be one.
func textFor(f *git.File, t text.Rope) string {
	if s := t.String(); !f.Loose {
		return s
	} else {
		return withEndsOf(s, f.Index.Text)
	}
}

// gitTextsOf returns them, or false if git has nothing to compare with.
func gitTextsOf(f *git.File, t text.Rope) (gitTexts, bool) {
	if !f.Index.Exists() && !f.Conflict {
		return gitTexts{}, false // it is not tracked
	}
	if f.Refused != nil {
		return gitTexts{}, false // every line would be another one
	}
	now := textFor(f, t)
	index := f.Index.Text
	if f.Conflict {
		index = f.Head.Text // the index has several
	}
	for _, s := range []string{f.Head.Text, index, now} {
		if strings.Contains(s, "\x00") {
			return gitTexts{}, false
		}
	}
	return gitTexts{diff.Lines(f.Head.Text), diff.Lines(index), diff.Lines(now)}, true
}

// gitChanges returns how a text differs from what git has, in the order it is there.
func gitChanges(f *git.File, t text.Rope) []GitChange {
	x, ok := gitTextsOf(f, t)
	if !ok {
		return nil
	}
	open := diff.Hunks(x.index, x.now)
	var out []GitChange
	for _, h := range open {
		out = append(out, changeAt(t, h, h.B, h.BEnd, false))
	}
	for _, h := range stagedHunks(x, open) {
		out = append(out, changeAt(t, h.Hunk, h.first, h.end, true))
	}
	slices.SortStableFunc(out, func(a, b GitChange) int { return cmp.Compare(a.From, b.From) })
	return out
}

// lineAfter returns where a line is after the hunks. One that they replace is at the
// start of what it became, or at the end of it.
func lineAfter(hunks []diff.Hunk, line int, end bool) int {
	by := 0
	for _, h := range hunks {
		if line < h.A || line == h.A && end {
			break
		}
		if line < h.AEnd {
			if end {
				return h.BEnd
			}
			return h.B
		}
		by = h.BEnd - h.AEnd
	}
	return line + by
}

// changeAt returns the change for a hunk whose new lines are from first to last in the
// text, the latter not included.
func changeAt(t text.Rope, h diff.Hunk, first, last int, staged bool) GitChange {
	c := GitChange{Kind: GitChanged, Staged: staged}
	first = min(first, t.Lines())
	switch {
	case first >= last:
		line := max(min(first, lastLine(t)+1)-1, 0)
		c.Kind, c.From = GitDeleted, t.LineStart(line)
		c.To = c.From
		return c
	case h.A == h.AEnd:
		c.Kind = GitAdded
	}
	c.From, c.To = t.LineStart(first), t.LineEnd(min(last, t.Lines())-1)
	return c
}

// hunkLines returns the lines of the text that show a hunk, the first and the last.
func hunkLines(first, end int) (int, int) {
	if first < end {
		return first, end - 1
	}
	return max(first-1, 0), max(first-1, 0)
}

// gitFile returns what git has of the document in view, or an error that says why there
// is nothing.
func (e *Editor) gitFile() (*git.File, error) {
	g := &e.view.doc.git
	switch {
	case e.view.doc.path == "":
		return nil, errNoFile
	case g.err != nil:
		return nil, g.err
	case g.file == nil || g.path != e.view.doc.path:
		return nil, errors.New("git was not asked yet about this file")
	}
	return g.file, nil
}

// gitPath returns the path of the document, for what asks git about it afresh. It returns
// an error if there is no use in that.
func (e *Editor) gitPath() (string, error) {
	d := e.view.doc
	if d.path != "" && d.git.path == d.path && d.git.err != nil {
		return "", d.git.err
	}
	if d.path == "" {
		return "", errNoFile
	}
	return d.path, nil
}

var errNoFile = errors.New("this has no file yet")

// gotoHunk goes to the start of the next lines that differ from what git has, or of
// those before.
func (e *Editor) gotoHunk(back bool) {
	if e.view.compared != nil {
		e.gotoDifference(back)
		return
	}
	if _, err := e.gitFile(); err != nil {
		e.fail(err)
		return
	}
	v := e.view
	t := v.doc.text
	var starts []int
	for _, c := range v.doc.git.changes {
		starts = append(starts, t.Line(c.From))
	}
	e.gotoStart(starts, back, "change")
}

// gotoStart goes to the next of some lines, or the one before.
func (e *Editor) gotoStart(starts []int, back bool, what string) {
	v := e.view
	t := v.doc.text
	line := t.Line(e.cursor(v))
	starts = slices.DeleteFunc(starts, func(at int) bool { return back && at >= line || !back && at <= line })
	slices.Sort(starts)
	starts = slices.Compact(starts)
	if len(starts) == 0 {
		e.say("there is no other %s", what)
		return
	}
	i := min(e.times(), len(starts)) - 1
	if back {
		i = len(starts) - 1 - i
	}
	at := t.LineStart(starts[i])
	at += len(leadingSpace(t, at, t.LineEnd(starts[i])))
	if v.doc.hex != nil {
		at = v.firstByte(starts[i])
	}
	e.jump(func() { e.setSelection(v, edit.Select(0, e.moveTo(t, v.sel.Primary(), at))) })
}

// resetHunks puts the selected hunks back to what they are in the index, as a change
// that can be undone. If git is changing that, it is for when it has.
func (e *Editor) resetHunks() error {
	d, spans := e.view.doc, e.selectedSpans()
	g := &d.git
	if d.path != "" && g.path == d.path && (g.stale || g.reading || e.gitChanging()) {
		before, version, path, messages := e.gitLast, d.version, d.path, e.messages
		worker.Go(func() {
			if before != nil {
				<-before
			}
			ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
			defer cancel()
			f, err := git.Read(ctx, path, nil)
			messages <- toReset{d, version, f, spans, err}
		})
		return nil
	}
	f, err := e.gitFile()
	if err != nil {
		return err
	}
	return e.resetTo(f, spans)
}

// gitChanging reports whether git is busy with what gitDo was given.
func (e *Editor) gitChanging() bool {
	if e.gitGiven > 0 {
		return true // or what it did is not known here yet
	}
	if e.gitLast == nil {
		return false
	}
	select {
	case <-e.gitLast:
		return false
	default:
		return true
	}
}

// toReset is what the index has by the time that hunks can be put back to it.
type toReset struct {
	doc     *Document
	version int
	file    *git.File
	spans   lineSpans
	err     error
}

func (m toReset) apply(e *Editor) {
	switch {
	case m.err != nil:
		e.fail(m.err)
	case e.view.doc != m.doc || m.doc.version != m.version:
		e.fail(errMeanwhile)
	default:
		e.fail(e.resetTo(m.file, m.spans))
		e.settle()
	}
}

func (e *Editor) resetTo(f *git.File, spans lineSpans) error {
	if f.Refused != nil {
		return f.Refused
	}
	d := e.view.doc
	x, ok := gitTextsOf(f, d.text)
	if !ok {
		return errors.New("git has nothing to compare this file with")
	}
	var changes []edit.Change
	for _, h := range diff.Hunks(x.index, x.now) {
		if spans.touch(hunkLines(h.B, h.BEnd)) {
			was := strings.Join(x.index[h.A:h.AEnd], "")
			if f.Loose {
				was = d.withEnds(was)
			}
			changes = append(changes, edit.Change{From: lineOffset(d.text, h.B), To: lineOffset(d.text, h.BEnd), Text: was})
		}
	}
	if len(changes) == 0 {
		return errNoHunk
	}
	e.changeLines(changes)
	e.mode = Normal
	return nil
}

var errNoHunk = errors.New("there is no change here that is not staged")

// lineOffset returns where a line starts, counted as the diff has them: there is none
// after the last line end.
func lineOffset(t text.Rope, line int) int { return t.LineStart(min(line, t.Lines())) }

// outdateGit has git asked again about the documents of a repository, or about all of
// them if it is "".
func (e *Editor) outdateGit(root string) {
	e.outdateFiles(root)
	e.outdateExplorer()
	if e.gitWatcher != nil {
		e.gitWatcher.ask(root)
	}
}

func (e *Editor) outdateFiles(root string) {
	for _, d := range e.docs {
		if root == "" || d.git.file != nil && d.git.file.Repo.Root == root {
			d.git.stale = true
		}
	}
	e.keepGit()
}

// BranchState returns how the files of the repository that a document is in differ from
// the last commit. ok is false if that is not known yet.
func (e *Editor) BranchState(d *Document) (s git.Summary, ok bool) {
	if d.git.file == nil {
		return s, false
	}
	s, ok = e.branches[d.git.file.Repo.Root]
	return s, ok
}

// Focus is to be called when the user comes back to the terminal. What was done
// elsewhere meanwhile can have changed the files, and what git has.
func (e *Editor) Focus() {
	e.outdateGit("")
	if e.fileWatcher != nil {
		e.fileWatcher.ask()
	}
}

// gitWatcher looks for changes that something else makes to repositories.
type gitWatcher struct {
	mu    sync.Mutex
	repos map[string]*watchedRepo // by root
	wake  chan struct{}
}

type watchedRepo struct {
	repo  *git.Repo
	stamp string

	summary git.Summary
	known   bool
	asked   bool      // for the summary, by something that can have changed it
	busy    bool      // with finding it out
	next    time.Time // when to do so without being asked
}

func (e *Editor) watchGit(r *git.Repo) {
	if e.gitWatcher == nil {
		e.gitWatcher = &gitWatcher{repos: map[string]*watchedRepo{}, wake: make(chan struct{}, 1)}
		worker.Go(func() { e.gitWatcher.run(e.messages) })
	}
	w := e.gitWatcher
	w.mu.Lock()
	_, ok := w.repos[r.Root]
	if !ok {
		w.repos[r.Root] = &watchedRepo{repo: r} // the first look finds it changed, as it can have
	}
	w.mu.Unlock()
	if !ok {
		w.ask(r.Root)
	}
}

// forgetGit stops looking at repositories that no open document is in.
func (e *Editor) forgetGit() {
	if e.gitWatcher == nil {
		return
	}
	used := map[string]bool{}
	for _, d := range e.docs {
		if f := d.git.file; f != nil {
			used[f.Repo.Root] = true
		}
	}
	unused := func(root string) bool { return !used[root] }
	w := e.gitWatcher
	w.mu.Lock()
	maps.DeleteFunc(w.repos, func(root string, _ *watchedRepo) bool { return unused(root) })
	w.mu.Unlock()
	maps.DeleteFunc(e.branches, func(root string, _ git.Summary) bool { return unused(root) })
}

// ask has the summary of a repository found out anew, or that of all if root is "".
func (w *gitWatcher) ask(root string) {
	w.mu.Lock()
	for at, r := range w.repos {
		r.asked = r.asked || root == "" || root == at
	}
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default: // it is awake already
	}
}

func (w *gitWatcher) run(messages chan<- Message) {
	look := time.NewTicker(gitWatch)
	for {
		stamps := false
		select {
		case <-look.C:
			stamps = true
		case <-w.wake:
		}
		w.mu.Lock()
		repos := maps.Clone(w.repos)
		w.mu.Unlock()
		for root, r := range repos {
			changed := false
			if stamps {
				stamp := r.repo.Stamp() // not while others wait, as a disk can be slow
				if changed = stamp != r.stamp; changed {
					r.stamp = stamp // nothing else has a use for it
					messages <- gitOutdated{root}
				}
			}
			w.mu.Lock()
			start := !r.busy && (changed || r.asked || time.Now().After(r.next))
			if start {
				r.busy, r.asked = true, false
			} else {
				r.asked = r.asked || changed
			}
			w.mu.Unlock()
			if start {
				worker.Go(func() { w.sum(root, r, messages) })
			}
		}
	}
}

// sum finds out the summary of a repository, and tells if it is another.
func (w *gitWatcher) sum(root string, r *watchedRepo, messages chan<- Message) {
	ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
	defer cancel()
	began := time.Now()
	s, err := r.repo.Summary(ctx)
	w.mu.Lock()
	// What takes long is not done often, or it would do little else.
	r.next = time.Now().Add(max(gitSum, 20*time.Since(began)))
	news := err == nil && (!r.known || s != r.summary)
	if news {
		r.known, r.summary = true, s
	}
	r.busy = false
	again := r.asked
	w.mu.Unlock()
	if news {
		messages <- gitSummed{root, s}
	}
	if again {
		w.ask(root)
	}
}

type gitOutdated struct{ root string }

func (m gitOutdated) apply(e *Editor) { e.outdateFiles(m.root) }

type gitSummed struct {
	root    string
	summary git.Summary
}

func (m gitSummed) apply(e *Editor) {
	if e.branches == nil {
		e.branches = map[string]git.Summary{}
	}
	e.branches[m.root] = m.summary
	e.forgetGit() // it can be of one that was left while git was at it
}
