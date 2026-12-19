package term

import (
	"bytes"
	"encoding/base64"
	"fmt"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

// Image is a picture that can be on the screen, in terminals that have the
// graphics protocol of kitty. There should be one of each, as it is sent to
// the terminal only once.
type Image struct{ PNG []byte }

// Graphics is what a terminal has told about itself that matters for images.
type Graphics struct {
	Images bool // whether it can show them
	// CellW and CellH are the size of a cell in pixels, or 0 if not known.
	CellW, CellH int
	// Background is the colour behind cells that have none of their own, or
	// the zero Color if not known.
	Background Color
}

// queryGraphics asks for Graphics. Terminals that do not know a question do not
// answer it. The image in it is a single pixel that is not kept.
var queryGraphics = ansi.KittyGraphics([]byte("AAAA"), "a=q", fmt.Sprintf("i=%d", queryID), "s=1", "v=1", "f=24") +
	ansi.RequestBackgroundColor

const (
	queryID = 4_152_000 + iota // unlikely to be another program's
	firstImageID
)

// graphicsState puts Graphics together from events.
type graphicsState struct {
	Graphics
	cells, pixels uv.Size
}

// update reports whether ev says something about graphics.
func (g *graphicsState) update(ev uv.Event) bool {
	switch ev := ev.(type) {
	case uv.KittyGraphicsEvent:
		if ev.Options.ID != queryID || string(ev.Payload) != "OK" {
			return false
		}
		g.Images = true
	case uv.BackgroundColorEvent:
		if ev.Color == nil {
			return false
		}
		r, gr, b, _ := ev.RGBA()
		g.Background = RGB(uint8(r>>8), uint8(gr>>8), uint8(b>>8))
	case uv.WindowSizeEvent:
		g.cells = uv.Size(ev)
		return false // the pixels come after it
	case uv.PixelSizeEvent:
		g.pixels = uv.Size(ev)
		if g.cells.Width > 0 && g.cells.Height > 0 {
			g.CellW, g.CellH = g.pixels.Width/g.cells.Width, g.pixels.Height/g.cells.Height
		}
	default:
		return false
	}
	return true
}

// placedImage is an image at a place on the screen.
type placedImage struct {
	img        *Image // nil for none
	x, y, w, h int
}

// SetImage puts an image on the screen, which can have one. It is w cells wide
// and as tall as that makes it, and h is the rows that this takes. It shows
// as long as nothing is drawn there afterwards, since it would cover that.
func (s *Screen) SetImage(img *Image, x, y, w, h int) {
	if x < 0 || y < 0 || w <= 0 || h <= 0 || x+w > s.w || y+h > s.h {
		return
	}
	s.image, s.behind = placedImage{img, x, y, w, h}, s.Cell(x, y)
}

// Graphics returns what is known about the terminal.
func (s *Screen) Graphics() Graphics { return s.graphics }

// SetGraphics makes the screen one of a terminal that said this.
func (s *Screen) SetGraphics(g Graphics) { s.graphics = g }

// visibleImage returns the image, unless something is drawn over it.
func (s *Screen) visibleImage() placedImage {
	p := s.image
	if p.img == nil || !s.graphics.Images {
		return placedImage{}
	}
	for y := p.y; y < p.y+p.h; y++ {
		for x := p.x; x < p.x+p.w; x++ {
			if s.Cell(x, y) != s.behind {
				return placedImage{}
			}
		}
	}
	return p
}

// imagePainter turns the image of each frame into what to send for it.
type imagePainter struct {
	ids   map[*Image]int // of those that the terminal has
	shown placedImage
}

// paint writes what makes the terminal show p. again is set if the frame also
// has changes to cells: these can move or erase an image, so it is put back.
func (ip *imagePainter) paint(b *bytes.Buffer, p placedImage, again bool) {
	if p == ip.shown && (!again || p.img == nil) {
		return
	}
	if old := ip.shown.img; old != nil && old != p.img {
		b.WriteString(graphicsCommand(nil, kitty.Options{Action: kitty.Delete, Delete: kitty.DeleteID, ID: ip.ids[old]}))
	}
	ip.shown = p
	if p.img == nil {
		return
	}
	id, ok := ip.ids[p.img]
	if !ok {
		id = firstImageID + len(ip.ids)
		if ip.ids == nil {
			ip.ids = map[*Image]int{}
		}
		ip.ids[p.img] = id
		sendImage(b, p.img, id)
	}
	// The renderer keeps track of the cursor, so it has to end where it was.
	b.WriteString(ansi.SaveCursor)
	b.WriteString(ansi.CursorPosition(p.x+1, p.y+1))
	b.WriteString(graphicsCommand(nil, kitty.Options{
		Action: kitty.Put, ID: id, PlacementID: 1, Columns: p.w, DoNotMoveCursor: true,
	}))
	b.WriteString(ansi.RestoreCursor)
}

// clear writes what removes all images from the terminal, and forgets them.
func (ip *imagePainter) clear(b *bytes.Buffer) {
	for _, id := range ip.ids {
		// With this the terminal also frees them.
		b.WriteString(graphicsCommand(nil, kitty.Options{Action: kitty.Delete, Delete: kitty.DeleteID, DeleteResources: true, ID: id}))
	}
	*ip = imagePainter{}
}

// sendImage writes the data of an image, in pieces as the protocol asks. It
// goes through the terminal and not a file, to work over ssh.
func sendImage(b *bytes.Buffer, img *Image, id int) {
	data := []byte(base64.StdEncoding.EncodeToString(img.PNG))
	for first := true; first || len(data) > 0; first = false {
		piece := data[:min(len(data), kitty.MaxChunkSize)]
		data = data[len(piece):]
		more := "m=0"
		if len(data) > 0 {
			more = "m=1"
		}
		if first {
			b.WriteString(ansi.KittyGraphics(piece, "a=t", "f=100", fmt.Sprintf("i=%d", id), "q=2", more))
		} else {
			b.WriteString(ansi.KittyGraphics(piece, "q=2", more))
		}
	}
}

// graphicsCommand returns a command that the terminal does not answer.
func graphicsCommand(payload []byte, o kitty.Options) string {
	o.Quiet = 2
	return ansi.KittyGraphics(payload, o.Options()...)
}
