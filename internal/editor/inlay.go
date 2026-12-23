package editor

import (
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/text"
)

// InlayHint is something shown in a line that is not in the text, such as the
// name of a parameter before what is given for it. Nothing but the screen knows of
// it: the cursor goes past it, and columns are counted without it.
type InlayHint struct {
	At    int
	Text  string // with the spaces around it
	Width int
	Kind  lsp.InlayKind
	// Ahead is set if it belongs to what comes after it, and not to what it
	// follows.
	Ahead bool
	raw   json.RawMessage
	// Colour is set if it is the preview of one. What to show is then not in
	// Text but a matter of the settings.
	Colour *lsp.Colour
}

// InlayOptions is which hints to show in the text.
type InlayOptions struct {
	Show              bool
	Parameters, Types bool
	// Length is how many columns one can have, as some types go on and on.
	Length int
}

// inlayHints makes what a server gives for a text into what is to be shown.
func inlayHints(all []lsp.InlayHint, o InlayOptions, enc lsp.Encoding, t text.Rope) []InlayHint {
	var out []InlayHint
	for _, h := range all {
		if h.Kind == lsp.InlayParameter && !o.Parameters || h.Kind == lsp.InlayType && !o.Types {
			continue
		}
		label := text.New(h.Label)
		if text.Width(h.Label) > o.Length {
			end, width := 0, 1 // for what says that there is more
			for {
				next := label.NextGrapheme(end)
				if width += text.Width(label.Text(end, next)); width > o.Length {
					break
				}
				end = next
			}
			h.Label = label.Text(0, end) + "…"
		}
		x := InlayHint{At: enc.Offset(t, h.At), Text: h.Label, Kind: h.Kind, raw: h.Raw}
		x.Ahead = h.Kind == lsp.InlayParameter || h.Kind == 0 && h.Right && !h.Left
		if h.Left {
			x.Text = " " + x.Text
		}
		if h.Right {
			x.Text += " "
		}
		x.Width = text.Width(x.Text)
		out = append(out, x)
	}
	slices.SortStableFunc(out, byPlace)
	return out
}

func byPlace(a, b InlayHint) int { return cmp.Compare(a.At, b.At) }

// InlayHints returns the hints from one place in the text to another, both
// included, in their order.
func (d *Document) InlayHints(from, to int) []InlayHint {
	if d.bare {
		return nil
	}
	var out []InlayHint
	for _, u := range d.upkeep {
		if !u.have || len(u.hints) == 0 {
			continue
		}
		old, same := from, u.since.Empty()
		if !same {
			old = u.since.OldPos(from)
		}
		i, _ := slices.BinarySearchFunc(u.hints, InlayHint{At: old}, byPlace)
		for _, h := range u.hints[i:] {
			if !same {
				side := edit.After
				if h.Ahead {
					side = edit.Before
				}
				at := u.since.MapPos(h.At, side)
				if u.since.OldPos(at) != h.At {
					continue // what it was about is gone
				}
				h.At = at
			}
			if h.At > to {
				break
			}
			if h.At >= from {
				out = append(out, h)
			}
		}
	}
	slices.SortStableFunc(out, byPlace)
	return out
}

// lineHints returns the hints of a line.
func (d *Document) lineHints(line int) []InlayHint {
	if len(d.upkeep) == 0 {
		return nil
	}
	return d.InlayHints(d.text.LineStart(line), d.text.LineEnd(line))
}

// shownColumn returns the column that off has on the screen, if that were wide
// enough. Column is the one that it has in the text.
func (d *Document) shownColumn(off int) int {
	col := Column(d.text, off, d.TabWidth())
	for _, h := range d.lineHints(d.text.Line(off)) {
		if h.At <= off {
			col += h.Width
		}
	}
	return col
}

// atShownColumn is atColumn for a column on the screen. One in a hint is at what
// that stands before.
func (d *Document) atShownColumn(line, want int) int {
	for _, h := range d.lineHints(line) {
		col := Column(d.text, h.At, d.TabWidth())
		if want < col {
			break
		}
		if want < col+h.Width {
			return h.At
		}
		want -= h.Width
	}
	return atColumn(d.text, line, want, d.TabWidth())
}

func (e *Editor) toggleInlayHints() {
	o := &e.options.InlayHints
	o.Show = !o.Show
	e.newUpkeep()
	if o.Show {
		e.say("inlay hints are shown, if the language server has any")
	} else {
		e.say("inlay hints are hidden")
	}
}

// newUpkeep has everything asked again that goes by the settings.
func (e *Editor) newUpkeep() {
	for _, d := range e.docs {
		d.dropUpkeep(nil)
	}
	e.keepUp()
}

// acceptInlayHints makes the hints in the selections, or beside the cursor, a part
// of the text.
func (e *Editor) acceptInlayHints() {
	v := e.view
	d := v.doc
	type chosen struct {
		u *upkeep
		h InlayHint
	}
	var all []chosen
	for _, u := range d.upkeep {
		if u.kind != inlays {
			continue
		}
		if u.have && !u.since.Empty() {
			e.say("the inlay hints are not up to date yet")
			return
		}
		for _, h := range u.hints {
			if slices.ContainsFunc(v.sel.Ranges(), func(r edit.Range) bool { return r.From() <= h.At && h.At <= r.To() }) {
				all = append(all, chosen{u, h})
			}
		}
	}
	if len(all) == 0 {
		e.nothing("accept_inlay_hints", "inlay hints", "there is no inlay hint here")
		return
	}
	s := all[0].u.s // edits of two servers do not know of each other
	var edits []lsp.TextEdit
	for _, c := range all {
		if c.u.s != s {
			continue
		}
		if s.client == nil { // it can end while it is asked
			e.fail(s.ended())
			return
		}
		h, err := lsp.ParseInlayHint(c.h.raw)
		if err == nil && h.Edits == nil && s.client.Resolves("inlayHintProvider") {
			version := d.version
			var answer json.RawMessage
			if answer, err = e.waitFor(s, "inlayHint/resolve", h.Raw, saveLimit); err == nil {
				h, err = lsp.ParseInlayHint(answer)
			}
			if e.view != v || v.doc != d || d.version != version {
				err = errMeanwhile // the server can have shown another file, also in this view
			}
		}
		if err != nil {
			e.fail(err)
			return
		}
		edits = append(edits, h.Edits...)
	}
	if len(edits) == 0 {
		e.say("%s", strings.TrimSpace(all[0].h.Text)+" is only to be seen, and cannot be written")
		return
	}
	if s.client == nil {
		e.fail(s.ended())
		return
	}
	c, err := d.changeOf(s.client.Encoding(), nil, edits)
	if err == nil && c.Empty() {
		err = errors.New("it changes nothing")
	}
	if err != nil {
		e.fail(err)
		return
	}
	e.apply(c, v.sel.Map(c))
}
