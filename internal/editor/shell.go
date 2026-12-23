package editor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/worker"
)

// shellLimit is how long a command that gives text to heka can take. One that takes
// longer is for :!, which gives it the terminal.
const (
	shellLimit  = 30 * time.Second
	maxShellOut = 64 << 20 // bytes
)

// shellRun is a command whose output heka waits for.
type shellRun struct {
	what string
	stop context.CancelFunc
	done chan struct{} // closed when it has ended
}

// shell returns the program that runs a command line, as vim has it.
func shell() string {
	if s := os.Getenv("SHELL"); s != "" {
		return s
	}
	return "/bin/sh"
}

// expandFile puts the path of the file in view in place of each %, as vim does. \% is a %.
func (e *Editor) expandFile(line string) (string, error) {
	var sb strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line) && line[i+1] == '%':
			sb.WriteByte('%')
			i++
		case line[i] == '%':
			path := e.view.doc.path
			if path == "" {
				return "", errors.New("% is the file in view, and this has none: \\% is a %")
			}
			q, err := shellQuote(path)
			if err != nil {
				return "", err
			}
			sb.WriteString(q)
		default:
			sb.WriteByte(line[i])
		}
	}
	return sb.String(), nil
}

// shellQuote returns a path as it is written for a shell, which can be fish, where only
// ' and \ mean something between single quotes.
func shellQuote(s string) (string, error) {
	plain := strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("/._-+,:@", r))
	}) < 0
	switch {
	case plain:
		return s, nil
	case strings.ContainsAny(s, `'\`):
		return "", fmt.Errorf("%s cannot be given to a shell as it is", s)
	}
	return "'" + s + "'", nil
}

// shellTyped gives the terminal to a command, as :! does in vim.
func (e *Editor) shellTyped(line string) error {
	line = strings.TrimSpace(line)
	if line == "" {
		return errors.New("which command? As in :!make")
	}
	line, err := e.expandFile(line)
	if err != nil {
		return err
	}
	e.terminalRun = &TerminalRun{exec.Command(shell(), "-c", line), "!" + line}
	return nil
}

// runShell runs a command once for each input, on another goroutine, and gives what they
// wrote to done, if all went well.
func (e *Editor) runShell(line string, inputs []string, done func(outs []string)) error {
	if r := e.shellRun; r != nil {
		return fmt.Errorf("%s is still running: :shell-stop stops it", r.what)
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return errors.New("which command?")
	}
	line, err := e.expandFile(line)
	if err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(context.Background(), shellLimit)
	r := &shellRun{what: line, stop: stop, done: make(chan struct{})}
	e.shellRun = r
	e.say("%s…", line)
	messages, sh := e.messages, shell()
	worker.Go(func() {
		defer stop()
		defer close(r.done)
		m := shellDone{run: r, done: done}
		for _, in := range inputs {
			var out, said bytes.Buffer
			cmd := exec.CommandContext(ctx, sh, "-c", line)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(in), &limited{&out, maxShellOut}, &limited{&said, 64 << 10}
			cmd.WaitDelay = time.Second
			if err := runWhole(ctx, cmd); err != nil {
				m.err = shellError(ctx, line, err, said.String())
				break
			}
			s, _ := charset.Decode(out.String())
			m.outs = append(m.outs, s)
		}
		messages <- m
	})
	return nil
}

// runWhole runs a command that ends, with all that it has started, once the context does. It
// has no terminal: what it would ask or draw there would be in the middle of the editor.
func runWhole(ctx context.Context, cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM); !errors.Is(err, syscall.ESRCH) {
			return err
		}
		return os.ErrProcessDone
	}
	err := cmd.Run()
	if ctx.Err() != nil && cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // for what did not listen, if anything
	}
	return err
}

// stopShell stops the command whose output is waited for.
func (e *Editor) stopShell() error {
	if e.shellRun == nil {
		return errors.New("no command is running")
	}
	e.shellRun.stop()
	return nil
}

// StopShell does that when heka ends, which nothing it has started is to outlive.
func (e *Editor) StopShell() {
	r := e.shellRun
	if r == nil {
		return
	}
	r.stop()
	select {
	case <-r.done:
	case <-time.After(3 * time.Second):
	}
}

// shellError says why a command did not give anything, with the first thing it said.
func shellError(ctx context.Context, line string, err error, said string) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%s took more than %v: :!%s gives it the terminal", line, shellLimit, line)
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%s: stopped", line)
	}
	first, _, _ := strings.Cut(strings.TrimSpace(said), "\n")
	if first != "" {
		return fmt.Errorf("%s: %s", line, first)
	}
	return fmt.Errorf("%s: %w", line, err)
}

// limited is a writer that takes no more than so many bytes.
type limited struct {
	w    io.Writer
	left int
}

func (l *limited) Write(p []byte) (int, error) {
	if len(p) > l.left {
		return 0, errors.New("it gave more than heka takes")
	}
	l.left -= len(p)
	return l.w.Write(p)
}

type shellDone struct {
	run  *shellRun
	outs []string
	err  error
	done func([]string)
}

func (m shellDone) apply(e *Editor) {
	if e.shellRun == m.run {
		e.shellRun = nil
	}
	if m.err != nil {
		e.fail(m.err)
		return
	}
	m.done(m.outs)
}

// putHere returns what puts output in where the selection is now, once there is some. f makes
// the change, and selects it. But if the user has gone on by then, their mode and their
// selection stay: what they type next is not meant for the output.
func (e *Editor) putHere(f func(outs []string)) func(outs []string) {
	d, version, mode, sel := e.view.doc, e.view.doc.version, e.mode, e.view.sel
	return func(outs []string) {
		v := e.view
		if v.doc != d || d.version != version {
			e.fail(errors.New("the text changed while the command ran, so its output is not put in"))
			return
		}
		waited := e.idle() && e.mode == mode && v.sel.Equal(sel)
		old, now, nowMode, count, top := d.text, v.sel, e.mode, e.count, v.top
		d.history.Checkpoint() // it is a step of its own, also in insert mode
		e.setSelection(v, sel)
		f(outs)
		d.history.Checkpoint()
		if !waited {
			follow := follower(old, d.text, d.TabWidth())
			e.mode, e.count, v.top = nowMode, count, d.text.Line(follow(old.LineStart(top)))
			e.setSelection(v, now.Transform(func(r edit.Range) edit.Range {
				return edit.Range{Anchor: follow(r.Anchor), Head: follow(r.Head)}
			}))
		}
		e.settle()
	}
}

// canChange returns an error if the view's document is not to be changed.
func (e *Editor) canChange() error {
	switch d := e.view.doc; {
	case d.fixed:
		return errFixed
	case d.hex != nil:
		return errInHex
	}
	return nil
}

// readCommand puts what a command writes below the lines of each selection.
func (e *Editor) readCommand(line string) error {
	if err := e.canChange(); err != nil {
		return err
	}
	return e.runShell(line, []string{""}, e.putHere(func(outs []string) { e.putBelow(outs[0], strings.TrimSpace(line)) }))
}

// pipe has each selection go through a command, and puts what it writes in its place.
func (e *Editor) pipe(line string) error {
	if err := e.canChange(); err != nil {
		return err
	}
	v := e.view
	var inputs []string
	for _, r := range v.sel.Ranges() {
		inputs = append(inputs, v.doc.text.Text(r.From(), r.To()))
	}
	return e.runShell(line, inputs, e.putHere(func(outs []string) {
		d := e.view.doc
		e.change(func(i int, r edit.Range) (edit.Change, func(int) edit.Range) {
			s := d.withEnds(outs[i])
			switch in := inputs[i]; {
			case endsLine(in) && s != "" && !endsLine(s):
				s += d.eol // whole lines stay so
			case !endsLine(in) && strings.Count(s, "\n") == 1 && endsLine(s):
				s = strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r") // as echo ends any
			}
			return edit.Change{From: r.From(), To: r.To(), Text: s}, func(at int) edit.Range {
				return directed(edit.Range{Anchor: at, Head: at + len(s)}, r)
			}
		})
		e.mode = Normal
		e.say("%s: done", strings.TrimSpace(line))
	}))
}

// promptPipe asks for a command for the selections to go through.
func (e *Editor) promptPipe() {
	e.prompt = &Prompt{Label: "pipe:", done: func(line string) { e.fail(e.pipe(line)) }}
	e.prompt.refresh()
}
