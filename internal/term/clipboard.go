package term

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// ErrNoClipboard is returned when there is no way to read the clipboard.
var ErrNoClipboard = errors.New("the clipboard cannot be read here")

// Clipboard is the system's clipboard. Over ssh that is the one of the
// computer the user sits at, which only the terminal can reach: it can be
// written there but not read, since terminals do not let programs do so
// without asking.
type Clipboard struct {
	copy, paste []string                // commands, or nil
	escape      func(text string) error // asks the terminal to copy
}

// clipboardTimeout is how long the commands can take. They are quick, unless
// the display they were to talk to has gone.
const clipboardTimeout = 2 * time.Second

// clipboardLeft is how long to wait for what a command left behind to let go of its output.
const clipboardLeft = 100 * time.Millisecond

// Clipboard returns the clipboard to use from this terminal.
func (t *Terminal) Clipboard() *Clipboard {
	return newClipboard(os.Getenv, func(name string) bool {
		_, err := exec.LookPath(name)
		return err == nil
	}, func(text string) error {
		_, err := t.out.Write([]byte(ansi.SetSystemClipboard(text)))
		return err
	})
}

// ClipboardTool returns the program that the clipboard is reached with, or "" if only the
// terminal can, which is for writing.
func ClipboardTool() string {
	c := newClipboard(os.Getenv, func(name string) bool {
		_, err := exec.LookPath(name)
		return err == nil
	}, nil)
	if c.copy == nil {
		return ""
	}
	return c.copy[0]
}

func newClipboard(getenv func(string) string, has func(string) bool, escape func(string) error) *Clipboard {
	c := &Clipboard{escape: escape}
	if getenv("SSH_CONNECTION") != "" || getenv("SSH_TTY") != "" {
		return c
	}
	for _, tool := range []struct {
		env         string // must be set for the tool to work
		copy, paste []string
	}{
		{"", []string{"pbcopy"}, []string{"pbpaste"}},
		{"WAYLAND_DISPLAY", []string{"wl-copy"}, []string{"wl-paste", "--no-newline"}},
		{"DISPLAY", []string{"xclip", "-in", "-selection", "clipboard"}, []string{"xclip", "-out", "-selection", "clipboard"}},
		{"DISPLAY", []string{"xsel", "--input", "--clipboard"}, []string{"xsel", "--output", "--clipboard"}},
	} {
		if (tool.env == "" || getenv(tool.env) != "") && has(tool.copy[0]) && has(tool.paste[0]) {
			c.copy, c.paste = tool.copy, tool.paste
			break
		}
	}
	return c
}

// Waits reports whether there is a program to wait for. If not, nothing here takes long,
// but it is only for the goroutine that writes to the terminal.
func (c *Clipboard) Waits() bool { return c.copy != nil }

// Copy puts text on the clipboard.
func (c *Clipboard) Copy(text string) error {
	if c.copy == nil {
		return c.escape(text)
	}
	// xclip stays behind to serve the text, and would hold a pipe for its output open.
	return runClipboard(c.copy, strings.NewReader(text), nil)
}

// Paste returns the text on the clipboard, or ErrNoClipboard.
func (c *Clipboard) Paste() (string, error) {
	if c.paste == nil {
		return "", ErrNoClipboard
	}
	var out bytes.Buffer
	err := runClipboard(c.paste, nil, &out)
	return out.String(), err
}

// runClipboard runs a command. If there was no time for it to end, the error is
// context.DeadlineExceeded.
func runClipboard(argv []string, in io.Reader, out io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), clipboardTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	// Without a UTF-8 locale, pbcopy and pbpaste mangle all but ASCII.
	cmd.Env = append(os.Environ(), "LC_CTYPE=UTF-8")
	cmd.Stdin, cmd.Stdout = in, out
	cmd.WaitDelay = clipboardLeft
	err := cmd.Run()
	switch {
	case errors.Is(err, exec.ErrWaitDelay):
		return nil // the command itself is done
	case err != nil && ctx.Err() != nil:
		return ctx.Err()
	}
	return err
}
