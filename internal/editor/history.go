package editor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/worker"
)

// maxMessage is how many lines of a message to show above what a commit did.
const maxMessage = 8

// historyView is the list of the commits that changed a file.
type historyView struct {
	e       *Editor
	picker  *Picker
	history *git.History
	now     text.Rope // what it has
	// own is set to show what each commit did, and not how it differs from another text:
	// that of the commit which is marked, or what the file has now.
	own     bool
	from    int  // the commit that is marked as a, or -1
	wasOwn  bool // what own was before one was marked
	diffs   map[shownCommit][]DiffLine
	reading bool // one of them
}

// shownCommit is an item, and what to show of it: what the commit did itself, or how it
// differs from another one unless from is -1.
type shownCommit struct {
	item, from int
	own        bool
}

// showing returns what to show of an item.
func (h *historyView) showing(item int) shownCommit {
	if h.own {
		return shownCommit{item, -1, true}
	}
	return shownCommit{item, h.from, false}
}

// title says what it shows, and the keys for the rest.
func (h *historyView) title() string {
	what, other, mark := "since commit", "in commit", "mark a"
	if h.from >= 0 {
		what, mark = "from a "+short(h.history.Commits[h.from].ID), "move a"
		if item, ok := h.picker.item(); ok && item == h.from {
			mark = "unmark"
		}
	}
	if h.own {
		what, other = "in commit", what
	}
	merges := ""
	if h.history != nil && slices.ContainsFunc(h.history.Commits, func(c git.Commit) bool { return c.OnlyMerges }) {
		merges = ", alt-m: no merges"
		if h.e.noMerges {
			merges = ", alt-m: merges"
		}
	}
	return "Changes " + what + " (alt-c: " + other + ", alt-a: " + mark + merges + ")"
}

// tree returns how the commits that are listed hang together.
func (h *historyView) tree() git.Tree {
	if h.e.noMerges {
		return h.history.Plain
	}
	return h.history.Full
}

// arrange draws the tree and says what is where in it.
func (h *historyView) arrange() {
	p, t, commits := h.picker, h.tree(), h.history.Commits
	var listed []int
	row := make([]int, len(commits))
	for i, c := range commits {
		row[i] = len(listed)
		if !h.e.noMerges || !c.OnlyMerges {
			listed = append(listed, i)
		}
	}
	parents, here := make([][]int, len(listed)), -1
	for k, i := range listed {
		for _, from := range t.Parents[i] {
			parents[k] = append(parents[k], row[from])
		}
		if i == t.Here {
			here = k
		}
	}
	p.graph = make([]string, len(commits))
	for k, s := range graph(parents, here) {
		p.graph[listed[k]] = s
	}
	now := time.Now()
	p.details = make([]string, len(commits))
	for i, c := range commits {
		var about []string
		if i == t.Here {
			about = append(about, "here")
		}
		about = append(about, named(t.Names[i], c.Branch)...)
		if len(t.Names[i]) == 0 && c.Branch == "" {
			about = append(about, c.Author)
		}
		p.details[i] = strings.Join(append(about, age(now.Sub(c.When))), ", ")
	}
}

// named returns what to call a commit by: branches and tags in brackets, and the one it
// was made on if that is gone.
func named(names []string, gone string) (out []string) {
	const most = 3
	for _, n := range names[:min(len(names), most)] {
		out = append(out, "["+n+"]")
	}
	if len(names) > most {
		out = append(out, fmt.Sprintf("+%d", len(names)-most))
	}
	if gone != "" {
		out = append(out, gone)
	}
	return out
}

// toggleMerges lists those merges that only bring in what others changed, or no longer.
func (h *historyView) toggleMerges() {
	p := h.picker
	item, ok := p.item()
	h.e.noMerges = !h.e.noMerges
	if h.e.noMerges { // what is not listed any more has the text of another
		if ok {
			item = h.history.Commits[item].Same
		}
		if h.from >= 0 {
			h.from = h.history.Commits[h.from].Same
		}
	}
	h.arrange()
	p.filter(false)
	if ok {
		p.chosen = max(slices.Index(p.matches, item), 0)
		p.follow()
	}
}

