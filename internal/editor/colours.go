package editor

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/syntax"
	"github.com/jfetkotto/heka/internal/text"
)

// ColourGroup is some of the colours that the settings can name.
type ColourGroup struct {
	Title   string
	Colours []NamedColour
}

// NamedColour is one of them. Value says what it is, such as "#6099c0".
type NamedColour struct{ Name, Value string }

// ColourScope goes before the name of a colour in the scope for text that has that colour.
const ColourScope = "colour of "

// showColours lists the colours of the theme in a view of their own.
func (e *Editor) showColours(string, bool) error {
	if e.options.Themes == nil {
		return errors.New("there are no themes")
	}
	s, swatches := e.listColours()
	d := fixedDocument("[theme colours]", "", s)
	d.swatches = swatches
	e.showBelow(d)
	return nil
}

func (e *Editor) listColours() (string, []syntax.Span) {
	var sb strings.Builder
	var swatches []syntax.Span
	groups, width := e.options.Themes.Colours(), 0
	for _, g := range groups {
		for _, c := range g.Colours {
			width = max(width, text.Width(c.Name))
		}
	}
	fmt.Fprintf(&sb, "What the settings can call the colours of %s, as in [\"TODO\", \"function\"].\n", e.options.Themes.Current())
	for _, g := range groups {
		if len(g.Colours) == 0 {
			continue
		}
		fmt.Fprintf(&sb, "\n%s\n", g.Title)
		for _, c := range g.Colours {
			const swatch = "████"
			from := sb.Len() + 2
			swatches = append(swatches, syntax.Span{From: from, To: from + len(swatch), Scope: ColourScope + c.Name})
			// The name is not in its colour, as some are those of the background.
			fmt.Fprintf(&sb, "  %s  %s%s  %s\n", swatch, c.Name, strings.Repeat(" ", width-text.Width(c.Name)), c.Value)
		}
	}
	return sb.String(), swatches
}

// useTheme changes the theme, and the list of its colours with it.
func (e *Editor) useTheme(name string) error {
	if err := e.options.Themes.Use(name); err != nil {
		return err
	}
	e.refreshColours()
	return nil
}

// refreshColours makes the list anew if there is one.
func (e *Editor) refreshColours() {
	for _, d := range e.docs {
		if d.swatches == nil || e.options.Themes == nil {
			continue
		}
		s, swatches := e.listColours()
		if s == d.text.String() {
			continue
		}
		old := d.text
		d.text, d.swatches = text.New(s), swatches
		d.version++
		// All that points into it stays on its line, if the new list has as many.
		e.positions(d, func(r edit.Range) edit.Range {
			line := min(old.Line(r.Cursor(old)), lastLine(d.text))
			return edit.Point(d.text.LineStart(line))
		})
		if e.viewOf(d) != nil {
			d.sel = edit.Select(0, edit.Point(0)) // which is not kept while a view has it
		}
	}
}

// swatchesIn returns those in a part of the text.
func (d *Document) swatchesIn(from, to int) (out []syntax.Span) {
	for _, s := range d.swatches {
		if s.From, s.To = max(s.From, from), min(s.To, to); s.From < s.To {
			out = append(out, s)
		}
	}
	return out
}
