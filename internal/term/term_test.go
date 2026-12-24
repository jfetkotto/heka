package term

import (
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"charm.land/cvt"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	xterm "github.com/charmbracelet/x/term"
)

func TestScreenSet(t *testing.T) {
	for _, c := range []struct {
		name string
		draw func(s *Screen)
		want string
	}{
		{"text", func(s *Screen) { s.Text(1, 0, 6, "ab漢", Style{}) }, " ab漢"},
		{"text stops at the end", func(s *Screen) { s.Text(0, 0, 3, "abcdef", Style{}) }, "abc"},
		{"wide does not fit the end", func(s *Screen) { s.Text(0, 0, 4, "abc漢d", Style{}) }, "abc"},
		{"wide cut by the edge", func(s *Screen) { s.Text(0, 0, 6, "xxxxxx", Style{}); s.Set(5, 0, "漢", Style{}) }, "xxxxx"},
		{"wide cut by the left", func(s *Screen) { s.Text(0, 0, 6, "xxxxxx", Style{}); s.Set(-1, 0, "漢", Style{}) }, " xxxxx"},
		{"over the first half", func(s *Screen) { s.Set(1, 0, "漢", Style{}); s.Set(1, 0, "a", Style{}) }, " a"},
		{"over the second half", func(s *Screen) { s.Set(1, 0, "漢", Style{}); s.Set(2, 0, "a", Style{}) }, "  a"},
		{"wide over two wides", func(s *Screen) { s.Text(0, 0, 6, "漢字", Style{}); s.Set(1, 0, "語", Style{}) }, " 語"},
		{"off the screen", func(s *Screen) { s.Set(0, 5, "a", Style{}); s.Set(9, 0, "a", Style{}); s.Set(0, -1, "a", Style{}) }, ""},
		{"fill", func(s *Screen) { s.Text(0, 0, 6, "xxxxxx", Style{}); s.Fill(1, 0, 2, 1, Style{}) }, "x  xxx"},
		// Nothing in a file can send the terminal a command.
		{"control", func(s *Screen) { s.Text(0, 0, 6, "a\x1b[2J", Style{}) }, "a\ufffd[2J"},
		{"c1 control", func(s *Screen) { s.Text(0, 0, 6, "a\u009b2J", Style{}) }, "a\ufffd2J"},
		{"not utf-8", func(s *Screen) { s.Set(0, 0, "\xff", Style{}) }, "\ufffd"},
		{"lone mark", func(s *Screen) { s.Set(0, 0, "\u0301", Style{}); s.Set(1, 0, "a", Style{}) }, "\ufffda"},
	} {
		s := NewScreen(6, 1)
		c.draw(s)
		if got := strings.TrimSuffix(s.String(), "\n"); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		checkCells(t, s)
	}
}

// checkCells fails if a wide grapheme is not followed by the right cells.
func checkCells(t *testing.T, s *Screen) {
	t.Helper()
	w, h := s.Size()
	for y := range h {
		for x := 0; x < w; {
			c := s.Cell(x, y)
			if c.Width < 1 || x+c.Width > w {
				t.Fatalf("cell %d,%d is %+v", x, y, c)
			}
			for i := 1; i < c.Width; i++ {
				if r := s.Cell(x+i, y); r.Width != 0 || r.Text != "" {
					t.Fatalf("cell %d,%d is %+v, inside %q", x+i, y, r, c.Text)
				}
			}
			x += c.Width
		}
	}
}

func TestCursorOffScreen(t *testing.T) {
	s := NewScreen(3, 2)
	s.SetCursor(Cursor{2, 1, BarCursor})
	if s.Cursor() != (Cursor{2, 1, BarCursor}) {
		t.Error("cursor was not set")
	}
	s.SetCursor(Cursor{3, 1, BarCursor})
	if s.Cursor().Shape != HiddenCursor {
		t.Error("cursor off the screen shows")
	}
}

func TestStyleOver(t *testing.T) {
	base := Style{Fg: Palette(1), Bg: Palette(2), Attrs: Bold}
	got := Style{Fg: RGB(1, 2, 3), Attrs: Italic, Underline: CurlUnderline}.Over(base)
	if want := (Style{Fg: RGB(1, 2, 3), Bg: Palette(2), Attrs: Bold | Italic, Underline: CurlUnderline}); got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
}

