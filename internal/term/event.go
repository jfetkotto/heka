package term

import (
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
)

// Event is a KeyEvent, PasteEvent, MouseEvent, ResizeEvent, FocusEvent or
// GraphicsEvent.
type Event interface{ event() }

// KeyEvent is a key press, or a repeat of one held down.
type KeyEvent struct {
	Key
	Text string // what it types, if anything
}

// PasteEvent is text pasted through the terminal. Its lines end in "\n".
type PasteEvent string

// ResizeEvent gives the size of the terminal, at the start and whenever it
// changes. Terminal.Resize has to be called with it.
type ResizeEvent struct{ W, H int }

// FocusEvent says whether the terminal's window now has the focus.
type FocusEvent bool

// GraphicsEvent comes when more is known about the terminal, which can be after
// the first frame. Screen.SetGraphics has to be called with it.
type GraphicsEvent Graphics

// MouseEvent is something done with the mouse at a cell.
type MouseEvent struct {
	X, Y   int
	Action MouseAction
	Button MouseButton // for all but the wheel
	Mod    Mod
}

type MouseAction uint8

const (
	MousePress MouseAction = iota
	MouseRelease
	MouseDrag
	WheelUp
	WheelDown
)

type MouseButton uint8

const (
	LeftButton MouseButton = iota
	MiddleButton
	RightButton
)

func (KeyEvent) event()      {}
func (PasteEvent) event()    {}
func (ResizeEvent) event()   {}
func (FocusEvent) event()    {}
func (MouseEvent) event()    {}
func (GraphicsEvent) event() {}

// newlines makes the line endings of pasted text plain: most terminals send
// a return for each, as if it had been typed.
var newlines = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// translate returns our event for one of ultraviolet's. ok is false for those
// there is no use for.
func translate(ev uv.Event) (out Event, ok bool) {
	switch ev := ev.(type) {
	case uv.KeyPressEvent:
		k, txt, ok := fromUV(uv.Key(ev))
		return KeyEvent{k, txt}, ok
	case uv.PasteEvent:
		return PasteEvent(newlines.Replace(ev.Content)), true
	case uv.WindowSizeEvent:
		return ResizeEvent{ev.Width, ev.Height}, true
	case uv.FocusEvent:
		return FocusEvent(true), true
	case uv.BlurEvent:
		return FocusEvent(false), true
	case uv.MouseClickEvent:
		return mouse(uv.Mouse(ev), MousePress)
	case uv.MouseReleaseEvent:
		return mouse(uv.Mouse(ev), MouseRelease)
	case uv.MouseMotionEvent:
		return mouse(uv.Mouse(ev), MouseDrag)
	case uv.MouseWheelEvent:
		switch ev.Button {
		case uv.MouseWheelUp:
			return mouse(uv.Mouse(ev), WheelUp)
		case uv.MouseWheelDown:
			return mouse(uv.Mouse(ev), WheelDown)
		}
	}
	return nil, false
}

func mouse(m uv.Mouse, a MouseAction) (Event, bool) {
	out := MouseEvent{X: m.X, Y: m.Y, Action: a}
	for to, from := range map[Mod]uv.KeyMod{Shift: uv.ModShift, Alt: uv.ModAlt | uv.ModMeta, Ctrl: uv.ModCtrl} {
		if m.Mod&from != 0 {
			out.Mod |= to
		}
	}
	switch m.Button {
	case uv.MouseLeft:
	case uv.MouseMiddle:
		out.Button = MiddleButton
	case uv.MouseRight:
		out.Button = RightButton
	case uv.MouseNone:
		// Old mouse reports do not say which button was let go.
		return out, a == MouseRelease
	default:
		return out, a == WheelUp || a == WheelDown
	}
	return out, true
}
