package editor

import (
	"regexp"
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
)

// commentLine is a line that is a comment and nothing else.
type commentLine struct {
	sign  string // what it starts with, or nothing if the text after it has no sign of its own
	lead  string // what a next line of it starts with
	empty bool   // whether it has nothing but its sign
	// block is set for a line in a comment that goes on to an end of its own.
	block bool
}

// directive is a comment that is meant for a tool and is one line long, as in //go:build linux.
var directive = regexp.MustCompile(`^//[a-z0-9]+:[a-z0-9]`)

// commentOn returns how the comment on a line goes on after an offset in it. ok is false if there
// is none, or code before it.
func (d *Document) commentOn(line, upto int) (c commentLine, ok bool) {
	if d.syntax.lang == nil || line < 0 || line >= d.text.Lines() {
		return c, false
	}
	t := d.text
	start := t.LineStart(line)
	ws := leadingSpace(t, start, upto)
	at := start + len(ws)
	s := t.Text(at, upto)

	if opening, _ := d.syntax.lang.BlockComment(); opening != "" && strings.HasPrefix(s, opening) {
		// Only this one asks for a star on each line. In the others there is just text.
		if !strings.HasPrefix(s, "/**") || strings.Contains(s, "*/") || d.inString(at) {
			return c, false
		}
		return commentLine{lead: ws + " * ", block: true}, true
	}
	if sign, after := d.syntax.lang.Comment(); sign != "" && after == "" && strings.HasPrefix(s, sign) {
		if d.inString(at) || directive.MatchString(s) || line == 0 && strings.HasPrefix(s, "#!") {
			return c, false
		}
		// More of the same is a comment of another kind, as /// is, and a lot of it a line drawn.
		last := sign[len(sign)-1:]
		body := strings.TrimLeft(s[len(sign):], last)
		more := s[len(sign) : len(s)-len(body)]
		if len(more) > 1 && strings.TrimSpace(body) == "" {
			return commentLine{sign: ws + sign, lead: ws + sign + " "}, true
		}
		sign += more
		if rest, ok := strings.CutPrefix(body, "!"); ok {
			sign, body = sign+"!", rest
		}
		return goesOn(ws+sign, body), true
	}
	if strings.HasPrefix(s, "*") && !strings.Contains(s, "*/") && d.starred(line) {
		c = goesOn(ws+"*", s[1:])
		c.block = true
		return c, true
	}
	return c, false
}

// goesOn has the next line keep the space that there is between a sign and its text.
func goesOn(sign, body string) commentLine {
	gap := spaceOf(body)
	c := commentLine{sign: sign, lead: sign + gap, empty: gap == body}
	if c.empty && gap == "" {
		c.lead += " "
	}
	return c
}

// newlineInComment is what enter does at a cursor in a comment. ok is false if it is in none.
// Nothing before done or after next is touched, where other cursors are.
func (e *Editor) newlineInComment(r edit.Range, done, next int) (change edit.Change, after func(int) edit.Range, ok bool) {
	d := e.view.doc
	t := d.text
	line := t.Line(r.Head)
	start, end := t.LineStart(line), t.LineEnd(line)
	if !e.options.ContinueComments {
		return change, nil, false
	}
	c, ok := d.commentOn(line, r.Head)
	if !ok {
		if ws, closed := d.afterStars(line, r.Head); closed {
			change, after = insertAt(r, r.Head, d.eol+ws)
			return change, after, true
		}
		return change, nil, false
	}
	if c.empty && !c.block && r.Head == end {
		// Enter twice ends a comment, but not in the middle of one.
		if below, ok := d.commentOn(line+1, t.LineEnd(min(line+1, t.Lines()-1))); !ok || below.block {
			from := max(start+len(leadingSpace(t, start, end)), done)
			change, after = insertAt(r, from, "")
			return change, after, true
		}
	}
	lead, to := c.lead, r.Head+len(leadingSpace(t, r.Head, end))
	if c.block && strings.HasPrefix(t.Text(to, end), "*/") {
		lead = lead[:strings.LastIndex(lead, "*")]
	}
	before := t.Text(start, r.Head)
	from := max(start+len(strings.TrimRight(before, " \t")), done)
	change, after = insertAt(r, from, d.eol+lead)
	if to = min(to, next); to > r.Head {
		change.To = to
		if r.Backward() { // and selects what is now gone
			after = func(at int) edit.Range {
				head := at + len(change.Text)
				return edit.Range{Anchor: head + max(r.Anchor-to, 0), Head: head}
			}
		}
	}
	return change, after, true
}

// starred reports whether a line that starts with a star is in a comment, and not a product or a
// pointer: all the lines above it start with one too, up to one that opens a comment.
func (d *Document) starred(line int) bool {
	if before, _ := d.syntax.lang.BlockComment(); before != "/*" {
		return false
	}
	const most = 5000
	for i := line - 1; i >= 0 && line-i < most; i-- {
		s := strings.TrimSpace(d.text.Text(d.text.LineStart(i), d.text.LineEnd(i)))
		switch {
		case strings.Contains(s, "*/"):
			return false
		case strings.HasPrefix(s, "/*"):
			return true
		case !strings.HasPrefix(s, "*"):
			return false
		}
	}
	return false
}

// afterStars returns the indentation of what follows the end of a comment with stars, which has a
// space more than its start. ok is false if there is no such end before an offset.
func (d *Document) afterStars(line, upto int) (ws string, ok bool) {
	if d.syntax.lang == nil {
		return "", false
	}
	s := d.text.Text(d.text.LineStart(line), upto)
	ws = spaceOf(s)
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "*") || !strings.HasSuffix(s, "*/") || !strings.HasSuffix(ws, " ") || !d.starred(line) {
		return "", false
	}
	return strings.TrimSuffix(ws, " "), true
}

// closeStars ends a comment for a slash that is typed after the star that its last line got, with
// a space after it. It returns false if that is not what is being typed.
func (e *Editor) closeStars() bool {
	d, t := e.view.doc, e.view.doc.text
	if !e.options.ContinueComments || d.syntax.lang == nil {
		return false
	}
	for _, r := range e.view.sel.Ranges() {
		line := t.Line(r.Head)
		if strings.TrimLeft(t.Text(t.LineStart(line), t.LineEnd(line)), " \t") != "* " || r.Head != t.LineEnd(line) || !d.starred(line) {
			return false
		}
	}
	e.change(func(_ int, r edit.Range) (edit.Change, func(int) edit.Range) { return insertAt(r, r.Head-1, "/") })
	return true
}

// inString reports whether something that looks like a comment is known to be a part of a text.
func (d *Document) inString(at int) bool {
	in := false
	for _, s := range d.syntaxIn(at, at+1) {
		if strings.HasPrefix(s.Scope, "comment") {
			return false
		}
		in = in || strings.HasPrefix(s.Scope, "string")
	}
	return in
}

// spaceOf returns the spaces and tabs that a line starts with.
func spaceOf(s string) string { return s[:len(s)-len(strings.TrimLeft(s, " \t"))] }
