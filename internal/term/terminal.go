// Package term is the terminal: what is typed into it and what is shown on
// it. It is the only package that knows about ultraviolet, which has no
// stable releases yet.
package term

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Terminal is the terminal heka runs in. All its methods are for the one
// goroutine that owns it.
type Terminal struct {
	in     *uv.Terminal // reads events; its own screen is not used
	input  input        // what it reads them from
	out    compatTerminal
	env    uv.Environ
	events chan Event
	quit   chan struct{}
	// graphemes is set when the terminal says it measures text by graphemes
	// as we do, and not by characters. Events arrive on another goroutine.
	graphemes atomic.Bool

	screen  *Screen
	painter painter
	images  imagePainter
	shape   CursorShape // the last that was asked for
	running bool
	// answered has something once the terminal has answered all that start asked it.
	answered chan struct{}
}

// The modes to set while running, in order. ansi has no name for pushing the
// keyboard mode with the flags we want, which are to tell apart keys that old
// terminals send alike, and to give the shifted character of a key.
var enterModes = ansi.SetModeAltScreenSaveCursor +
	ansi.HideCursor +
	ansi.SetModeBracketedPaste +
	ansi.SetModeFocusEvent +
	ansi.SetModeMouseButtonEvent + ansi.SetModeMouseExtSgr +
	ansi.PushKittyKeyboard(ansi.KittyDisambiguateEscapeCodes|ansi.KittyReportAlternateKeys)

var leaveModes = ansi.PopKittyKeyboard(1) +
	ansi.ResetModeMouseExtSgr + ansi.ResetModeMouseButtonEvent +
	ansi.ResetModeFocusEvent +
	ansi.ResetModeBracketedPaste +
	ansi.SetCursorStyle(0) +
	ansi.ResetModeAltScreenSaveCursor +
	ansi.ShowCursor

// Open takes over the terminal. Close must be called to give it back, also
// after a panic.
func Open() (*Terminal, error) {
	if !IsTerminal(os.Stdout) {
		return nil, errors.New("there is no terminal to draw on: the output goes somewhere else")
	}
	keys, err := openKeys()
	if err != nil {
		return nil, err
	}
	env := os.Environ()
	out := compatTerminal{os.Stdout}
	in, err := newInput(keys)
	if err != nil {
		return nil, err
	}
	t := &Terminal{
		in:     uv.NewTerminal(uv.NewConsole(in, out, env), nil),
		input:  in,
		out:    out,
		env:    env,
		events: make(chan Event),
		quit:   make(chan struct{}),
		screen: NewScreen(0, 0),

		answered: make(chan struct{}, 1),
	}
	if err := t.start(); err != nil {
		in.release()
		return nil, err
	}
	go t.pump()
	return t, nil
}

// pump passes events on until Close.
func (t *Terminal) pump() {
	var graphics graphicsState
	for {
		select {
		case <-t.quit:
			return
		case ev := <-t.in.Events():
			if m, ok := ev.(uv.ModeReportEvent); ok && m.Mode == ansi.ModeUnicodeCore {
				// The same test ultraviolet makes before it turns it on.
				t.graphemes.Store(m.Value.IsSet() || m.Value == ansi.ModeReset)
				continue
			}
			if _, ok := ev.(uv.PrimaryDeviceAttributesEvent); ok {
				select {
				case t.answered <- struct{}{}:
				default:
				}
				continue
			}
			out, ok := t.input.event(ev)
			if graphics.update(ev) {
				out, ok = GraphicsEvent(graphics.Graphics), true
			}
			if ok {
				select {
				case t.events <- out:
				case <-t.quit:
					return
				}
			}
		}
	}
}

func (t *Terminal) start() error {
	select {
	case <-t.answered: // which came too late the last time
	default:
	}
	// ultraviolet has a screen of its own, which is not used. When it starts again that moves the
	// cursor to where it thinks it is, and the shell would write over what the last program left.
	if _, err := t.out.Write([]byte(ansi.SaveCursor)); err != nil {
		return err
	}
	if err := t.in.Start(); err != nil {
		return err
	}
	t.running = true
	// The question comes before the first frame, which covers it in a terminal
	// that shows what it does not know. All know the last one.
	if _, err := t.out.Write([]byte(ansi.RestoreCursor + enterModes + queryGraphics + ansi.RequestPrimaryDeviceAttributes)); err != nil {
		t.stop()
		return err
	}
	t.shape = HiddenCursor
	t.painter = newPainter(t.env, colorprofile.Detect(t.out, t.env))
	return nil
}

