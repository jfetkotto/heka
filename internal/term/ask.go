package term

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	xterm "github.com/charmbracelet/x/term"
	"golang.org/x/sys/unix"
)

// Answers are what a terminal says of itself.
type Answers struct {
	Answered bool // whether it said anything
	Images   bool // whether it shows them
	Keyboard bool // whether it tells all keys apart
}

var (
	attributes = regexp.MustCompile(`\x1b\[\?[0-9;]*c`)
	keyboard   = regexp.MustCompile(`\x1b\[\?[0-9]+u`)
)

// Ask finds out what the terminal can do, without an editor in it. It takes as long as the
// terminal does to answer, but not more than a second.
func Ask() (Answers, error) {
	in, out := os.Stdin, os.Stdout
	if !IsTerminal(in) || !IsTerminal(out) {
		return Answers{}, errors.New("not in a terminal")
	}
	old, err := xterm.MakeRaw(in.Fd())
	if err != nil {
		return Answers{}, err
	}
	defer func() { _ = xterm.Restore(in.Fd(), old) }()
	// On the other screen, as one that does not know a question can show it. All of them
	// know the last, so that there is nothing to wait for after its answer.
	fmt.Fprint(out, ansi.SetModeAltScreenSaveCursor, queryGraphics, "\x1b[?u\x1b[c")
	defer fmt.Fprint(out, ansi.ResetModeAltScreenSaveCursor)
	return answers(readUntil(in, attributes, time.Second)), nil
}

func answers(said []byte) Answers {
	return Answers{
		Answered: attributes.Match(said),
		Images:   bytes.Contains(said, fmt.Appendf(nil, "i=%d;OK", queryID)),
		Keyboard: keyboard.Match(said),
	}
}

// readUntil reads until something is there, or for so long.
func readUntil(f *os.File, end *regexp.Regexp, limit time.Duration) (said []byte) {
	fd, until := int(f.Fd()), time.Now().Add(limit)
	for !end.Match(said) {
		left := time.Until(until)
		if left <= 0 {
			break
		}
		var set unix.FdSet
		set.Set(fd)
		wait := unix.NsecToTimeval(left.Nanoseconds())
		n, err := unix.Select(fd+1, &set, nil, nil, &wait)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil || n == 0 {
			break
		}
		b := make([]byte, 256)
		if n, err = f.Read(b); err != nil {
			break
		}
		said = append(said, b[:n]...)
	}
	return said
}

// IsTerminal reports whether a file is one.
func IsTerminal(f *os.File) bool { return xterm.IsTerminal(f.Fd()) }

// Size returns the columns and rows of a terminal.
func Size(f *os.File) (w, h int, err error) { return xterm.GetSize(f.Fd()) }

// Colours returns how many colours heka uses in the terminal: 1<<24, 256, 16, or 0.
func Colours(f *os.File) int {
	switch colorprofile.Detect(f, os.Environ()) {
	case colorprofile.TrueColor:
		return 1 << 24
	case colorprofile.ANSI256:
		return 256
	case colorprofile.ANSI:
		return 16
	}
	return 0
}
