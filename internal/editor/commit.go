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
	e.draftCommit(dir, "", "")
}

// draftCommit does that with a message to go on with, and why git did not take it.
func (e *Editor) draftCommit(dir, message, refused string) {
	if e.committing {
		e.fail(errCommitting)
		return
	}
	messages := e.messages
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
		defer cancel()
		m := drafted{}
		m.repo, _, m.err = git.Find(ctx, dir)
		if m.err == nil {
			m.Draft, m.err = m.repo.Draft(ctx)
		}
		if m.err == nil {
			if message != "" {
				m.Message, m.Template = message, false
			}
			m.err = os.WriteFile(m.Path, []byte(draftText(m.Draft, refused)), 0o644)
		}
		if refused != "" && m.err == nil {
			first, _, _ := strings.Cut(refused, "\n")
			m.refused = "git did not commit: " + first
		}
		messages <- m
	}()
}

type drafted struct {
	git.Draft
	repo    *git.Repo
	refused string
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
	if m.refused != "" {
		e.fail(errors.New(m.refused))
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
	before, done, messages := e.gitLast, make(chan struct{}), e.messages
	e.gitLast = done
	go func() {
		if before != nil {
			<-before
		}
		ctx, cancel := context.WithTimeout(context.Background(), commitLimit)
		defer cancel()
		short, err := c.repo.Commit(ctx, message)
		close(done)
		messages <- committed{c.repo, message, short, err}
	}()
	return nil
}

type committed struct {
	repo           *git.Repo
	message, short string
	err            error
}

func (m committed) apply(e *Editor) {
	e.committing = false
	e.outdateGit("")
	if m.err != nil {
		e.draftCommit(m.repo.Root, m.message, m.err.Error())
		return
	}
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
	for _, d := range e.docs {
		if d.commit != nil {
			return errors.New("there is a commit message open: :wq in it commits, and :q! gives up")
		}
	}
	return nil
}