func (t *Terminal) stop() error {
	if !t.running {
		return nil
	}
	t.running = false
	var b bytes.Buffer
	t.images.clear(&b)
	b.WriteString(leaveModes)
	_, err := t.out.Write(b.Bytes())
	if err == nil {
		t.awaitAnswers()
	}
	if e := t.in.Stop(); err == nil {
		err = e
	}
	// Wait for its goroutines, which read fields that a later Start sets
	// again. The error is only that reading was interrupted.
	t.input.interrupt()
	_ = t.in.Wait()
	t.input.rearm()
	return err
}

// answerLimit is how long to wait for the answers of a terminal that is given back. Over a slow
// connection they take a while, and one that gives none is rare.
const answerLimit = 500 * time.Millisecond

// awaitAnswers waits for what the terminal still has to say of itself. After this it would go to the
// shell, which would take it for typed.
func (t *Terminal) awaitAnswers() {
	late := time.After(answerLimit)
	for {
		select {
		case <-t.answered:
			return
		case <-t.events: // nobody else takes them now
		case <-late:
			return
		}
	}
}

// Close gives the terminal back as it was. It can be called more than once.
func (t *Terminal) Close() error {
	select {
	case <-t.quit:
		return nil
	default:
	}
	err := t.stop()
	close(t.quit)
	t.input.release()
	return err
}

// Events returns the channel that events arrive on. The first is a
// ResizeEvent.
func (t *Terminal) Events() <-chan Event { return t.events }

// Screen returns the screen to draw the next frame in.
func (t *Terminal) Screen() *Screen { return t.screen }

// Resize makes the screen fit a ResizeEvent. It is blank afterwards.
func (t *Terminal) Resize(w, h int) {
	t.screen.resize(w, h)
	t.painter.resize(t.screen.w, t.screen.h)
}

// Flush shows what has been drawn in the screen, by sending what is different
// from the last time.
func (t *Terminal) Flush() error {
	t.painter.rend.SetGraphemeWidth(t.graphemes.Load())
	frame := t.painter.paint(t.screen)
	var images bytes.Buffer
	t.images.paint(&images, t.screen.visibleImage(), len(frame) > 0)
	if len(frame) == 0 && images.Len() == 0 && t.screen.cursor.Shape == t.shape {
		return nil
	}
	var b bytes.Buffer
	b.WriteString(ansi.SetModeSynchronizedOutput)
	b.WriteString(ansi.HideCursor)
	b.Write(frame)
	b.Write(images.Bytes())
	if shape := t.screen.cursor.Shape; shape != HiddenCursor {
		if shape != t.shape {
			b.WriteString(ansi.SetCursorStyle(map[CursorShape]int{BlockCursor: 2, UnderlineCursor: 4, BarCursor: 6}[shape]))
		}
		b.WriteString(ansi.ShowCursor)
	}
	t.shape = t.screen.cursor.Shape
	b.WriteString(ansi.ResetModeSynchronizedOutput)
	_, err := t.out.Write(b.Bytes())
	return err
}

// Redraw makes the next Flush draw everything again, for when something else
// has written to the terminal.
func (t *Terminal) Redraw() { t.painter.redraw() }

// Suspend gives the terminal back and stops the process, as ctrl-z does in
// other programs. It returns when the process is continued. stopped is false if it was
// not stopped: the system does not do that if there is no shell to continue it.
func (t *Terminal) Suspend() (stopped bool, err error) {
	if err := t.stop(); err != nil {
		return false, err
	}
	cont := make(chan os.Signal, 1)
	signal.Notify(cont, syscall.SIGCONT)
	defer signal.Stop(cont)
	// The whole group, so that the shell sees the job stop.
	if err := syscall.Kill(0, syscall.SIGTSTP); err != nil {
		return false, fmt.Errorf("suspending: %w", err)
	}
	stopped = continued(cont)
	if err := t.start(); err != nil {
		return stopped, err
	}
	t.painter.resize(t.screen.w, t.screen.h)
	return stopped, nil
}

