package editor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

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
type refusal struct{ root, message, said string }

func (r *refusal) String() string {
	first, _, _ := strings.Cut(r.said, "\n")
	return "git did not commit: " + first
}

// gitDir returns the directory of the file in view, or where the editor was started.
func (e *Editor) gitDir() string {
	if p := e.view.doc.path; p != "" {
		return filepath.Dir(p)
	}
	return "."
}

// startCommit opens a message to write for what is staged.
func (e *Editor) startCommit() {
	dir := e.gitDir()
	if c := e.view.doc.commit; c != nil {
		dir = c.repo.Root
	}
	e.draftCommit(dir, e.refused, true)
}

// draftCommit does that. If git refused one in the same repository it goes on with the message
// of that, and says why. asked is set if the user wants it now.
func (e *Editor) draftCommit(dir string, refused *refusal, asked bool) {
	if e.committing {
		e.fail(errCommitting)
		return
	}
	messages, inputs := e.messages, e.inputs
	worker.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		m := drafted{inputs: inputs, asked: asked}
		m.repo, _, m.err = git.Find(ctx, dir)
		if m.err == nil {
			m.Draft, m.err = m.repo.Draft(ctx)
		}
		if m.err == nil {
			said := ""
			if refused != nil && refused.root == m.repo.Root {
				m.Message, m.Template, m.refused, said = refused.message, false, refused, refused.said
			}
			m.err = os.WriteFile(m.Path, []byte(draftText(m.Draft, said)), 0o644)
		}
		messages <- m
	})
}

type drafted struct {
	git.Draft
	repo    *git.Repo
	refused *refusal // what it goes on with, or nil
	inputs  int      // so many there were when it was begun
	asked   bool
	err     error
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
	return sb.String()
}

func (m drafted) apply(e *Editor) {
	if m.err != nil {
		e.fail(m.err)
		return
	}
	if !m.asked && e.inputs != m.inputs {
		return // the user is doing something else by now, and is told until it is opened
	}
	e.closePicker()
	e.prompt = nil
	for _, d := range e.docs {
		if d.path == m.Path {
			e.close(d) // from a commit that was never made
			break
		}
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
	if m.refused != nil {
		e.refused = nil
		e.fail(errors.New(m.refused.String()))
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
	e.committing = true
	e.say("committing…")
	before, done, messages, inputs := e.gitLast, make(chan struct{}), e.messages, e.inputs
	e.gitLast = done
	worker.Go(func() {
		if before != nil {
			<-before
		}
		ctx, cancel := context.WithTimeout(context.Background(), commitLimit)
		defer cancel()
		short, err := c.repo.Commit(ctx, message)
		close(done)
		messages <- committed{c.repo, message, short, inputs, err}
	})
	return nil
}

type committed struct {
	repo           *git.Repo
	message, short string
	inputs         int
	err            error
}

func (m committed) apply(e *Editor) {
	e.committing = false
	e.outdateGit("")
	if m.err != nil {
		e.refused = &refusal{m.repo.Root, m.message, m.err.Error()}
		if e.inputs == m.inputs { // or it would take the keys of something else
			e.draftCommit(m.repo.Root, e.refused, false)
		}
		return
	}
	e.refused = nil
	e.say("committed %s", m.short)
}

// leaveCommit returns an error if leaving now would lose a commit.
func (e *Editor) leaveCommit() error {
	if e.committing {
		return errCommitting
	}
	if len(e.gitRuns) > 0 {
		return fmt.Errorf("%s is still running: :git-stop stops it", e.gitRuns[0].what)
	}
	if e.refused != nil {
		return fmt.Errorf("%s: space g c opens the message", e.refused)
	}
	for _, d := range e.docs {
		if d.commit != nil {
			return errors.New("there is a commit message open: :wq in it commits, and :q! gives up")
		}
	}
	return nil
}
