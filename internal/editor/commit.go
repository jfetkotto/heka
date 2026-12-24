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
	"time"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/worker"
)

// commitLimit is how long a commit can take. Hooks can run all the tests there are.
const commitLimit = 30 * time.Minute

// scissors is the line that git itself ends a message with, and syntaxes know.
const scissors = "# ------------------------ >8 ------------------------"

// maxStaged is how much of what is staged to show with a message.
const maxStaged = 1 << 20

// commitDraft is what makes of a document the message of a commit.
type commitDraft struct {
	repo  *git.Repo
	empty string // what is no message, though it is there from the beginning
}

// refusal is why git did not make a commit, and the message for the next try.
type refusal struct {
	repo          *git.Repo
	message, said string
	head          string // the last commit when it was tried, or "" if there was none
}

func (r *refusal) String() string {
	first, _, _ := strings.Cut(r.said, "\n")
	return "git did not commit: " + first
}

// refusal returns what is to be said of a commit that git did not make, or "".
func (e *Editor) refusal() string {
	if len(e.refused) == 0 {
		return ""
	}
	root := slices.Min(slices.Collect(maps.Keys(e.refused)))
	where, dir := "", e.commitDir()
	if to, err := filepath.EvalSymlinks(dir); err == nil {
		dir = to // as git has it
	}
	if rel, err := filepath.Rel(root, dir); err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		where = "in " + filepath.Base(root) + " " // where the user has to go first
	}
	return e.refused[root].String() + ": space g c " + where + "opens the message"
}

// gitDir returns the directory of the file in view, or the working directory.
func (e *Editor) gitDir() string {
	if p := e.view.doc.path; p != "" {
		return filepath.Dir(p)
	}
	return workingDir()
}

// workingDir returns the directory that heka is in now, for what is done later: by then :cd can
// have gone to another, where the same command would do its work on the wrong files.
func workingDir() string {
	if dir, err := os.Getwd(); err == nil {
		return dir
	}
	return "."
}

// commitDir returns the directory whose repository a commit is for.
func (e *Editor) commitDir() string {
	if c := e.view.doc.commit; c != nil {
		return c.repo.Root
	}
	return e.gitDir()
}

// startCommit opens a message to write for what is staged.
func (e *Editor) startCommit() { e.draftCommit(e.commitDir(), true) }

// draftCommit does that. If git refused one in the same repository it goes on with the message
// of that, and says why. asked is set if the user wants it now.
func (e *Editor) draftCommit(dir string, asked bool) {
	if e.committing > 0 {
		e.fail(errCommitting)
		return
	}
	if len(e.gitRuns) > 0 {
		e.say("waiting for %s…", e.gitRuns[0].what)
	}
	before, messages, inputs, refused := e.gitLast, e.messages, e.inputs, maps.Clone(e.refused)
	worker.Go(func() {
		waitGit(before, busyLimit) // or it would not show all that is committed
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		m := drafted{inputs: inputs, asked: asked}
		m.repo, _, m.err = git.Find(ctx, dir)
		if m.err == nil {
			m.Draft, m.err = m.repo.Draft(ctx)
		}
		if errors.Is(m.err, git.ErrNotStaged) {
			if r := refused[m.repo.Root]; r != nil && m.repo.Since(ctx, r.head) {
				messages <- madeElsewhere{r, true}
				return
			}
		}
		messages <- m
	})
}

// forgetRefused finds out whether a commit that git refused has been made in another way since, such
// as in a terminal. Nothing is left to do then, and heka is not to be kept open for it.
func (e *Editor) forgetRefused(root string) {
	r, messages := e.refused[root], e.messages
	if r == nil {
		return
	}
	worker.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		if _, err := r.repo.Draft(ctx); errors.Is(err, git.ErrNotStaged) && r.repo.Since(ctx, r.head) {
			messages <- madeElsewhere{r, false}
		}
	})
}

type madeElsewhere struct {
	*refusal
	asked bool // whether the user wanted the message
}

func (m madeElsewhere) apply(e *Editor) {
	if e.refused[m.repo.Root] != m.refusal {
		return
	}
	delete(e.refused, m.repo.Root)
	if m.asked || e.status == "" {
		e.say("the commit that git refused has been made elsewhere")
	}
}

type drafted struct {
	git.Draft
	repo   *git.Repo
	inputs int // so many there were when it was begun
	asked  bool
	err    error
}

func draftText(d git.Draft, refused string) string {
	var sb strings.Builder
	sb.WriteString(d.Message + "\n" + scissors + "\n")
	for line := range strings.Lines(refused) {
		sb.WriteString("# git: " + strings.TrimRight(line, "\r\n") + "\n")
	}
	sb.WriteString("# Above is the message: :wq commits, and :q! gives up. The rest is what is staged,\n# and no part of the message.\n")
	diff := d.Diff
	if len(diff) > maxStaged {
		diff = diff[:strings.LastIndexByte(diff[:maxStaged], '\n')+1] + "# and more\n"
	}
	sb.WriteString(diff)
	return readable(sb.String())
}