// What the emulator shows after each frame must be what was drawn, whatever
// shortcuts the renderer took to get there.
func TestPainterShowsScreen(t *testing.T) {
	const w, h = 30, 10
	words := []string{"assign", " ", "  ", "漢字", "é", "e\u0301", "x", "{8{en}}", "😀", "-----"}
	styles := []Style{{}, {Fg: Palette(3)}, {Bg: RGB(40, 40, 60)}, {Attrs: Bold | Italic}, {Underline: LineUnderline}}
	for _, term := range []string{"xterm-kitty", "tmux-256color", "screen"} {
		for seed := range uint64(40) {
			rng := rand.New(rand.NewPCG(seed, 4))
			lines := make([][]int, 60) // indexes into words; the style follows from it
			for i := range lines {
				for range rng.IntN(12) {
					lines[i] = append(lines[i], rng.IntN(len(words)))
				}
			}
			emu := cvt.NewEmulator(w, h)
			emu.Write([]byte("\x1b[?1049h\x1b[?2027h"))
			p := newPainter([]string{"TERM=" + term}, colorprofile.TrueColor)
			p.rend.SetGraphemeWidth(true)
			s := NewScreen(w, h)
			p.resize(w, h)
			top := 0
			for frame := range 40 {
				switch rng.IntN(5) {
				case 0:
					lines[rng.IntN(len(lines))] = []int{rng.IntN(len(words)), rng.IntN(len(words))}
				case 1:
					top = rng.IntN(len(lines) - h)
				case 2:
					p.redraw()
				default:
					top = min(max(top+rng.IntN(7)-3, 0), len(lines)-h)
				}
				s.Clear(Style{})
				for y := range h - 1 {
					x := s.Text(0, y, w, fmt.Sprintf("%3d ", top+y), styles[1])
					for _, i := range lines[top+y] {
						x = s.Text(x, y, w, words[i], styles[i%len(styles)])
					}
				}
				s.Text(0, h-1, w, "status line", styles[2])
				s.SetCursor(Cursor{rng.IntN(w), rng.IntN(h), BlockCursor})
				checkCells(t, s)
				emu.Write(compatSequences(p.paint(s)))

				for y := range h {
					for x := 0; x < w; x++ {
						want, got := s.Cell(x, y), emu.CellAt(x, y)
						if want.Width == 0 {
							continue
						}
						if got == nil || got.Content != want.Text || !got.Style.Equal(ptr(want.Style.uv())) {
							t.Fatalf("%s seed %d frame %d: cell %d,%d is %+v, want %+v", term, seed, frame, x, y, got, want)
						}
					}
				}
				if pos, c := emu.CursorPosition(), s.Cursor(); pos.X != c.X || pos.Y != c.Y {
					t.Fatalf("%s seed %d frame %d: cursor at %v, want %v", term, seed, frame, pos, c)
				}
				if again := p.paint(s); len(again) != 0 {
					t.Fatalf("the same frame again sent %q", again)
				}
			}
		}
	}
}

func ptr[T any](v T) *T { return &v }

// M0 found that a scroll could send the whole screen. It must not.
func TestScrollIsCheap(t *testing.T) {
	p := newPainter([]string{"TERM=tmux-256color"}, colorprofile.TrueColor)
	s := NewScreen(200, 60)
	p.resize(200, 60)
	draw := func(top int) int {
		s.Clear(Style{})
		for y := range 60 {
			s.Text(0, y, 200, strings.Repeat(fmt.Sprintf("line %d ", top+y), 30), Style{Fg: RGB(1, 2, uint8(top+y))})
		}
		return len(p.paint(s))
	}
	full := draw(0)
	if line := draw(1); line > full/20 {
		t.Errorf("scrolling one line sends %d bytes, and the whole screen %d", line, full)
	}
}

