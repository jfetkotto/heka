// Package ui puts the editor on the terminal.
package ui

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/jfetkotto/heka/internal/config"
	"github.com/jfetkotto/heka/internal/editor"
	"github.com/jfetkotto/heka/internal/git"
	"github.com/jfetkotto/heka/internal/picker"
	"github.com/jfetkotto/heka/internal/state"
	"github.com/jfetkotto/heka/internal/term"
	"github.com/jfetkotto/heka/internal/worker"
)

const (
	// frameTime is the least time between two frames. Keys that come quicker,
	// as when one is held down, share a frame.
	frameTime = 8 * time.Millisecond
	// recoveryTime is the most that can be lost if the process is killed.
	recoveryTime = time.Second
)

// Run edits the files until the user quits.
func Run(paths []string) error {
	if len(paths) == 0 && term.Piped() {
		return errors.New("text from a pipe cannot be shown: write it to a file, and open that")
	}
	return RunWith(func(ed *editor.Editor) error { return openAll(ed, paths) })
}

// RunWith edits what a function opens, until the user quits.
func RunWith(open func(*editor.Editor) error) (err error) {
	dir, cfgErr := config.Dir()
	cfg, langs := config.Default(), config.DefaultLanguages()
	if cfgErr == nil {
		var err error
		cfg, cfgErr = config.Load(dir)
		if err := editor.CheckAliases(cfg.Editor.Git.Aliases); err != nil {
			cfgErr = errors.Join(cfgErr, fmt.Errorf("config.toml: %w", err))
		}
		if err := git.Trust(cfg.Editor.Git.TrustedRepositories); err != nil {
			cfgErr = errors.Join(cfgErr, fmt.Errorf("config.toml: %w", err))
		}
		langs, err = config.LoadLanguages(dir)
		cfgErr = errors.Join(cfgErr, err)
	}
	snippets, err := loadSnippets(dir)
	cfgErr = errors.Join(cfgErr, err)
	themes := &themes{dir: dir, editor: cfg.Editor}
	if err := themes.Use(cfg.Theme); err != nil {
		cfgErr = errors.Join(cfgErr, err)
		if err := themes.Use(config.Default().Theme); err != nil {
			return err // it comes with heka
		}
	} else if themes.wrong != nil {
		cfgErr = errors.Join(cfgErr, fmt.Errorf("config.toml: %w", themes.wrong))
	}
	var store *state.Store
	if dir, err := state.DefaultDir(); err == nil {
		store = state.Open(dir)
		defer store.Close()
	}

	// Raised in loop, for what is deferred here to be done after a panic elsewhere too.
	panics := make(chan *worker.Panic, 1)
	defer worker.Handle(func(p *worker.Panic) {
		select {
		case panics <- p:
		default: // one is enough
		}
	})()

	// After the terminal is as it was, so that nobody looks at a screen that does
	// nothing while a server takes its time.
	var ed *editor.Editor
	defer func() {
		if ed != nil {
			ed.StopShell()
			ed.StopServers()
		}
	}()

	// SIGHUP is what a dropped connection gives. It can come more than once, so they are taken
	// for as long as the terminal is not as it was and changes are being kept.
	end := make(chan os.Signal, 1)
	signal.Notify(end, syscall.SIGHUP, syscall.SIGTERM)
	defer signal.Stop(end)
	// This one also comes from ctrl-c, while a program has the terminal.
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, syscall.SIGINT)
	defer signal.Stop(interrupted)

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

	ed = editor.New(t.Clipboard(), store, settings{themes}.options(cfg.Editor, langs, snippets))
	// Whatever else ends this, a panic included, must not lose changes.
	defer func() {
		if ed.Quit() {
			ed.Close()
		} else {
			ed.KeepRecovery()
			keepSession(ed)
		}
		if store != nil {
			store.Sync() // before anything that a dead terminal could hold up
		}
	}()
	// The terminal tells its size once it is asked for events, which is late for what
	// depends on how much room there is.
	if w, h, err := term.Size(os.Stdout); err == nil && h > 1 {
		ed.Resize(w, h-1)
	}
	if err := open(ed); err != nil {
		return err
	}
	if cfgErr != nil {
		ed.Fail(cfgErr)
	}
	return loop(t, ed, themes, end, interrupted, panics)
}

// keepSession keeps what is open when heka is ended by something else. After a panic that
// may be in no state for it, and then the last time has to do.
func keepSession(ed *editor.Editor) {
	defer func() { _ = recover() }()
	ed.KeepSession()
}

