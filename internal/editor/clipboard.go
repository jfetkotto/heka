package editor

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jfetkotto/heka/internal/worker"
)

const (
	// pasteWait is how long typing can be held up by a clipboard that does not answer.
	pasteWait = 250 * time.Millisecond
	// answerFor is how long what it then still says is taken for what it has.
	answerFor = 5 * time.Second
)

var errClipboard = errors.New("the clipboard does not answer yet: try again")

// system is what goes on with a clipboard that a program has to be run for. Those can
// hang, if the display that they talk to has gone, and the editor is not to hang with them.
type system struct {
	send    func(Message)
	copying *copying    // or nil
	next    *string     // to be copied after that, or nil: only the last one counts
	asked   *clipAnswer // or nil
}

// copying is a text on its way to the clipboard.
type copying struct {
	done chan struct{}
	err  error // once it is done
}

// clipAnswer is what comes of asking what is on the clipboard.
type clipAnswer struct {
	at   time.Time
	done chan struct{}
	text string // this and err are there once it is done
	err  error
}

// copy puts a text on the clipboard, or sees to it that this happens soon.
func (r *registers) copy(text string) error {
	if !r.clip.Waits() {
		return r.clip.Copy(text)
	}
	r.asked = nil // that would be about what was there before
	if r.copying != nil {
		r.next = &text
		return nil
	}
	r.start(text)
	return nil
}

func (r *registers) start(text string) {
	c := &copying{done: make(chan struct{})}
	r.copying = c
	clip, send := r.clip, r.send
	worker.Go(func() {
		c.err = clip.Copy(text)
		close(c.done)
		send(copied{c})
	})
}

type copied struct{ *copying }

func (m copied) apply(e *Editor) {
	r := &e.registers
	r.copying = nil
	if next := r.next; next != nil {
		r.next = nil
		r.start(*next)
		return
	}
	switch {
	case errors.Is(m.err, context.DeadlineExceeded):
		e.fail(errors.New("the clipboard did not take what was yanked: it does not answer"))
	case m.err != nil:
		e.fail(errors.New("the clipboard did not take what was yanked: " + m.err.Error()))
	}
}

// finish waits for what is on its way to the clipboard, which would be lost with the
// editor. The programs have a limit to how long they can take.
func (r *registers) finish() {
	if r.copying != nil {
		<-r.copying.done
	}
	if r.next != nil {
		_ = r.clip.Copy(*r.next) // there is nobody left to tell
	}
	r.copying, r.next = nil, nil
}

// fromClipboard returns the values of the clipboard. If it takes too long to answer there
// is an error, and the answer is for the next time.
func (r *registers) fromClipboard() ([]string, error) {
	if !r.clip.Waits() {
		return r.pasted(r.clip.Paste())
	}
	if r.copying != nil {
		return r.values[clipboardRegister], nil // what it is about to have
	}
	a := r.asked
	if a == nil || time.Since(a.at) > answerFor {
		a = &clipAnswer{at: time.Now(), done: make(chan struct{})}
		r.asked = a
		clip := r.clip
		worker.Go(func() {
			a.text, a.err = clip.Paste()
			close(a.done)
		})
	}
	select {
	case <-a.done:
		r.asked = nil
		return r.pasted(a.text, a.err)
	case <-time.After(pasteWait):
		return nil, errClipboard
	}
}

// pasted returns the values of the clipboard, given what reading it gave. If it still
// holds what was last yanked here, they are known one by one. If there is no way to read
// it, that is the best there is. But if it only did not answer, it can have something else.
func (r *registers) pasted(s string, err error) ([]string, error) {
	values := r.values[clipboardRegister]
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return nil, errClipboard
	case err == nil && s != strings.Join(values, "\n"):
		return []string{s}, nil
	}
	return values, nil
}