func TestKeys(t *testing.T) {
	for _, c := range []struct {
		in   uv.Key
		want string
		text string
	}{
		{uv.Key{Code: 'a', Text: "a"}, "a", "a"},
		{uv.Key{Code: 'a', Text: "A", Mod: uv.ModShift}, "A", "A"},
		{uv.Key{Code: 'a', Text: "A", Mod: uv.ModCapsLock}, "A", "A"},
		{uv.Key{Code: '/', Text: "?", Mod: uv.ModShift}, "?", "?"},
		{uv.Key{Code: 'é', Text: "é"}, "é", "é"},
		{uv.Key{Code: ' ', Text: " "}, "space", " "},
		{uv.Key{Code: '-', Text: "-"}, "minus", "-"},
		{uv.Key{Code: 'w', Mod: uv.ModCtrl}, "C-w", ""},
		{uv.Key{Code: 'u', Mod: uv.ModAlt}, "A-u", ""},
		// Old terminals and new report shift with alt differently.
		{uv.Key{Code: 'u', Mod: uv.ModAlt | uv.ModShift}, "A-U", ""},
		{uv.Key{Code: 'U', Mod: uv.ModAlt}, "A-U", ""},
		{uv.Key{Code: 'U', Mod: uv.ModAlt | uv.ModShift}, "A-U", ""},
		{uv.Key{Code: ',', ShiftedCode: '<', Mod: uv.ModAlt | uv.ModShift}, "A-<", ""},
		{uv.Key{Code: '<', Mod: uv.ModAlt}, "A-<", ""},
		{uv.Key{Code: uv.KeyTab}, "tab", ""},
		{uv.Key{Code: uv.KeyTab, Mod: uv.ModShift}, "S-tab", ""},
		{uv.Key{Code: uv.KeyEnter}, "ret", ""},
		{uv.Key{Code: uv.KeyEscape}, "esc", ""},
		{uv.Key{Code: uv.KeyBackspace, Mod: uv.ModCtrl}, "C-backspace", ""},
		{uv.Key{Code: uv.KeyUp, Mod: uv.ModNumLock}, "up", ""},
		{uv.Key{Code: uv.KeyF12}, "F12", ""},
		{uv.Key{Code: uv.KeyKpPgUp}, "pageup", ""},
		{uv.Key{Code: uv.KeyKpPlus}, "+", ""},
	} {
		k, text, ok := fromUV(c.in)
		if !ok || k.String() != c.want || text != c.text {
			t.Errorf("%+v is %v %q %v, want %s %q", c.in, k, text, ok, c.want, c.text)
		}
		if back, err := ParseKey(c.want); err != nil || back != k {
			t.Errorf("ParseKey(%q) = %#v, %v, want %#v", c.want, back, err, k)
		}
	}
	if k, _, ok := fromUV(uv.Key{Code: uv.KeyLeftShift, Mod: uv.ModShift}); ok {
		t.Errorf("shift alone is %v", k)
	}
}

