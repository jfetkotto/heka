package term

import (
	"bytes"
	"encoding/base64"
	"image/color"
	"regexp"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi/kitty"
)

var graphicsCommands = regexp.MustCompile(`(?s)\x1b_G([^;\x1b]*)(?:;([^\x1b]*))?\x1b\\`)

func TestImagePainter(t *testing.T) {
	one := &Image{PNG: bytes.Repeat([]byte("one"), 3000)}
	two := &Image{PNG: []byte("two")}
	s := NewScreen(20, 10)
	s.SetGraphics(Graphics{Images: true})
	var ip imagePainter
	// paint returns the commands without their data: t for an image that is
	// sent, p for one that is put somewhere and d for one that is removed.
	paint := func(again bool) string {
		var b bytes.Buffer
		ip.paint(&b, s.visibleImage(), again)
		if got := compatSequences(b.Bytes()); !bytes.Equal(got, b.Bytes()) {
			t.Error("the commands are changed for old terminals")
		}
		var out []string
		for _, m := range graphicsCommands.FindAllStringSubmatch(b.String(), -1) {
			if !strings.Contains(m[1], "q=2") {
				t.Errorf("%s asks for an answer", m[1])
			}
			if i := strings.Index(m[1], "a="); i >= 0 {
				out = append(out, m[1][i+2:i+3])
			}
		}
		return strings.Join(out, "")
	}
	frame := func(img *Image, x int) {
		s.Clear(Style{Bg: Palette(1)})
		if img != nil {
			s.SetImage(img, x, 1, 10, 3)
		}
	}

	for i, step := range []struct {
		do    func()
		again bool
		want  string
	}{
		{func() { frame(nil, 0) }, true, ""},
		{func() { frame(one, 2) }, true, "tp"},
		{func() { frame(one, 2) }, false, ""},
		{func() { frame(one, 2) }, true, "p"},
		{func() { frame(one, 3) }, false, "p"},
		{func() { s.Set(12, 3, "x", Style{Bg: Palette(1)}) }, true, "d"}, // over its last cell
		{func() { frame(one, 3); s.Set(13, 3, "x", Style{}) }, true, "p"},
		{func() { s.Fill(3, 1, 1, 1, Style{Bg: Palette(2)}) }, true, "d"},
		{func() { frame(two, 3) }, true, "tp"},
		{func() { frame(one, 3) }, true, "dp"},
		{func() { frame(one, 15) }, true, "d"}, // there is no room
		{func() { frame(one, 3); s.SetGraphics(Graphics{}) }, true, ""},
	} {
		step.do()
		if got := paint(step.again); got != step.want {
			t.Errorf("step %d sends %q, want %q", i, got, step.want)
		}
	}

	var b bytes.Buffer
	ip.clear(&b)
	if n := strings.Count(b.String(), "d=I"); n != 2 {
		t.Errorf("at the end %d images are removed, want 2", n)
	}
	s.SetGraphics(Graphics{Images: true})
	frame(one, 3)
	if got := paint(true); got != "tp" {
		t.Errorf("after that %q is sent", got)
	}
}

func TestSendImage(t *testing.T) {
	for _, size := range []int{1, 3072, 3073, 10_000} {
		img := &Image{PNG: bytes.Repeat([]byte{0xab}, size)}
		var b bytes.Buffer
		sendImage(&b, img, 7)
		var data string
		all := graphicsCommands.FindAllStringSubmatch(b.String(), -1)
		for i, m := range all {
			if len(m[2]) > kitty.MaxChunkSize {
				t.Errorf("a piece has %d bytes", len(m[2]))
			}
			if last := i == len(all)-1; strings.Contains(m[1], "m=0") != last {
				t.Errorf("piece %d of %d has %s", i, len(all), m[1])
			}
			data += m[2]
		}
		if got, err := base64.StdEncoding.DecodeString(data); err != nil || !bytes.Equal(got, img.PNG) {
			t.Errorf("an image of %d bytes does not arrive: %v", size, err)
		}
	}
}

func TestGraphicsState(t *testing.T) {
	var g graphicsState
	for _, ev := range []uv.Event{
		uv.KeyPressEvent{},
		uv.KittyGraphicsEvent{Options: kitty.Options{ID: 1}, Payload: []byte("OK")},
		uv.KittyGraphicsEvent{Options: kitty.Options{ID: queryID}, Payload: []byte("ENOTSUPPORTED")},
		uv.BackgroundColorEvent{},
		uv.WindowSizeEvent{Width: 100, Height: 20},
	} {
		if g.update(ev) || g.Graphics != (Graphics{}) {
			t.Errorf("%#v gives %+v", ev, g.Graphics)
		}
	}
	for _, ev := range []uv.Event{
		uv.KittyGraphicsEvent{Options: kitty.Options{ID: queryID}, Payload: []byte("OK")},
		uv.BackgroundColorEvent{Color: color.RGBA{1, 2, 3, 255}},
		uv.PixelSizeEvent{Width: 1016, Height: 410}, // with some padding
	} {
		if !g.update(ev) {
			t.Errorf("%#v gives nothing", ev)
		}
	}
	if want := (Graphics{true, 10, 20, RGB(1, 2, 3)}); g.Graphics != want {
		t.Errorf("there is %+v, want %+v", g.Graphics, want)
	}
}
