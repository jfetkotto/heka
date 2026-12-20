package editor

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/text"
)

// maxMessage is how many lines of a message to show above what a commit did.
const maxMessage = 8

// historyView is the list of the commits that changed a file.
type historyView struct {
	picker  *Picker
	history *git.History
	diffs   map[int][]DiffLine
	reading bool // what a commit did
}

// pickHistory shows all commits that changed the file, on any branch, with what they did
// to it. The one that is chosen it shows side by side with what was before.
func (e *Editor) pickHistory() error {
	path, err := e.gitPath()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &Picker{Title: "History of " + e.view.doc.Name(), loading: true, cancel: cancel}
	h := &historyView{picker: p, diffs: map[int][]DiffLine{}}
	p.diff = func(item int) []DiffLine {
		if lines, ok := h.diffs[item]; ok {
			return lines
		}
		return []DiffLine{{Kind: DiffNote}} // it is on its way
	}
	p.wants = func(item int) { e.readCommit(h, item) }
	line := e.view.doc.text.Line(e.cursor(e.view))
	p.accept = func(item int, as openAs) error {
		e.openCommit(h, item, as, line)
		return nil
	}
	e.openPicker(p)
	send := e.sender(ctx)
	go func() {
		ctx, cancel := context.WithTimeout(ctx, gitLimit)
		defer cancel()
		var found *git.History
		f, err := git.Read(ctx, path, nil)
		if err == nil {
			found, err = f.History(ctx)
		}
		send(historyListed{h, found, err})
	}()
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
	now, at := time.Now(), map[string]int{}
	for i, c := range m.found.Commits {
		at[c.ID] = i
	}
	parents := make([][]int, len(m.found.Commits))
	for i, c := range m.found.Commits {
		subject, _, _ := strings.Cut(c.Message, "\n")
		detail := c.Author + ", " + age(now.Sub(c.When))
		if i == m.found.Here {
			detail = "here, " + detail
		}
		p.items, p.details = append(p.items, subject), append(p.details, detail)
		for _, id := range c.Parents {
			if n, ok := at[id]; ok {
				parents[i] = append(parents[i], n)
			}
		}
	}
	p.graph = graph(parents, m.found.Here)
	p.filter(false)
	if p.prompt.line == "" {
		p.chosen = max(m.found.Here, 0)
	}
	e.settlePicker()
}

// readCommit finds out what a commit did to the file. It does one at a time, as going
// through the list must not read them all.
func (e *Editor) readCommit(h *historyView, item int) {
	if _, ok := h.diffs[item]; ok || h.reading || h.history == nil {
		return
	}
	h.reading = true
	c, messages := h.history.Commits[item], e.messages
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		messages <- commitRead{h, item, commitDiff(ctx, h.history, c)}
	}()
}

type commitRead struct {
	h     *historyView
	item  int
	lines []DiffLine
}

func (m commitRead) apply(e *Editor) {
	m.h.reading = false
	m.h.diffs[m.item] = m.lines
	if e.picker == m.h.picker {
		e.settlePicker() // another can be chosen by now
	}
}

// commitDiff returns what a commit says and did, compared to the first one before it.
func commitDiff(ctx context.Context, h *git.History, c git.Commit) []DiffLine {
	var out []DiffLine
	note := func(s string) {
		out = append(out, DiffLine{Kind: DiffNote, Text: strings.ReplaceAll(strings.TrimRight(s, "\r\n"), "\t", "    ")})
	}
	note(c.ID[:min(8, len(c.ID))] + "  " + c.Author + "  " + c.When.Format("2006-01-02 15:04"))
	message := diff.Lines(c.Message)
	for _, l := range message[:min(len(message), maxMessage)] {
		note(l)
	}
	if len(message) > maxMessage {
		note("…")
	}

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

// compareCommit returns the file as of a commit and as of the one before, to compare.
func compareCommit(ctx context.Context, h *git.History, c git.Commit) (m toCompare) {
	now, name, err := h.Text(ctx, c.ID)
	was, before := "", ""
	if err == nil && len(c.Parents) > 0 {
		was, before, err = h.Text(ctx, c.Parents[0])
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
		m.was = fixedDocument(name+" (not there yet)", name, "")
	} else {
		m.was = fixedDocument(atCommit(before, c.Parents[0]), before, was)
	}
	if name == "" {
		m.now = fixedDocument(before+" (deleted)", before, "")
	} else {
		m.now = fixedDocument(atCommit(name, c.ID), name, now)
	}
	subject, _, _ := strings.Cut(c.Message, "\n")
	m.say = c.ID[:min(8, len(c.ID))] + " " + subject
	return m
}

// openCommit shows what a commit did to the file, side by side. In a split it opens the
// file as of then, as a text that is not for any file.
func (e *Editor) openCommit(h *historyView, item int, as openAs, line int) {
	c, v, messages := h.history.Commits[item], e.view, e.messages
	if as == openHere {
		d := v.doc
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
			defer cancel()
			m := compareCommit(ctx, h.history, c)
			m.view, m.doc = v, d
			messages <- m
		}()
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		m := commitOpened{view: v, doc: v.doc, as: as, line: line}
		m.text, m.name, m.err = h.history.Text(ctx, c.ID)
		if m.err == nil && m.name == "" {
			m.err = errors.New("that commit deletes the file")
		}
		m.title = atCommit(m.name, c.ID)
		messages <- m
	}()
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
