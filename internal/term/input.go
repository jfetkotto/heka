package term

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"golang.org/x/sys/unix"
)

// errInterrupted is what input.Read returns after interrupt.
var errInterrupted = errors.New("reading was interrupted")

// input is the terminal as ultraviolet reads it. A read of it can be
// interrupted. ultraviolet sits in a plain read that its Stop does not end,
// so that without this a reader would be left behind at each suspend, and
// would take the first key typed after it.
type input struct {
	*os.File
	wake, waker *os.File // the ends of a pipe
	pastes      *pastes
}

// openKeys returns what keys are read from: the terminal itself if standard input is not
// one, as after a pipe or with xargs. Nobody typed what is there, and as keys it could run
// any command.
func openKeys() (*os.File, error) {
	if IsTerminal(os.Stdin) {
		return os.Stdin, nil
	}
	f, err := os.Open("/dev/tty")
	if err != nil {
		return nil, fmt.Errorf("there is no terminal to read keys from: %w", err)
	}
	return f, nil
}

// Piped reports whether there is text for heka in standard input, which it does not read.
func Piped() bool {
	info, err := os.Stdin.Stat()
	return err == nil && (info.Mode().IsRegular() || info.Mode()&(fs.ModeNamedPipe|fs.ModeSocket) != 0)
}

func newInput(f *os.File) (input, error) {
	r, w, err := os.Pipe()
	return input{f, r, w, &pastes{}}, err
}

// Read waits for something to read, or for interrupt. It has a number in place of what is pasted.
func (in input) Read(p []byte) (int, error) {
	for len(in.pastes.out) == 0 || in.pastes.unsure() {
		var limit time.Duration
		if in.pastes.unsure() {
			limit = uv.DefaultEventTimeout // as ultraviolet waits after an escape
		}
		n, err := in.read(p, limit)
		if err != nil {
			return 0, err
		}
		if n > 0 {
			in.pastes.take(p[:n])
		} else {
			in.pastes.settle()
		}
	}
	n := copy(p, in.pastes.out)
	in.pastes.out = in.pastes.out[n:]
	return n, nil
}

// event returns our event for one that ultraviolet makes of what Read gave it.
func (in input) event(ev uv.Event) (Event, bool) {
	if ev, ok := ev.(uv.PasteEvent); ok {
		return in.pastes.event(ev.Content)
	}
	return translate(ev)
}

// read is Read for what the terminal sends. It reads nothing if none comes in the limit, unless
// that is 0. It uses select since poll does not work on terminals on every macOS.
func (in input) read(p []byte, limit time.Duration) (int, error) {
	tty, wake := int(in.File.Fd()), int(in.wake.Fd())
	for {
		var set unix.FdSet
		set.Set(tty)
		set.Set(wake)
		var wait *unix.Timeval
		if limit > 0 {
			tv := unix.NsecToTimeval(limit.Nanoseconds())
			wait = &tv
		}
		n, err := unix.Select(max(tty, wake)+1, &set, nil, nil, wait)
		switch {
		case errors.Is(err, unix.EINTR):
		case err != nil:
			return 0, err
		case n == 0:
			return 0, nil
		case set.IsSet(wake):
			return 0, errInterrupted
		default:
			return in.File.Read(p)
		}
	}
}

// interrupt makes the read going on, and any after it, return an error.
func (in input) interrupt() { _, _ = in.waker.Write([]byte{0}) }

// rearm makes reading work again after one interrupt.
func (in input) rearm() {
	_, _ = in.wake.Read(make([]byte, 1))
	in.pastes.restart()
}

// release closes the pipe, and the terminal if it was opened for this.
func (in input) release() {
	in.wake.Close()
	in.waker.Close()
	if in.File != os.Stdin {
		in.File.Close()
	}
}