// historyKey does what a key does that only the history has. It returns false for others.
func (e *Editor) historyKey(key string) bool {
	h := e.picker.commits
	if h == nil {
		return false
	}
	switch key {
	case "A-c":
		h.own = !h.own
	case "A-m":
		if h.history != nil {
			h.toggleMerges()
		}
	case "A-a":
		item, ok := h.picker.item()
		switch {
		case !ok || h.history == nil:
		case item == h.from:
			h.from, h.own = -1, h.wasOwn
		default:
			if h.from < 0 {
				h.wasOwn = h.own
			}
			h.from, h.own = item, false
		}
	default:
		return false
	}
	h.picker.Title = h.title()
	return true
}

// pickHistory shows all commits that changed the file, on any branch, with how the text
// now differs from each. The one that is chosen it shows side by side with that.
func (e *Editor) pickHistory() error {
	path, err := e.gitPath()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &Picker{loading: true, cancel: cancel}
	d := e.view.doc
	now, at := d.text, e.cursor(e.view)
	if d.hex != nil { // commits have no dump to compare to
		at = d.hex.textAt(d, at)
		side, _ := e.synced(d)
		now = side.text
	}
	h := &historyView{e: e, picker: p, now: now, from: -1, diffs: map[shownCommit][]DiffLine{}}
	p.commits, p.Title = h, h.title()
	p.tabs = func(int) int { return d.TabWidth() }
	p.mark = func(item int) string {
		switch h.from {
		case -1:
			return ""
		case item:
			return "a "
		}
		return "  "
	}
	p.diff = func(item int) []DiffLine {
		if lines, ok := h.diffs[h.showing(item)]; ok {
			return lines
		}
		return []DiffLine{{Kind: DiffNote}} // it is on its way
	}
	p.wants = func(item int) {
		p.Title = h.title()
		e.readCommit(h, item)
	}
	line := now.Line(min(at, now.Len()))
	p.accept = func(item int, as openAs) error {
		e.openCommit(h, item, as, line)
		return nil
	}
	e.openPicker(p)
	send := e.sender(ctx)
	worker.Go(func() {
		ctx, cancel := context.WithTimeout(ctx, gitLimit)
		defer cancel()
		var found *git.History
		f, err := git.Read(ctx, path, nil)
		if err == nil {
			found, err = f.History(ctx)
		}
		send(historyListed{h, found, err})
	})
	return nil
}

type historyListed struct {
	h     *historyView
	found *git.History
	err   error
}

func (m historyListed) apply(e *Editor) {
	p := m.h.picker
	if e.picker != p {
		return
	}
	if m.err == nil && len(m.found.Commits) == 0 {
		m.err = errors.New("no commit has this file yet")
	}
	if m.err != nil {
		e.closePicker()
		e.fail(m.err)
		return
	}
	p.loading, m.h.history = false, m.found
	for _, c := range m.found.Commits {
		subject, _, _ := strings.Cut(c.Message, "\n")
		p.items = append(p.items, subject)
	}
	p.hidden = func(item int) bool { return e.noMerges && m.found.Commits[item].OnlyMerges }
	m.h.arrange()
	p.filter(false)
	if p.prompt.line == "" {
		p.chosen = max(slices.Index(p.matches, m.h.tree().Here), 0)
	}
	e.settlePicker()
}

// readCommit finds out what to show of a commit. It does one at a time, as going
// through the list must not read them all.
func (e *Editor) readCommit(h *historyView, item int) {
	what := h.showing(item)
	if _, ok := h.diffs[what]; ok || h.reading || h.history == nil {
		return
	}
	h.reading = true
	c, messages := h.history.Commits[item], e.messages
	worker.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		m := commitRead{h: h, what: what}
		switch {
		case what.own:
			m.lines = commitDiff(ctx, h.history, c)
		case what.from >= 0:
			m.lines = diffFrom(ctx, h.history, h.history.Commits[what.from], c)
		default:
			m.lines = diffSince(ctx, h.history, c, h.now.String())
		}
		messages <- m
	})
}

type commitRead struct {
	h     *historyView
	what  shownCommit
	lines []DiffLine
}

func (m commitRead) apply(e *Editor) {
	m.h.reading = false
	m.h.diffs[m.what] = m.lines
	if e.picker == m.h.picker {
		e.settlePicker() // another can be chosen by now
	}
}

// aboutCommit returns who made a commit, and what it says.
func aboutCommit(c git.Commit) (out []DiffLine) {
	note := func(s string) {
		out = append(out, DiffLine{Kind: DiffNote, Text: strings.ReplaceAll(strings.TrimRight(s, "\r\n"), "\t", "    ")})
	}
	note(short(c.ID) + "  " + c.Author + "  " + c.When.Format("2006-01-02 15:04"))
	message := diff.Lines(c.Message)
	for _, l := range message[:min(len(message), maxMessage)] {
		note(l)
	}
	if len(message) > maxMessage {
		note("…")
	}
	return out
}

