package editor

import (
	"fmt"

	"github.com/jfetkotto/heka/internal/charset"
	"github.com/jfetkotto/heka/internal/edit"
)

// setEncoding has the file written in another encoding from now on. The text is the same.
func (e *Editor) setEncoding(name string, _ bool) error {
	d := e.view.doc
	if d.hex != nil {
		return errInHex
	}
	if name == "" {
		e.say("the encoding is %s", d.encoding)
		return nil
	}
	if d.fixed {
		return errFixed
	}
	in, err := charset.Named(name)
	if err != nil {
		return err
	}
	if _, err := in.Encode(d.text.String()); err != nil {
		return err
	}
	d.encoding = in
	e.say("the file is written in %s from now on", in)
	return nil
}

// setLineEnding has all lines end in the same way.
func (e *Editor) setLineEnding(name string, _ bool) error {
	d := e.view.doc
	if d.hex != nil {
		return errInHex
	}
	eol, ok := map[string]string{"lf": "\n", "crlf": "\r\n"}[name]
	switch {
	case name == "":
		e.say("the line ending is %s", d.LineEnding())
		return nil
	case !ok:
		return fmt.Errorf("there is no line ending %q, only lf and crlf", name)
	case d.fixed:
		return errFixed
	}
	var changes []edit.Change
	for line := range d.text.Lines() - 1 {
		if from, to := d.text.LineEnd(line), d.text.LineStart(line+1); to-from != len(eol) {
			changes = append(changes, edit.Change{From: from, To: to, Text: eol})
		}
	}
	if len(changes) > 0 {
		c, err := edit.NewChangeSet(d.text.Len(), changes...)
		if err != nil {
			return err
		}
		e.changeWhole(d, c)
	}
	d.eol, d.mixed = eol, false
	if len(changes) == 0 {
		e.say("all lines end in %s already", name)
	} else {
		e.say("all lines end in %s now", name)
	}
	return nil
}
