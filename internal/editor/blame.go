package editor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/worker"
)

// maxBlamed is how many removed and how many added lines to show of a commit. One that
// adds a file would fill the box with it.
const maxBlamed = 12

// blaming is the line that was last asked about, so that asking again goes one commit
// further back.
type blaming struct {
	doc           *Document
	version, line int
	waiting       bool // for git to answer
	found         *git.Blame
	blocks        []block
}

// blameHere returns that if the cursor is on the line still, or else nil.
func (e *Editor) blameHere() *blaming {
	b, v := e.blamed, e.view
	if b == nil || b.doc != v.doc || b.version != v.doc.version || b.line != v.doc.text.Line(e.cursor(v)) {
		return nil
	}
	return b
}

// blame shows which commit the line at the cursor comes from, and after that the one
// that the line had been from before.
func (e *Editor) blame() error {
	path, err := e.gitPath()
	if err != nil {
		return err
	}
	d, b := e.view.doc, e.blameHere()
	if b == nil {
		b = &blaming{doc: d, version: d.version, line: d.text.Line(e.cursor(e.view))}
		e.blamed = b
	}
	if b.waiting {
		return nil
	}
	if b.line > 0 && d.text.LineStart(b.line) == d.text.Len() {
		return errors.New("there is no line here")
	}
	t, line, was := d.text, b.line, b.found
	before := 0
	if was != nil {
		var ok bool
		if before, ok = lineBefore(was); !ok {
			e.hover = &Hover{blocks: b.blocks}
			e.say("the line begins here, there is nothing before it")
			return nil
		}
	}
	b.waiting = true
	messages := e.messages
	worker.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		m := blameFound{b: b}
		f, err := git.Read(ctx, path, nil)
		switch {
		case err != nil:
			m.err = err
		case !f.Head.Exists():
			m.err = errors.New("no commit has this file yet")
		case was == nil:
			m.found, m.err = f.Repo.BlameText(ctx, f.Path, line, textFor(f, t))
		default:
			m.found, m.err = f.Repo.BlameCommit(ctx, was.Before, was.BeforePath, before)
		}
		if m.err == nil {
			m.blocks = blameBlocks(m.found, time.Now())
		}
		messages <- m
	})
	return nil
}

type blameFound struct {
	b      *blaming
	found  *git.Blame
	blocks []block
	err    error
}

func (m blameFound) apply(e *Editor) {
	m.b.waiting = false
	if e.blameHere() != m.b || e.mode == Insert || e.picker != nil || e.prompt != nil {
		return // it is not what the user looks at any more
	}
	if m.err != nil {
		e.fail(m.err)
		return
	}
	m.b.found, m.b.blocks = m.found, m.blocks
	e.hover = &Hover{blocks: m.blocks}
	e.placeBoxes()
}

// blamedHunk returns what the commit did at the line. ok is false if the line is the
// same in the one before, as there can be more than one way to see a change.
func blamedHunk(b *git.Blame) (h diff.Hunk, hunks []diff.Hunk, ok bool) {
	hunks = diff.Hunks(diff.Lines(b.Was), diff.Lines(b.Text))
	i := slices.IndexFunc(hunks, func(h diff.Hunk) bool { return h.B <= b.Line && b.Line < h.BEnd })
	if i < 0 {
		return h, hunks, false
	}
	return hunks[i], hunks, true
}

// lineBefore returns which line of the commit before was in the place of this one, if any.
func lineBefore(b *git.Blame) (line int, ok bool) {
	if b.Before == "" {
		return 0, false
	}
	h, hunks, ok := blamedHunk(b)
	if ok {
		return min(h.A+b.Line-h.B, h.AEnd-1), h.A < h.AEnd
	}
	line = b.Line
	for _, h := range hunks {
		if h.BEnd <= b.Line {
			line = b.Line - h.BEnd + h.AEnd
		}
	}
	return line, true
}

// blameBlocks returns what to show of it.
func blameBlocks(b *git.Blame, now time.Time) []block {
	var out []block
	if b.ID == "" {
		out = append(out, block{spans: []HoverSpan{{"not committed yet", "markup.bold"}}})
	} else {
		out = append(out,
			block{spans: []HoverSpan{{b.Author, "markup.bold"}, {"  " + b.When.Format("2006-01-02 15:04") + ", " + age(now.Sub(b.When)) + "  " + b.ID[:min(8, len(b.ID))], "comment"}}})
		if b.Message != "" {
			out = append(out, block{spans: []HoverSpan{{strings.ReplaceAll(b.Message, "\t", "    "), ""}}})
		}
	}
	h, _, ok := blamedHunk(b)
	if !ok {
		return out
	}
	lines := []string{fmt.Sprintf("@@ -%s +%s @@", hunkAt(h.A, h.AEnd), hunkAt(h.B, h.BEnd))}
	add := func(sign string, text []string, from, to, around int) {
		first := max(min(around-maxBlamed/2, to-maxBlamed), from)
		last := min(first+maxBlamed, to)
		if first > from {
			lines = append(lines, "…")
		}
		for _, l := range text[first:last] {
			lines = append(lines, sign+strings.ReplaceAll(strings.TrimRight(l, "\r\n"), "\t", "    "))
		}
		if last < to {
			lines = append(lines, "…")
		}
	}
	add("-", diff.Lines(b.Was), h.A, h.AEnd, h.A+b.Line-h.B)
	add("+", diff.Lines(b.Text), h.B, h.BEnd, b.Line)
	return append(out, block{rule: true}, codeBlock(lines, "diff"))
}

// hunkAt returns where a hunk is, as diffs have it.
func hunkAt(from, end int) string {
	if from == end {
		return fmt.Sprintf("%d,0", from)
	}
	return fmt.Sprintf("%d,%d", from+1, end-from)
}