func TestParseKey(t *testing.T) {
	for in, want := range map[string]Key{
		"C-A-x": {'x', Ctrl | Alt}, "S-a": {'A', 0}, "A-S-u": {'U', Alt}, "C--": {'-', Ctrl}, "-": {'-', 0},
		"S-left": {KeyLeft, Shift}, "F1": {KeyF1, 0}, "F": {'F', 0}, "D-s": {'s', Super},
	} {
		if got, err := ParseKey(in); err != nil || got != want {
			t.Errorf("%q: %#v %v, want %#v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "C-", "ab", "F0", "F13", "X-a", "enter", "\x1b", "Fx"} {
		if k, err := ParseKey(bad); err == nil {
			t.Errorf("%q: no error, but %#v", bad, k)
		}
	}
}

func TestTranslate(t *testing.T) {
	for _, c := range []struct {
		in   uv.Event
		want Event // nil if there is none
	}{
		{uv.KeyPressEvent{Code: 'x', Text: "x"}, KeyEvent{Key{'x', 0}, "x"}},
		{uv.KeyReleaseEvent{Code: 'x'}, nil},
		{uv.WindowSizeEvent{Width: 3, Height: 4}, ResizeEvent{3, 4}},
		{uv.FocusEvent{}, FocusEvent(true)},
		{uv.BlurEvent{}, FocusEvent(false)},
		{uv.MouseClickEvent{X: 1, Y: 2, Button: uv.MouseLeft, Mod: uv.ModAlt}, MouseEvent{1, 2, MousePress, LeftButton, Alt}},
		{uv.MouseMotionEvent{X: 1, Y: 2, Button: uv.MouseRight}, MouseEvent{1, 2, MouseDrag, RightButton, 0}},
		{uv.MouseMotionEvent{X: 1, Y: 2}, nil},
		{uv.MouseReleaseEvent{X: 1, Y: 2}, MouseEvent{1, 2, MouseRelease, LeftButton, 0}},
		{uv.MouseWheelEvent{Button: uv.MouseWheelDown}, MouseEvent{0, 0, WheelDown, LeftButton, 0}},
		{uv.MouseWheelEvent{Button: uv.MouseWheelLeft}, nil},
		{uv.UnknownEvent("?"), nil},
	} {
		got, ok := translate(c.in)
		if ok != (c.want != nil) || ok && got != c.want {
			t.Errorf("%#v is %#v %v, want %#v", c.in, got, ok, c.want)
		}
	}
}

func TestClipboardChoice(t *testing.T) {
	for _, c := range []struct {
		name  string
		env   map[string]string
		tools []string
		want  string // the command, or "" for the terminal
	}{
		{"mac", nil, []string{"pbcopy", "pbpaste"}, "pbcopy"},
		{"mac over ssh", map[string]string{"SSH_TTY": "/dev/ttys1"}, []string{"pbcopy", "pbpaste"}, ""},
		{"wayland", map[string]string{"WAYLAND_DISPLAY": "w", "DISPLAY": ":0"}, []string{"xclip", "wl-copy", "wl-paste"}, "wl-copy"},
		{"x11", map[string]string{"DISPLAY": ":0"}, []string{"xsel", "wl-copy", "wl-paste"}, "xsel"},
		{"linux console", nil, []string{"xclip"}, ""},
	} {
		var escaped string
		cb := newClipboard(func(k string) string { return c.env[k] },
			func(n string) bool { return slices.Contains(c.tools, n) },
			func(s string) error { escaped = s; return nil })
		if c.want != "" {
			if cb.copy == nil || cb.copy[0] != c.want {
				t.Errorf("%s: copies with %v, want %s", c.name, cb.copy, c.want)
			}
			continue
		}
		if err := cb.Copy("text"); err != nil || escaped != "text" {
			t.Errorf("%s: the terminal was given %q, %v", c.name, escaped, err)
		}
		if _, err := cb.Paste(); !errors.Is(err, ErrNoClipboard) {
			t.Errorf("%s: paste gives %v", c.name, err)
		}
	}
}

func TestRunClipboard(t *testing.T) {
	file := t.TempDir() + "/clip"
	cb := &Clipboard{copy: []string{"sh", "-c", "cat > " + file}, paste: []string{"cat", file}}
	if err := cb.Copy("héllo\n"); err != nil {
		t.Fatal(err)
	}
	if got, err := cb.Paste(); err != nil || got != "héllo\n" {
		t.Errorf("%q, %v", got, err)
	}
}

func BenchmarkPaintScroll(b *testing.B) {
	p := newPainter([]string{"TERM=xterm-kitty"}, colorprofile.TrueColor)
	s := NewScreen(200, 60)
	p.resize(200, 60)
	top := 0
	for b.Loop() {
		s.Clear(Style{})
		for y := range 60 {
			s.Text(0, y, 200, "    assign some_signal = other_signal ^ third_signal; // and a comment at the end", Style{Fg: Palette(uint8(top + y))})
		}
		p.paint(s)
		top++
	}
}

func TestInputInterrupt(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	in, err := newInput(r)
	if err != nil {
		t.Fatal(err)
	}
	defer in.release()
	buf := make([]byte, 10)
	for range 3 { // as suspending does, again and again
		done := make(chan error)
		go func() {
			_, err := in.Read(buf)
			done <- err
		}()
		in.interrupt()
		if err := <-done; !errors.Is(err, errInterrupted) {
			t.Fatalf("interrupted read gives %v", err)
		}
		in.rearm()
		w.WriteString("key")
		if n, err := in.Read(buf); string(buf[:n]) != "key" || err != nil {
			t.Fatalf("read %q, %v", buf[:n], err)
		}
	}
}

func TestAnswers(t *testing.T) {
	for said, want := range map[string]Answers{
		"":                             {},
		"\x1b[?62;4c":                  {Answered: true},
		"\x1b[?0u":                     {Keyboard: true},
		"\x1b_Gi=1;OK\x1b\\\x1b[?1;2c": {Answered: true},
		"\x1b_Gi=4152000;OK\x1b\\\x1b]11;rgb:0/0/0\x07\x1b[?5u\x1b[?62c": {true, true, true},
	} {
		if got := answers([]byte(said)); got != want {
			t.Errorf("%q says %+v, want %+v", said, got, want)
		}
	}
}

// Whatever is in a file, nothing of it gets to the terminal but what is to be seen.
func TestNoControls(t *testing.T) {
	for in, want := range map[string]string{
		"a\x9b31mb":         "a\ufffd31mb",
		"é\x9b2Jx":          "é\ufffd2Jx",
		"a\u009b1m":         "a\ufffd1m",
		"\x1b[2J":           "\ufffd[2J",
		"e\u0301\x9d0;t\a.": "e\u0301\ufffd0;t\ufffd.",
		"漢\xff字":            "漢\ufffd字",
		"a\r\nb":            "a\ufffdb",
	} {
		s := NewScreen(20, 1)
		end := s.Text(0, 0, 20, in, Style{})
		checkCells(t, s)
		if got := strings.TrimSuffix(s.String(), "\n"); got != want || end > 20 {
			t.Errorf("%q shows as %q, want %q", in, got, want)
		}
	}
	// A view draws one grapheme at a time, as text has them.
	for _, g := range []string{"a\x9b", "\x9b", "a\u009b", "漢\x1b", ""} {
		s := NewScreen(4, 1)
		if w := s.Set(0, 0, g, Style{}); w != 1 || s.Cell(0, 0).Text != "\ufffd" || Width(g) != 1 {
			t.Errorf("%q shows as %q, %d wide", g, s.Cell(0, 0).Text, w)
		}
	}
	if got := harmless("a \x1b]0;t\a\x9b\nb é"); got != "a \ufffd]0;t\ufffd\ufffd\ufffdb é" {
		t.Errorf("a command shows as %q", got)
	}
	if got := Harmless("a:\n\tb\x1b[2J\n\n漢\u009b\r\n"); got != "a:\n\tb\ufffd[2J\n\n漢\ufffd\ufffd\n" {
		t.Errorf("lines show as %q", got)
	}
}

func TestContinued(t *testing.T) {
	cont := make(chan os.Signal, 1)
	if continued(cont) {
		t.Error("it was continued without having been stopped")
	}
	// It comes some time after the clock says that it is late.
	time.AfterFunc(70*time.Millisecond, func() { cont <- syscall.SIGCONT })
	if !continued(cont) {
		t.Error("it was not continued")
	}
}

// plainConsole is no terminal, for a test to look at all that is written to it.
type plainConsole struct{ uv.Console }

func (plainConsole) MakeRaw() (*xterm.State, error)   { return nil, nil }
func (plainConsole) GetWinsize() (*uv.Winsize, error) { return &uv.Winsize{Col: 20, Row: 8}, nil }

// Whoever gets the terminal goes on where the last one stopped, however often heka had it.
func TestCursorAfterStop(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	in, err := newInput(r)
	if err != nil {
		t.Fatal(err)
	}
	defer in.release()
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out, env := compatTerminal{f}, []string{"TERM=xterm-256color"}
	x := &Terminal{
		in: uv.NewTerminal(plainConsole{uv.NewConsole(in, out, env)}, nil), input: in, out: out, env: env,
		answered: make(chan struct{}, 1), events: make(chan Event),
	}
	fmt.Fprint(out, "$ heka\r\n")
	for i := range 3 {
		if err := x.start(); err != nil {
			t.Fatal(err)
		}
		x.answered <- struct{}{}
		if err := x.stop(); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(out, "program %d\r\n", i)
	}
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	emu := cvt.NewEmulator(20, 8)
	go io.Copy(io.Discard, emu) // its answers
	if _, err := emu.Write(data); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(emu.String()); got != "$ heka\nprogram 0\nprogram 1\nprogram 2" {
		t.Errorf("there is\n%s\nafter %q", got, data)
	}
}

// A terminal can answer more often than it was asked, such as when what it said the last time was
// late. That must not keep heka from ending.
func TestAwaitAnswers(t *testing.T) {
	x := &Terminal{answered: make(chan struct{}, 1), events: make(chan Event)}
	quit, done := make(chan struct{}), make(chan struct{})
	defer close(quit)
	go func() {
		for {
			select {
			case x.answered <- struct{}{}:
			case <-quit:
				return
			}
		}
	}()
	go func() {
		defer close(done)
		for range 1000 {
			x.awaitAnswers()
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("it does not come back")
	}
}
