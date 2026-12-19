package term

import (
	"errors"
	"os"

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
}

func newInput(f *os.File) (input, error) {
	r, w, err := os.Pipe()
	return input{f, r, w}, err
}

// Read waits for something to read, or for interrupt. It uses select since
// poll does not work on terminals on every macOS.
func (in input) Read(p []byte) (int, error) {
	tty, wake := int(in.File.Fd()), int(in.wake.Fd())
	for {
		var set unix.FdSet
		set.Set(tty)
		set.Set(wake)
		_, err := unix.Select(max(tty, wake)+1, &set, nil, nil, nil)
		switch {
		case errors.Is(err, unix.EINTR):
		case err != nil:
			return 0, err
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
func (in input) rearm() { _, _ = in.wake.Read(make([]byte, 1)) }

// release closes the pipe, and not the terminal.
func (in input) release() {
	in.wake.Close()
	in.waker.Close()
}