// continued waits for a process that is about to be stopped to go on again. It returns false
// if it goes on without having been stopped.
func continued(cont <-chan os.Signal) bool {
	// The clock goes on while it is stopped, so the first wait can be over at once
	// afterwards, before the signal is seen. The others are not.
	for range 4 {
		select {
		case <-cont:
			return true
		case <-time.After(50 * time.Millisecond):
		}
	}
	return false
}

// Run gives the terminal to a program until that ends and the user has seen what it left
// there. The error of the program is failed.
func (t *Terminal) Run(cmd *exec.Cmd) (failed, err error) {
	if err := t.stop(); err != nil {
		return nil, err
	}
	// ctrl-c is for the program, but goes to all that share the terminal. Ignoring the
	// signals would have the program ignore them too.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGQUIT)
	defer signal.Stop(signals)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = t.input.File, t.out.f, t.out.f
	// The line can still have what the last program left to say.
	fmt.Fprintf(t.out, "\r%s$ %s\r\n", ansi.EraseLineRight, harmless(strings.Join(cmd.Args, " ")))
	failed = cmd.Run()
	if failed != nil {
		fmt.Fprintf(t.out, "\r\n%v", failed)
	}
	fmt.Fprint(t.out, "\r\npress enter to go back to heka ")
	for b := make([]byte, 1); b[0] != '\n' && b[0] != '\r'; {
		if n, err := t.input.File.Read(b); n == 0 || err != nil {
			break
		}
	}
	if err := t.start(); err != nil {
		return failed, err
	}
	t.painter.resize(t.screen.w, t.screen.h)
	return failed, nil
}

// Harmless returns lines that do nothing to a terminal but to show, for what is said without a
// Screen. What a repository has can be in it, such as the name of a file.
func Harmless(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		cells := strings.Split(line, "\t")
		for j, c := range cells {
			cells[j] = harmless(c)
		}
		lines[i] = strings.Join(cells, "\t")
	}
	return strings.Join(lines, "\n")
}

// harmless does that for one line: names of files can have anything in them.
func harmless(s string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return utf8.RuneError
		}
		return c
	}, s) // which also takes what is no text for that rune
}

// painter turns frames into what to send to the terminal.
type painter struct {
	rend *uv.TerminalRenderer
	out  *bytes.Buffer // what rend writes to
	buf  *uv.RenderBuffer
	// shown is the last frame, to find what changed. nil if not known.
	shown  []Cell
	cursor Cursor
	styles map[Style]uv.Style
}

func newPainter(env []string, profile colorprofile.Profile) painter {
	p := painter{out: new(bytes.Buffer), styles: map[Style]uv.Style{}}
	p.rend = uv.NewTerminalRenderer(p.out, env)
	p.rend.SetColorProfile(profile)
	p.rend.SetFullscreen(true)
	p.rend.SetRelativeCursor(false)
	// Without this a scroll by one line sends the whole screen again.
	p.rend.SetScrollOptim(true)
	p.resize(0, 0)
	return p
}

func (p *painter) resize(w, h int) {
	p.buf = uv.NewRenderBuffer(w, h)
	p.rend.Resize(w, h)
	p.redraw()
}

func (p *painter) redraw() {
	p.shown = nil
	p.rend.Erase()
}

// paint returns what makes the terminal show s, which is nothing if it
// already does. The result is only good until the next call.
func (p *painter) paint(s *Screen) []byte {
	p.out.Reset()
	changed := len(p.shown) != len(s.cells)
	if changed {
		p.shown = make([]Cell, len(s.cells))
	}
	for i, c := range s.cells {
		if c == p.shown[i] {
			continue
		}
		p.shown[i] = c
		changed = true
		if c.Width == 0 {
			continue // drawn with the cell before it
		}
		style, ok := p.styles[c.Style]
		if !ok {
			style = c.Style.uv()
			p.styles[c.Style] = style
		}
		p.buf.SetCell(i%s.w, i/s.w, &uv.Cell{Content: c.Text, Width: c.Width, Style: style})
	}
	if !changed && s.cursor == p.cursor {
		return nil
	}
	p.cursor = s.cursor
	p.rend.Render(p.buf)
	if s.cursor.Shape != HiddenCursor {
		p.rend.MoveTo(s.cursor.X, s.cursor.Y)
	}
	_ = p.rend.Flush() // to a buffer, so it cannot fail
	return p.out.Bytes()
}
