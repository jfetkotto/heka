package editor

import (
	"encoding/json"
	"slices"

	"github.com/jfetkotto/heka/internal/lsp"
	"github.com/jfetkotto/heka/internal/text"
)

// previews returns what to show before the colours in a text.
func previews(all []lsp.ColourAt, enc lsp.Encoding, t text.Rope) []InlayHint {
	var out []InlayHint
	for _, c := range all {
		out = append(out, InlayHint{At: enc.Offset(t, c.Range.Start), Text: "  ", Width: 2, Ahead: true, Colour: &c.Colour})
	}
	slices.SortStableFunc(out, byPlace)
	return out
}

// writeColour has another way chosen to write the colour at the cursor.
func (e *Editor) writeColour() {
	s, err := e.serverFor("color", "colours")
	if err != nil {
		e.fail(err)
		return
	}
	d, at, enc, asked := e.view.doc, e.cursor(e.view), s.client.Encoding(), e.versions()
	t, version := d.text, d.version
	uri := map[string]any{"uri": d.uri}
	e.request(s, "textDocument/documentColor", map[string]any{"textDocument": uri}, func(s *server, answer json.RawMessage) (func(*Editor), error) {
		all, err := lsp.ParseColours(answer)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(all, func(c lsp.ColourAt) bool {
			return enc.Offset(t, c.Range.Start) <= at && at < enc.Offset(t, c.Range.End)
		})
		return func(e *Editor) {
			if i < 0 {
				e.say("there is no colour here")
				return
			}
			c := all[i]
			e.request(s, "textDocument/colorPresentation", map[string]any{"textDocument": uri, "color": c.Colour, "range": c.Range}, func(s *server, answer json.RawMessage) (func(*Editor), error) {
				ways, err := lsp.ParseNotations(answer)
				if err != nil {
					return nil, err
				}
				return func(e *Editor) { e.chooseNotation(s, d, version, asked, c, ways) }, nil
			})
		}, nil
	})
}

func (e *Editor) chooseNotation(s *server, d *Document, version int, asked map[string]int, c lsp.ColourAt, ways []lsp.Notation) {
	if len(ways) == 0 {
		e.say("there is no other way to write it")
		return
	}
	p := &Picker{Title: "Write the colour as"}
	for _, w := range ways {
		p.items = append(p.items, w.Label)
	}
	p.accept = func(item int, _ openAs) error {
		w := ways[item]
		if w.Edit == nil {
			w.Edit = &lsp.TextEdit{Range: c.Range, Text: w.Label}
		}
		var err error
		files := []lsp.FileEdit{{Path: d.path, Version: &version, Edits: append([]lsp.TextEdit{*w.Edit}, w.More...)}}
		e.applyEdits(s, asked, files, func(_, _ int, e error) { err = e })
		return err
	}
	e.openPicker(p)
}
