package editor

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// toolClipboard is one that a program is run for. Copying and pasting go on once there is
// something to take from their channel, or at once if it is nil.
type toolClipboard struct {
	mu            sync.Mutex
	text          string
	all           []string // that were copied
	copies, pasts chan error
	asked         int
}

func (c *toolClipboard) Waits() bool { return true }

func (c *toolClipboard) Copy(s string) error {
	if c.copies != nil {
		if err := <-c.copies; err != nil {
			return err
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.text, c.all = s, append(c.all, s)
	return nil
}

func (c *toolClipboard) Paste() (string, error) {
	c.mu.Lock()
	c.asked++
	c.mu.Unlock()
	if c.pasts != nil {
		if err := <-c.pasts; err != nil {
			return "", err
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text, nil
}

func (c *toolClipboard) copied() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.all)
}

func (c *toolClipboard) questions() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.asked
}

func newToolTest(t *testing.T, s string, c *toolClipboard) *Editor {
	e := newTest(t, s)
	e.registers.clip = c
	return e
}

// quickly fails if something takes as long as only a clipboard that hangs would.
func quickly(t *testing.T, most time.Duration, what string, f func()) {
	t.Helper()
	start := time.Now()
	f()
	if took := time.Since(start); took > most {
		t.Errorf("%s took %v", what, took)
	}
}

func TestYankDoesNotWait(t *testing.T) {
	c := &toolClipboard{copies: make(chan error)}
	e := newToolTest(t, "#[one|]# two three", c)
	quickly(t, time.Second, "yanking", func() { feed(t, e, "<space>y") })
	wantStatus(t, e, "yanked 1 selection(s) to register +")
	// Until it is there, what was yanked is known.
	feed(t, e, "<space>p")
	wantDoc(t, e, "oneone two three")
	if n := c.questions(); n != 0 {
		t.Errorf("asked %d times for what was only just yanked", n)
	}
	// Of those that wait only the last one counts.
	feed(t, e, "wd<space>ywd<space>y")
	last := e.registers.values[clipboardRegister][0]
	c.copies <- nil
	until(t, e, "the first", func() bool { return e.registers.next == nil })
	c.copies <- nil
	until(t, e, "the last", func() bool { return e.registers.copying == nil })
	if got := c.copied(); len(got) != 2 || got[0] != "one" || got[1] != last {
		t.Errorf("copied %q, and the last was %q", got, last)
	}
}

func TestYankFails(t *testing.T) {
	c := &toolClipboard{copies: make(chan error, 1)}
	e := newToolTest(t, "#[one|]#", c)
	c.copies <- errors.New("no display")
	feed(t, e, "<space>y")
	until(t, e, "the end of it", func() bool { return e.registers.copying == nil })
	wantError(t, e, "no display")
	c.copies <- context.DeadlineExceeded
	feed(t, e, "<space>y")
	until(t, e, "the end of it", func() bool { return e.registers.copying == nil })
	wantError(t, e, "does not answer")
}

func TestPasteDoesNotWaitLong(t *testing.T) {
	c := &toolClipboard{text: "new", pasts: make(chan error, 1)}
	e := newToolTest(t, "#[o|]#ne", c)
	e.registers.values[clipboardRegister] = []string{"old"}
	quickly(t, 2*time.Second, "pasting", func() { feed(t, e, "<space>p") })
	wantError(t, e, "try again")
	wantDoc(t, e, "one")
	// The answer is for the next time.
	c.pasts <- nil
	<-e.registers.asked.done
	feed(t, e, "<space>p")
	wantDoc(t, e, "onewne")
	if n := c.questions(); n != 1 {
		t.Errorf("asked %d times", n)
	}
	// It is for once, and is no longer true after a while or a yank.
	c.pasts <- nil
	feed(t, e, "<space>p")
	if n := c.questions(); n != 2 {
		t.Errorf("asked %d times", n)
	}
	feed(t, e, "<space>p")
	e.registers.asked.at = time.Now().Add(-time.Minute)
	feed(t, e, "<space>p")
	if n := c.questions(); n != 4 {
		t.Errorf("asked %d times", n)
	}
	feed(t, e, "<space>y")
	if e.registers.asked != nil {
		t.Error("an old answer would be taken after a yank")
	}
	close(c.pasts)
}

func TestPasteThatFails(t *testing.T) {
	c := &toolClipboard{pasts: make(chan error, 1)}
	e := newToolTest(t, "#[o|]#ne", c)
	e.registers.values[clipboardRegister] = []string{"old"}
	c.pasts <- context.DeadlineExceeded
	feed(t, e, "<space>p")
	wantError(t, e, "does not answer")
	wantDoc(t, e, "one")
	// If there is nothing to read, what was yanked here is the best there is.
	c.pasts <- errors.New("nothing is there")
	feed(t, e, "<space>p")
	wantDoc(t, e, "ooldne")
}

// A macro and . paste what is there, and stop if nobody can say.
func TestPasteRepeated(t *testing.T) {
	c := &toolClipboard{text: "x"}
	e := newToolTest(t, "#[o|]#ne", c)
	feed(t, e, "<space>p..")
	wantDoc(t, e, "oxxxne")
	c.pasts = make(chan error)
	feed(t, e, ".")
	wantError(t, e, "try again")
	wantDoc(t, e, "oxxxne")
	close(c.pasts)
}

func TestInsertAndPickClipboard(t *testing.T) {
	c := &toolClipboard{text: "x", pasts: make(chan error)}
	e := newToolTest(t, "#[o|]#ne", c)
	feed(t, e, "i<C-r>+")
	wantError(t, e, "try again")
	feed(t, e, "<esc>")
	e.registers.asked = nil
	e.registers.values['a'] = []string{"other"}
	quickly(t, 2*time.Second, "listing", e.pickRegister)
	wantError(t, e, "try again")
	if e.picker == nil || len(e.picker.items) != 1 || !strings.Contains(e.picker.items[0], "other") {
		t.Error("the other registers are not listed")
	}
	close(c.pasts)
}

func TestQuitKeepsYank(t *testing.T) {
	c := &toolClipboard{copies: make(chan error)}
	e := newToolTest(t, "#[one|]# two", c)
	feed(t, e, "<space>ywd<space>y")
	last := e.registers.values[clipboardRegister][0]
	go func() {
		c.copies <- nil
		c.copies <- nil
	}()
	e.Close()
	if got := c.copied(); len(got) != 2 || got[1] != last {
		t.Errorf("copied %q, and the last was %q", got, last)
	}
}