// diffSince returns what a commit says, and how a text differs from what it has.
func diffSince(ctx context.Context, h *git.History, c git.Commit, now string) []DiffLine {
	out := aboutCommit(c)
	note := func(s string) { out = append(out, DiffLine{Kind: DiffNote, Text: s}) }
	was, name, err := h.Text(ctx, c.ID)
	switch {
	case err != nil:
		note("")
		note(err.Error())
		return out
	case name == "":
		note("It deletes the file.")
	}
	note("")
	lines := textDiff(diff.Lines(was), diff.Lines(now))
	if len(lines) == 0 {
		note("The text now is the same.")
	}
	return append(out, lines...)
}

// diffFrom returns what a commit says, and how what it has differs from what another has.
func diffFrom(ctx context.Context, h *git.History, a, b git.Commit) []DiffLine {
	out := aboutCommit(b)
	note := func(s string) { out = append(out, DiffLine{Kind: DiffNote, Text: s}) }
	note("")
	note("Compared to a, " + sayCommit(a))
	was, before, err := h.Text(ctx, a.ID)
	now, name := "", ""
	if err == nil {
		now, name, err = h.Text(ctx, b.ID)
	}
	if err != nil {
		note(err.Error())
		return out
	}
	switch {
	case before == "" && name != "":
		note("The file is not in a.")
	case name == "" && before != "":
		note("The file is only in a.")
	case before != name:
		note("The file is " + before + " in a, and " + name + " here.")
	}
	note("")
	lines := textDiff(diff.Lines(was), diff.Lines(now))
	if len(lines) == 0 {
		note("The text is the same.")
	}
	return append(out, lines...)
}

// commitDiff returns what a commit says and did, compared to the first one before it.
func commitDiff(ctx context.Context, h *git.History, c git.Commit) []DiffLine {
	out := aboutCommit(c)
	note := func(s string) { out = append(out, DiffLine{Kind: DiffNote, Text: s}) }
	now, name, err := h.Text(ctx, c.ID)
	was, before := "", ""
	if err == nil && len(c.Parents) > 0 {
		was, before, err = h.Text(ctx, c.Parents[0])
	}
	switch {
	case err != nil:
	case name == "":
		note("It deletes the file.")
	case before == "":
		note("It adds the file.")
	case before != name:
		note("It moves the file here from " + before + ".")
	}
	if len(c.Parents) > 1 {
		note("It merges, and this is compared to the first of what it does.")
	}
	note("")
	if err != nil {
		note(err.Error())
		return out
	}
	lines := textDiff(diff.Lines(was), diff.Lines(now))
	if len(lines) == 0 {
		note("The text is the same.")
	}
	return append(out, lines...)
}

// textDiff returns all that differs between two texts, with some lines around it.
func textDiff(a, b []string) (out []DiffLine) {
	hunks := diff.Hunks(a, b)
	shown := 0 // the line of a that is next
	for i, h := range hunks {
		if i > 0 {
			end := min(shown+diffContext, h.A)
			out = addLines(out, DiffSame, a, shown, end)
			shown = end
		}
		if from := h.A - diffContext; from > shown {
			if i > 0 {
				out = append(out, DiffLine{Kind: DiffGap})
			}
			shown = from
		}
		out = addLines(out, DiffSame, a, shown, h.A)
		out = addLines(out, DiffRemoved, a, h.A, h.AEnd)
		out = addLines(out, DiffAdded, b, h.B, h.BEnd)
		shown = h.AEnd
		if len(out) >= maxDiff {
			return out
		}
	}
	if len(hunks) > 0 {
		out = addLines(out, DiffSame, a, shown, min(shown+diffContext, len(a)))
	}
	return out
}

// compareSince returns the file as of a commit, to compare to what is in the view.
func compareSince(ctx context.Context, h *git.History, c git.Commit) (m toCompare) {
	was, name, err := h.Data(ctx, c.ID)
	if err == nil && name == "" {
		err = errors.New("that commit deletes the file")
	}
	if err != nil {
		m.err = err
		return m
	}
	m.was, m.say = fixedFile(atCommit(name, c.ID), name, was), sayCommit(c)
	m.same = "the text is the same as in " + short(c.ID)
	m.was.loose = h.Loose(ctx)
	return m
}

