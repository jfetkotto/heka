package editor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jfetkotto/heka/internal/diff"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/text"
	"github.com/jfetkotto/heka/internal/worker"
)

// gitDo has git change something, on another goroutine and after what it was given
// before. f returns what to say about it.
func (e *Editor) gitDo(f func(ctx context.Context) (string, error)) { e.gitGive(f, false) }

// gitDoFiles is gitDo for what changes files on disk, which can be open.
func (e *Editor) gitDoFiles(f func(ctx context.Context) (string, error)) { e.gitGive(f, true) }

func (e *Editor) gitGive(f func(ctx context.Context) (string, error), files bool) {
	before, done, messages := e.gitLast, make(chan struct{}), e.messages
	e.gitLast = done
	e.gitGiven++
	worker.Go(func() {
		if before != nil {
			<-before
		}
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		msg, err := f(ctx)
		close(done)
		messages <- gitDone{msg, err, files}
	})
}

type gitDone struct {
	msg   string
	err   error
	files bool // whether some can be another on disk now
}

func (m gitDone) apply(e *Editor) {
	e.gitGiven--
	if m.err != nil {
		e.fail(m.err)
	} else {
		e.say("%s", m.msg)
	}
	if m.files {
		e.reloadChanged()
	}
	e.outdateGit("")
	if p := e.picker; p != nil && p.changes != nil {
		e.listChanges(p.changes)
	}
}

// gitBusy reports whether git has yet to finish what it was given, be it by a key or typed.
func (e *Editor) gitBusy() bool {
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

// busyLimit is how long to wait for that. What keys ask for is short, but a push is not.
const busyLimit = 5 * time.Second

// finishGit waits for what git was given to do, but not for ever.
func (e *Editor) finishGit() { waitGit(e.gitLast, busyLimit) }

func waitGit(last <-chan struct{}, limit time.Duration) {
	if last == nil {
		return
	}
	select {
	case <-last:
	case <-time.After(limit):
	}
}

// lineSpans are some lines, each from a first to a last.
type lineSpans [][2]int

func (s lineSpans) touch(first, last int) bool {
	return slices.ContainsFunc(s, func(x [2]int) bool { return x[0] <= last && x[1] >= first })
}

// selectedSpans returns the lines that are selected, closed folds as a whole.
func (e *Editor) selectedSpans() (out lineSpans) {
	v := e.view
	for _, r := range v.sel.Ranges() {
		a, b := lines(v.doc.text, r)
		out = append(out, [2]int{v.head(a), v.foldEnd(b)})
	}
	return out
}

// stageHunks has the index take the selected hunks, as they are on the screen, or lets
// go of them.
func (e *Editor) stageHunks(unstage bool) error {
	if e.mode == Select {
		e.mode = Normal
	}
	if main := e.view.merged(); main != e.view {
		e.focus(main) // the sides are nothing to stage
		e.settle()
	}
	path, err := e.gitPath()
	if err != nil {
		return err
	}
	d := e.view.doc
	t, spans, modified := d.text, e.selectedSpans(), d.Modified()
	touched := func(_ diff.Hunk, first, last int) bool { return spans.touch(first, last) }
	e.gitDo(func(ctx context.Context) (string, error) {
		// As it is by now: something before this can have staged more.
		f, err := git.Read(ctx, path, nil)
		if err != nil {
			return "", err
		}
		if f.Conflict && !unstage {
			if stillMarked(ctx, f, t.String()) {
				return "", errors.New("there still are conflicts in " + f.Path)
			}
			// All of it at once, as that is what tells git that it is solved.
			if err := f.Solve(ctx, t.String()); err != nil {
				return "", err
			}
			msg := f.Path + " staged" + nextSolved(ctx, f.Repo)
			if modified {
				msg = f.Path + " staged, but the file itself is not written yet"
			}
			return msg, nil
		}
		if unstage {
			return unstageSome(ctx, f, t, touched)
		}
		msg, err := stageSome(ctx, f, t, touched)
		if modified && err == nil {
			msg += ", but the file itself is not written yet"
		}
		return msg, err
	})
	return nil
}

// stageSome stages the hunks of a text that which is true for. It is given the lines that
// each shows at.
func stageSome(ctx context.Context, f *git.File, t text.Rope, which func(h diff.Hunk, first, last int) bool) (string, error) {
	if !f.Index.Exists() && !f.Conflict {
		return "all of " + f.Path + " staged", f.Stage(ctx, t.String())
	}
	if f.Refused != nil {
		return "", f.Refused
	}
	x, ok := gitTextsOf(f, t)
	if !ok {
		return "", errBinary
	}
	open := diff.Hunks(x.index, x.now)
	some := slices.DeleteFunc(slices.Clone(open), func(h diff.Hunk) bool {
		first, last := hunkLines(h.B, h.BEnd)
		return !which(h, first, last)
	})
	if len(some) == 0 {
		if slices.ContainsFunc(stagedHunks(x, open), func(h stagedHunk) bool {
			first, last := hunkLines(h.first, h.end)
			return which(h.Hunk, first, last)
		}) {
			return "", errors.New("this is staged already")
		}
		return "", errNoHunk
	}
	return counted(len(some)) + " staged", f.Stage(ctx, diff.Apply(x.index, x.now, some))
}

func unstageSome(ctx context.Context, f *git.File, t text.Rope, which func(h diff.Hunk, first, last int) bool) (string, error) {
	if f.Refused != nil {
		return "", f.Refused
	}
	x, ok := gitTextsOf(f, t)
	if !ok {
		return "", errors.New("nothing of this file is staged")
	}
	var some []diff.Hunk
	for _, h := range stagedHunks(x, diff.Hunks(x.index, x.now)) {
		if first, last := hunkLines(h.first, h.end); which(h.Hunk, first, last) {
			some = append(some, diff.Hunk{A: h.B, AEnd: h.BEnd, B: h.A, BEnd: h.AEnd})
		}
	}
	if len(some) == 0 {
		return "", errors.New("there is nothing staged here")
	}
	if !f.Head.Exists() {
		return "all of " + f.Path + " unstaged", f.Forget(ctx)
	}
	return counted(len(some)) + " unstaged", f.Stage(ctx, diff.Apply(x.index, x.head, some))
}

var errBinary = errors.New("this file is not text")

func counted(hunks int) string {
	if hunks == 1 {
		return "1 change"
	}
	return fmt.Sprintf("%d changes", hunks)
}

// stagedHunk is a hunk between the last commit and the index, with the lines that it
// is at in the text, the last not included.
type stagedHunk struct {
	diff.Hunk
	first, end int
}

// stagedHunks returns what is staged. open are the hunks that are not.
func stagedHunks(x gitTexts, open []diff.Hunk) (out []stagedHunk) {
	for _, h := range diff.Hunks(x.head, x.index) {
		out = append(out, stagedHunk{h, lineAfter(open, h.B, false), lineAfter(open, h.BEnd, true)})
	}
	return out
}