// readable returns text as UTF-8, whatever is in the files that it is about. One line in
// something else would have all of the draft taken for that, with the message.
func readable(s string) string {
	s = strings.ReplaceAll(s, "\x00", string(utf8.RuneError))
	if utf8.ValidString(s) {
		return s
	}
	var sb strings.Builder
	for line := range strings.Lines(s) {
		if !utf8.ValidString(line) {
			line, _ = charset.Decode(line)
			line = strings.ToValidUTF8(line, string(utf8.RuneError))
		}
		sb.WriteString(line)
	}
	return sb.String()
}

func (m drafted) apply(e *Editor) {
	// What git refused can be given up only where the message is.
	nothing := errors.Is(m.err, git.ErrNotStaged) && e.refused[m.repo.Root] != nil
	if m.err != nil && !nothing {
		e.fail(m.err)
		return
	}
	if !m.asked && e.inputs != m.inputs {
		return // the user is doing something else by now, and is told until it is opened
	}
	e.closePicker()
	e.prompt = nil
	if d, _ := e.docOrPath(e.asOpened(m.Path)); d != nil {
		switch v := e.viewOf(d); {
		case d.commit == nil && !d.Modified():
			e.close(d) // it was only looked at
		case v != nil:
			e.focus(v)
		default:
			e.show(d)
		}
		if d.commit != nil {
			e.say("this is the message that was begun: :wq commits, and :q! gives up")
			return
		} else if d.Modified() {
			e.fail(errors.New("this file is where the message goes: write or undo what was changed"))
			return
		}
	}
	// Only now, as what is there can be what the user is writing.
	refused, said := e.refused[m.repo.Root], ""
	if refused != nil {
		m.Message, m.Template, said = refused.message, false, refused.said
	}
	if nothing {
		said += "\nnothing is staged any more"
	}
	if err := os.WriteFile(m.Path, []byte(draftText(m.Draft, said)), 0o644); err != nil {
		e.fail(err)
		return
	}
	if err := e.openSplit(m.Path, false); err != nil {
		if err := e.Open(m.Path); err != nil { // there can be no room for two views
			e.fail(err)
			return
		}
	}
	d := e.view.doc
	d.commit = &commitDraft{repo: m.repo}
	if m.Template {
		d.commit.empty = m.Message
	}
	e.setSelection(e.view, edit.Select(0, edit.Point(0)))
	e.view.top, e.view.skip = 0, 0
	if m.Message == "" {
		e.mode = Insert
	}
	e.settle()
	if refused != nil {
		delete(e.refused, m.repo.Root)
		e.fail(errors.New(refused.String()))
	} else if len(d.unsaved) > 0 {
		e.say("write the message: :wq commits, :q! gives up, and :recover brings back the one from %s", d.unsaved[0].when())
	} else {
		e.say("write the message: :wq commits, and :q! gives up")
	}
}

var (
	errCommitting = errors.New("git is still committing")
	errDraft      = errors.New("the message is not written: :wq commits with it, and :q! gives up")
)

// endCommit closes the message in view. Unless it is given up, it is committed with.
func (e *Editor) endCommit(giveUp bool) error {
	d := e.view.doc
	c := d.commit
	if d.Modified() && !giveUp {
		return errDraft
	}
	message, _, ok := strings.Cut("\n"+strings.ReplaceAll(d.text.String(), "\r\n", "\n"), "\n"+scissors+"\n")
	if !ok && !giveUp {
		return errors.New("the line with >8 is gone, which is where the message ends: u brings it back")
	}
	message = strings.TrimSpace(message)
	if d.Modified() {
		d.history.MarkSaved() // there is nothing here to recover
	}
	if len(e.fileViews()) > 1 {
		if err := e.closeView(); err != nil {
			return err
		}
	}
	e.close(d)
	if giveUp || message == "" || message == c.empty {
		e.say("nothing was committed")
		return nil
	}
	e.committing++
	e.say("committing…")
	before, done, messages, inputs := e.gitLast, make(chan struct{}), e.messages, e.inputs
	e.gitLast = done
	worker.Go(func() {
		if before != nil {
			<-before
		}
		ctx, cancel := context.WithTimeout(context.Background(), commitLimit)
		defer cancel()
		head, _ := c.repo.Head(ctx)
		short, err := c.repo.Commit(ctx, message)
		close(done)
		messages <- committed{c.repo, message, short, head, inputs, err}
	})
	return nil
}

type committed struct {
	repo                 *git.Repo
	message, short, head string
	inputs               int
	err                  error
}

func (m committed) apply(e *Editor) {
	e.committing--
	e.outdateGit("")
	if m.err != nil {
		if e.refused == nil {
			e.refused = map[string]*refusal{}
		}
		e.refused[m.repo.Root] = &refusal{m.repo, m.message, m.err.Error(), m.head}
		if e.inputs == m.inputs { // or it would take the keys of something else
			e.draftCommit(m.repo.Root, false)
		}
		return
	}
	delete(e.refused, m.repo.Root)
	e.say("committed %s", m.short)
}

// leaveCommit returns an error if leaving now would lose a commit.
func (e *Editor) leaveCommit() error {
	if e.committing > 0 {
		return errCommitting
	}
	if len(e.gitRuns) > 0 {
		return fmt.Errorf("%s is still running: :git-stop stops it", e.gitRuns[0].what)
	}
	if s := e.refusal(); s != "" {
		return errors.New(s)
	}
	for _, d := range e.docs {
		if d.commit != nil {
			return errors.New("there is a commit message open: :wq in it commits, and :q! gives up")
		}
	}
	return nil
}
