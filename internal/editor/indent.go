package editor

import (
	"strings"

	"github.com/jfetkotto/heka/internal/edit"
	"github.com/jfetkotto/heka/internal/text"
)

// indentAfter returns the indentation of a new line after the part of a line
// that ends at an offset. If the language is not known it is that of the line.
func (d *Document) indentAfter(at int) string {
	if l := d.syntax.lang; l != nil {
		return l.Indent(d.text, at, d.indent)
	}
	start := d.text.LineStart(d.text.Line(at))
	return leadingSpace(d.text, start, at)
}

// indentBelow returns the indentation of a new line after a whole one, going
// by the one before if it is empty.
func (d *Document) indentBelow(line int) string {
	end := d.text.LineEnd(line)
	if d.syntax.lang != nil {
		end = d.text.LineEnd(d.text.Line(lastInk(d.text, end)))
	}
	return d.indentAfter(end)
}

// lastInk returns where the last character before an offset ends that is no space, or 0. To look
// at each line in turn takes long if very many of them are empty, as while o is repeated.
func lastInk(t text.Rope, at int) int {
	for at > 0 {
		s, start := t.Chunk(at - 1)
		if s = strings.TrimRight(s[:at-start], " \t\r\n"); s != "" {
			return start + len(s)
		}
		at = start
	}
	return 0
}

// indentAbove returns the indentation of a new line before another.
func (d *Document) indentAbove(line int) string {
	if l := d.syntax.lang; l != nil && line > 0 && l.StartsClosing(d.text, line) {
		return d.indentBelow(line - 1)
	}
	return leadingSpace(d.text, d.text.LineStart(line), d.text.LineEnd(line))
}

// redent lines up what has just been typed with what it closes, such as a
// bracket or, with word set, the word end.
func (e *Editor) redent(word bool) {
	d := e.view.doc
	if d.syntax.lang == nil {
		return
	}
	var changes []edit.Change
	done := -1
	for _, r := range e.view.sel.Ranges() {
		line := d.text.Line(r.Head)
		ws, ok := d.syntax.lang.Closes(d.text, r.Head, word)
		start := d.text.LineStart(line)
		old := leadingSpace(d.text, start, r.Head)
		if ok && line != done && ws != old {
			changes = append(changes, edit.Change{From: start, To: start + len(old), Text: ws})
			done = line
		}
	}
	if len(changes) > 0 {
		e.changeLines(changes)
	}
}

// typeText does what typing text in insert mode does.
func (e *Editor) typeText(s string) {
	if e.view.doc.hex != nil {
		e.insertText(s)
		return
	}
	inWord := classify([]rune(s)[0]) == wordChar
	if !inWord {
		e.endWord()
	}
	if s == "/" && e.closeStars() {
		return
	}
	if !e.typePair(s) {
		e.insertText(s)
	}
	e.typedWord = inWord
	if strings.ContainsAny(s, ")]}:") {
		e.redent(false)
	}
}

// endWord is called when a word that was being typed is at its end. Only then
// is it known that it is end, and not endmodule or end_address.
func (e *Editor) endWord() {
	if e.typedWord {
		e.redent(true)
	}
	e.typedWord = false
}

// insertNewline breaks the line, and indents the new one. A line left with
// nothing but spaces loses them.
func (e *Editor) insertNewline() {
	if e.view.doc.hex != nil {
		e.insertText("\n") // which is a byte in the text
		return
	}
	e.endWord()
	d := e.view.doc
	t, eol := d.text, d.eol
	done := 0 // the cursor before, which may be in the same spaces
	ranges := e.view.sel.Ranges()
	e.change(func(i int, r edit.Range) (edit.Change, func(int) edit.Range) {
		next := t.Len()
		if i+1 < len(ranges) {
			next = ranges[i+1].From()
		}
		if c, sel, ok := e.newlineInComment(r, done, next); ok {
			done = c.To
			return c, sel
		}
		start := t.LineStart(t.Line(r.Head))
		old := leadingSpace(t, start, r.Head)
		from := r.Head
		if len(old) == r.Head-start && r.Empty() {
			from = max(start, done)
			done = r.Head
			return insertAt(r, from, eol+old)
		}
		done = r.Head
		ws := d.indentAfter(r.Head)
		if !r.Empty() || !betweenBrackets(t, r.Head) {
			return insertAt(r, from, eol+ws)
		}
		// What closes goes on a line of its own.
		outer := strings.TrimSuffix(ws, d.indent)
		if ws == old {
			ws, outer = old+d.indent, old
		}
		return edit.Change{From: from, To: from, Text: eol + ws + eol + outer}, func(at int) edit.Range {
			return edit.Point(at + len(eol) + len(ws))
		}
	})
}

func betweenBrackets(t text.Rope, at int) bool {
	before, _ := t.RuneBefore(at)
	after, _ := t.Rune(at)
	return before != '<' && after != 0 && brackets[before] == after
}