// short returns enough of the ID of a commit to tell it from others.
func short(id string) string { return id[:min(8, len(id))] }

func sayCommit(c git.Commit) string {
	subject, _, _ := strings.Cut(c.Message, "\n")
	return short(c.ID) + " " + subject
}

// compareCommit returns the file as of a commit and as of the one before, to compare.
func compareCommit(ctx context.Context, h *git.History, c git.Commit) (m toCompare) {
	now, name, err := h.Data(ctx, c.ID)
	was, before := "", ""
	if err == nil && len(c.Parents) > 0 {
		was, before, err = h.Data(ctx, c.Parents[0])
	}
	if err != nil {
		m.err = err
		return m
	}
	if name == "" && before == "" {
		m.err = errors.New("that commit does not have the file")
		return m
	}
	if before == "" {
		m.was = fixedFile(name+" (not there yet)", name, "")
	} else {
		m.was = fixedFile(atCommit(before, c.Parents[0]), before, was)
	}
	if name == "" {
		m.now = fixedFile(before+" (deleted)", before, "")
	} else {
		m.now = fixedFile(atCommit(name, c.ID), name, now)
	}
	m.say = sayCommit(c)
	return m
}

// compareFrom returns the file as of two commits, to compare.
func compareFrom(ctx context.Context, h *git.History, a, b git.Commit) (m toCompare) {
	was, before, err := h.Data(ctx, a.ID)
	now, name := "", ""
	if err == nil {
		now, name, err = h.Data(ctx, b.ID)
	}
	if err == nil && before == "" && name == "" {
		err = errors.New("neither commit has the file")
	}
	if err != nil {
		m.err = err
		return m
	}
	as := func(name, other, id, s string) *Document {
		if name == "" {
			return fixedFile(atCommit(other, id)+" (not there)", other, "")
		}
		return fixedFile(atCommit(name, id), name, s)
	}
	m.was, m.now = as(before, name, a.ID, was), as(name, before, b.ID, now)
	m.say = "from " + sayCommit(a) + " to " + sayCommit(b)
	m.same = "the text is the same in " + short(a.ID) + " and " + short(b.ID)
	return m
}

// openCommit shows a commit side by side with the text now, with the one that is marked,
// or with what was before it. In a split it opens the file as of then, as a text that is not for any file.
func (e *Editor) openCommit(h *historyView, item int, as openAs, line int) {
	c, v, messages := h.history.Commits[item], e.view, e.messages
	d := v.doc // only here, as the view is not the worker's to look at
	if as == openHere {
		what := h.showing(item)
		worker.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
			defer cancel()
			var m toCompare
			switch {
			case what.own:
				m = compareCommit(ctx, h.history, c)
			case what.from >= 0:
				m = compareFrom(ctx, h.history, h.history.Commits[what.from], c)
			default:
				m = compareSince(ctx, h.history, c)
			}
			m.view, m.doc = v, d
			messages <- m
		})
		return
	}
	worker.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		m := commitOpened{view: v, doc: d, as: as, line: line}
		m.text, m.name, m.err = h.history.Text(ctx, c.ID)
		if m.err == nil && m.name == "" {
			m.err = errors.New("that commit deletes the file")
		}
		m.title = atCommit(m.name, c.ID)
		messages <- m
	})
}

type commitOpened struct {
	view              *View
	doc               *Document
	as                openAs
	line              int
	text, name, title string
	err               error
}

func (m commitOpened) apply(e *Editor) {
	if m.err != nil {
		e.fail(m.err)
		return
	}
	if e.view != m.view || e.view.doc != m.doc || e.mode == Insert || e.picker != nil || e.prompt != nil {
		return // the user has gone on
	}
	e.fail(e.splitAnd(m.as, func() error {
		i := slices.IndexFunc(e.docs, func(d *Document) bool { return d.path == "" && d.title == m.title })
		if i < 0 {
			d := newDocument()
			d.title, d.text = m.title, text.New(m.text)
			d.path = m.name // which says what language it is
			d.detectLanguage()
			d.path = ""
			i = len(e.docs)
			e.docs = append(e.docs, d)
		}
		e.show(e.docs[i])
		t := e.view.doc.text
		e.setSelection(e.view, edit.Select(0, edit.Point(t.LineStart(min(m.line, lastLine(t))))))
		return nil
	}))
	e.settle()
}