// Sessions returns the sessions there are, those of the project here first.
func Sessions() ([]*state.Session, error) {
	dir, err := state.DefaultDir()
	if err != nil {
		return nil, err
	}
	cfg := config.Default()
	if dir, err := config.Dir(); err == nil {
		if c, err := config.Load(dir); err == nil {
			cfg = c
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	store := state.Open(dir)
	defer store.Close()
	return store.Sessions(picker.Root(wd, cfg.Editor.ProjectMarkers)), nil
}

// themes has the look in use, and lets the editor choose another.
type themes struct {
	dir     string
	editor  config.Editor
	current string
	look    *look
	wrong   error // in the settings, for the theme in use
}

func (t *themes) Names() []string { return config.Themes(t.dir) }

func (t *themes) Current() string { return t.current }

func (t *themes) Use(name string) error {
	if name == "" {
		return errors.New("which theme?")
	}
	theme, err := config.LoadTheme(t.dir, name)
	if err != nil {
		return err
	}
	t.current, t.look, t.wrong = name, newLook(theme, t.editor), t.editor.CheckTheme(theme)
	return nil
}

// Colours returns all names that the settings can have for a colour.
func (t *themes) Colours() []editor.ColourGroup {
	const messages = "Messages, in every theme"
	palette, scopes, terminal := t.look.theme.Names()
	var out []editor.ColourGroup
	for _, g := range []struct {
		title string
		names []string
	}{
		{messages, config.Messages},
		{"Palette of this theme", palette},
		{"Scopes, which most themes have", scopes},
		{"Terminal", terminal},
	} {
		group := editor.ColourGroup{Title: g.title}
		for _, name := range g.names {
			if g.title != messages && slices.Contains(config.Messages, name) {
				continue // a theme can have one of its own by that name, which the settings do not get
			}
			if c, ok := t.look.colour(name); ok && c != 0 {
				group.Colours = append(group.Colours, editor.NamedColour{Name: name, Value: valueOf(c)})
			}
		}
		out = append(out, group)
	}
	return out
}

// valueOf says what a colour is.
func valueOf(c term.Color) string {
	if r, g, b, ok := c.RGB(); ok {
		return fmt.Sprintf("#%02x%02x%02x", r, g, b)
	}
	return fmt.Sprintf("terminal %d", uint8(c))
}

func (t *themes) Save() error { return config.SetTheme(t.dir, t.current) }

// openAll opens the files and shows the first of them.
func openAll(ed *editor.Editor, paths []string) error {
	if len(paths) == 0 {
		ed.KeepsSession()
		ed.RestoreScratch()
		ed.ShowStart()
	}
	for _, p := range paths {
		if err := ed.Open(p); err != nil {
			return err
		}
	}
	var err error
	if len(paths) > 1 {
		err = ed.Open(paths[0])
	}
	ed.ClearJumps() // nobody has gone anywhere yet
	return err
}

func loop(t *term.Terminal, ed *editor.Editor, themes *themes, end, interrupted <-chan os.Signal, panics <-chan *worker.Panic) error {
	var drawn time.Time
	var due, keep <-chan time.Time // set when there is something to do later
	keepLater := func() {
		if keep == nil && (ed.NeedsRecovery() || ed.SessionChanged()) {
			keep = time.After(recoveryTime)
		}
	}
	for {
		select {
		case s := <-end:
			return endedBy(s)
		case s := <-interrupted:
			return endedBy(s)
		case p := <-panics:
			panic(p)
		case ev := <-t.Events():
			handle(t, ed, themes.look, ev)
			if ed.Quit() {
				return nil
			}
			if ed.TakeSuspend() {
				ed.KeepRecovery()
				stopped, err := t.Suspend()
				if err != nil {
					return err
				}
				if !stopped {
					ed.Fail(errors.New("heka cannot be suspended here: there is no shell to go on with it"))
				}
			}
			if err := lendTerminal(t, ed, interrupted); err != nil {
				return err
			}
			keepLater()
			if wait := frameTime - time.Since(drawn); wait > 0 {
				if due == nil {
					due = time.After(wait)
				}
				continue
			}
		case m := <-ed.Messages():
			// A server can have something to say about each file of a project, and
			// all of that can share a frame.
			for more, began := true, time.Now(); more; {
				ed.Handle(m)
				select {
				case m = <-ed.Messages():
					more = time.Since(began) < frameTime
					if !more {
						ed.Handle(m)
					}
				default:
					more = false
				}
			}
			if err := lendTerminal(t, ed, interrupted); err != nil {
				return err
			}
			keepLater() // what a command or a server changes counts as much as what is typed
		case <-keep:
			keep = nil
			if ed.KeepRecovery() {
				keep = time.After(recoveryTime) // to see whether it is written
			}
			ed.KeepSession()
		case <-due:
		}
		due = nil
		draw(t.Screen(), ed, themes.look)
		if err := t.Flush(); err != nil {
			return err
		}
		drawn = time.Now()
	}
}

func endedBy(s os.Signal) error {
	return fmt.Errorf("ended by a signal (%v): changes that were not written can be recovered", s)
}

// lendTerminal runs the command that is to have the terminal, if there is one. What interrupts that
// is not for heka.
func lendTerminal(t *term.Terminal, ed *editor.Editor, interrupted <-chan os.Signal) error {
	r := ed.TakeTerminalRun()
	if r == nil {
		return nil
	}
	ed.KeepRecovery()
	failed, err := t.Run(r.Cmd)
	if err != nil {
		return err
	}
	select {
	case <-interrupted:
	default:
	}
	ed.RanIn(r, failed)
	return nil
}

func handle(t *term.Terminal, ed *editor.Editor, l *look, ev term.Event) {
	switch ev := ev.(type) {
	case term.ResizeEvent:
		t.Resize(ev.W, ev.H)
	case term.GraphicsEvent:
		t.Screen().SetGraphics(term.Graphics(ev))
	case term.KeyEvent:
		ed.HandleKey(ev)
	case term.MouseEvent:
		if ev.Y == 0 && ev.Action == term.MousePress && ev.Button == term.LeftButton {
			if d := l.tabAt(ev.X); d != nil {
				ed.PressTab(d)
				return
			}
		}
		ed.HandleMouse(ev)
	case term.FocusEvent:
		if ev {
			ed.Focus()
		}
	case term.PasteEvent:
		ed.HandlePaste(string(ev))
	}
}
