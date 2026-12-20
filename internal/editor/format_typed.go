package editor

import (
	"context"
	"encoding/json"

	"github.com/jfetkotto/heka/internal/lsp"
)

// typeFormat is a question about what was just typed, such as the } that ends a
// block, which a server can want to lay out.
type typeFormat struct {
	run    int
	cancel context.CancelFunc
}

// formatTyped asks for that, if the character is one that the server waits for. The
// answer is for the text as it is then, and typing goes on meanwhile.
func (e *Editor) formatTyped(char string) {
	d := e.view.doc
	if e.mode != Insert || e.playingBack() || !e.options.Languages[d.Language()].FormatOnType {
		return
	}
	const provider = "documentOnTypeFormattingProvider"
	s, err := d.provider(provider)
	if s == nil || err != nil || !s.client.Triggers(provider, char) {
		return
	}
	f := &e.typeFormat
	if f.cancel != nil {
		f.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	f.run++
	f.cancel = cancel
	params := positionParams(d, s.client.Encoding(), e.view.sel.Primary().Head)
	params["ch"], params["options"] = char, d.formatOptions()
	m, send := typedFormatted{run: f.run, s: s, d: d, version: d.version}, e.sender(ctx)
	s.client.Call(ctx, "textDocument/onTypeFormatting", params, func(answer json.RawMessage, err error) {
		if err == nil {
			m.edits, err = lsp.ParseTextEdits(answer)
		}
		m.err = err
		send(m)
	})
}

type typedFormatted struct {
	run     int
	s       *server
	d       *Document
	version int
	edits   []lsp.TextEdit
	err     error
}

func (m typedFormatted) apply(e *Editor) {
	f := &e.typeFormat
	if f.run != m.run {
		return
	}
	f.cancel()
	f.cancel = nil
	// Nobody asked for it, so if it cannot be done there is nothing to say.
	if m.err != nil || m.s.client == nil || e.view.doc != m.d || e.mode != Insert && m.d.version != m.version {
		return
	}
	c, err := m.d.changeOf(m.s.client.Encoding(), &m.version, m.edits)
	if err != nil || c.Empty() {
		return
	}
	if e.mode != Insert {
		e.changeWhole(m.d, c)
	} else {
		e.apply(c, e.view.sel.Map(c)) // a part of what is being typed, to undo with it
	}
	e.settle()
}
