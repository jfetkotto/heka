// Package ui puts the editor on the terminal.
package ui

import (
	"time"

	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/term"
)

// frameTime is the least time between two frames. Keys that come quicker, as
// when one is held down, share a frame.
const frameTime = 8 * time.Millisecond

// Run edits the files until the user quits.
func Run(paths []string) (err error) {
	t, err := term.Open()
	if err != nil {
		return err
	}
	// Also after a panic, so that what it prints can be read.
	defer func() {
		if e := t.Close(); err == nil {
			err = e
		}
	}()

	ed := editor.New(t.Clipboard())
	for _, p := range paths {
		if err := ed.Open(p); err != nil {
			return err
		}
	}
	if len(paths) > 1 {
		if err := ed.Open(paths[0]); err != nil {
			return err
		}
	}

	var drawn time.Time
	var due <-chan time.Time // set when there is something to draw later
	for {
		select {
		case ev := <-t.Events():
			handle(t, ed, ev)
			if ed.Quit() {
				return nil
			}
			if ed.TakeSuspend() {
				if err := t.Suspend(); err != nil {
					return err
				}
			}
			if wait := frameTime - time.Since(drawn); wait > 0 {
				if due == nil {
					due = time.After(wait)
				}
				continue
			}
		case <-due:
		}
		due = nil
		draw(t.Screen(), ed)
		if err := t.Flush(); err != nil {
			return err
		}
		drawn = time.Now()
	}
}

func handle(t *term.Terminal, ed *editor.Editor, ev term.Event) {
	switch ev := ev.(type) {
	case term.ResizeEvent:
		t.Resize(ev.W, ev.H)
	case term.KeyEvent:
		ed.HandleKey(ev)
	case term.PasteEvent:
		ed.HandlePaste(string(ev))
	}
}
