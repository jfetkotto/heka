package editor

import (
	"path/filepath"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/editorconfig"
)

// configure finds out what the .editorconfig files of a project say of a document.
func (e *Editor) configure(d *Document) {
	d.conf = editorconfig.Config{}
	if e.options.EditorConfig && d.path != "" {
		var err error
		d.conf, err = editorconfig.For(d.path)
		if err != nil && !e.configMistakes[err.Error()] {
			if e.configMistakes == nil {
				e.configMistakes = map[string]bool{}
			}
			e.configMistakes[err.Error()] = true // once is enough, and not for each file
			e.tellMistake(err)
		}
	}
	d.findIndent()
}

// tellMistake shows a mistake until the next key, after whatever else there is to say: files
// are mostly read on the way to something that has a message of its own.
func (e *Editor) tellMistake(err error) {
	if e.mistake != "" {
		e.mistake += "; "
	}
	e.mistake += inOneLine(err.Error())
}

// configureNew has a file that is not there yet begin with the line endings and the encoding
// that are asked for. One that is there keeps its own, as nobody expects all of a file to
// change by writing it.
func (e *Editor) configureNew(d *Document) {
	if d.disk.size > 0 || d.text.Len() > 0 || d.hex != nil {
		return
	}
	if eol := d.conf.EndOfLine; eol != "" {
		d.eol = eol
	}
	if in, err := charset.Named(d.conf.Charset); err == nil {
		d.encoding, d.encoded = in, in
	}
}

// configureUnnamed does that for a text that was typed before it had a file. It returns what
// takes it back, for when the file cannot be written: the next one can ask for something else.
func (e *Editor) configureUnnamed(d *Document) (undo func()) {
	if d.hex != nil || d != e.view.doc {
		return func() {}
	}
	eol, mixed, encoding, before := d.eol, d.mixed, d.encoding, d.history.At()
	if d.conf.EndOfLine != "" {
		e.fail(e.setLineEnding(map[string]string{"\n": "lf", "\r\n": "crlf"}[d.conf.EndOfLine], false))
	}
	if in, err := charset.Named(d.conf.Charset); err == nil {
		if _, err := in.Encode(d.text.String()); err == nil { // or it stays in UTF-8
			d.encoding = in
		}
	}
	changed := d.history.At() != before
	return func() {
		if changed {
			e.travelTo(before)
		}
		d.eol, d.mixed, d.encoding = eol, mixed, encoding
	}
}

// configureAll does it for all documents, when something can have changed. It returns false if
// there was a mistake, which it has said.
func (e *Editor) configureAll() bool {
	e.configMistakes, e.mistake = nil, ""
	for _, d := range e.docs {
		e.configure(d)
	}
	return len(e.configMistakes) == 0
}

func isEditorConfig(path string) bool { return filepath.Base(path) == editorconfig.Name }
