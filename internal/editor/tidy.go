package editor

import (
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// tidy makes the text as a file should be before it is written: it ends with a
// line ending unless it is not text, and has no spaces that nobody sees. The project or the
// settings can say otherwise.
// Conflicts stay as both
// sides wrote them. It is one change, that can be undone.
func (e *Editor) tidy(d *Document) {
	var changes []edit.Change
	trim, ended := e.options.TrimWhitespace, true
	if is := d.conf.Trim; is != nil {
		trim = *is
	}
	if is := d.conf.FinalLine; is != nil {
		ended = *is
	}
	if trim && !d.needsSpaces() && len(d.Conflicts()) == 0 {
		changes = strayWhitespace(d.text.String(), d.Language() == "markdown", ended)
	}
	if n := d.text.Len(); ended && n > 0 && d.text.Byte(n-1) != '\n' && isText(d.text) {
		if i := len(changes) - 1; i >= 0 && changes[i].To == n {
			changes[i].Text = d.eol
		} else {
			changes = append(changes, edit.Change{From: n, To: n, Text: d.eol})
		}
	}
	if len(changes) == 0 {
		return
	}
	c, err := edit.NewChangeSet(d.text.Len(), changes...)
	if err != nil {
		panic(err) // they are in order, and from the text itself
	}
	e.changeWhole(d, c)
}

// changeWhole makes a change to a document that is a step of its own to undo,
// whether it is in view or not.
func (e *Editor) changeWhole(d *Document, c edit.ChangeSet) {
	d.history.Checkpoint()
	sel := d.sel
	if v := e.viewOf(d); v != nil {
		sel = v.sel
	}
	after := sel.Map(c)
	d.history.Record(e.now(), d.text, c, sel, after)
	e.changeDoc(d, c)
	d.sel = after
	d.history.Checkpoint()
}

// needsSpaces reports whether spaces at the end of lines can mean something in
// a document whatever it says: a patch no longer applies without those of its
// empty lines, and what is not text has to stay as it is.
func (d *Document) needsSpaces() bool {
	switch filepath.Ext(d.path) {
	case ".diff", ".patch":
		return true
	}
	return !isText(d.text)
}

// isText reports whether a document has nothing in it that is not meant to be read. Unlike
// notText it looks at all of it: an archive can come after the script that unpacks it, and a
// space less is the end of that.
func isText(t text.Rope) bool {
	s := t.String()
	return strings.IndexByte(s, 0) < 0 && utf8.ValidString(s)
}

// strayWhitespace returns the changes that remove spaces and tabs from the ends
// of lines, and blank lines from the end of the text. In Markdown two spaces
// after some text are a line break, and stay. Without ended the end of the text is left alone but
// for spaces.
func strayWhitespace(s string, markdown, ended bool) []edit.Change {
	const blank = " \t"
	body := strings.TrimRight(s, blank+"\r\n")
	end := len(s) // of what is gone through line by line
	var last []edit.Change
	// The line ending of the last line stays, and all after it goes.
	if i := strings.IndexByte(s[len(body):], '\n'); ended && i >= 0 {
		end = len(body) + i + 1
		if end < len(s) {
			last = []edit.Change{{From: end, To: len(s)}}
		}
	}
	var out []edit.Change
	for at := 0; at < end; {
		next := end
		if i := strings.IndexByte(s[at:end], '\n'); i >= 0 {
			next = at + i + 1
		}
		line := strings.TrimSuffix(strings.TrimSuffix(s[at:next], "\n"), "\r")
		kept := strings.TrimRight(line, blank)
		if len(kept) < len(line) && !(markdown && kept != "" && strings.HasSuffix(line, "  ")) {
			out = append(out, edit.Change{From: at + len(kept), To: at + len(line)})
		}
		at = next
	}
	return append(out, last...)
}
